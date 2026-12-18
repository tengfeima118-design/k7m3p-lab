// Package workbuddy: WorkBuddy（国内 copilot.tencent.com / codebuddy.cn，国际 www.workbuddy.ai）
// 的四功能分区模块（登录 / 签到 / 反代 / 查询模型余额）。
//
// 实现取自 EchoPing07/Buddy-2API-Go 的 internal/upstream + auth + billing
// （vendor 到本目录 b2a/ 下，只改 import 路径；config 包只取端点表，bcrypt 部分不要）。
//
// 协议事实（2026-12 实测）：
//   - 登录：POST {ep}/v2/plugin/auth/state?platform=CLI&nonce=<hex>（匿名头 X-No-*）→ state + authUrl；
//     GET {ep}/v2/plugin/auth/token?state= 轮询（pending code 11217）；
//     成功后 GET {ep}/v2/plugin/login/account?state= 带 Bearer 取 uid/nickname（失败回落 JWT sub）。
//   - 刷新：POST {ep}/v2/plugin/auth/token/refresh（头 X-Refresh-Token + X-Auth-Refresh-Source: plugin）。
//   - 签到：POST {billing}/v2/billing/meter/checkin-activity-status → daily-checkin（仅 CN 账号）。
//   - 余额：POST {billing}/v2/billing/meter/get-user-resource（按包求和，billing.QuotaSummary）。
//   - 模型：GET {ep}/v3/config（VSCode 指纹）→ data.models[]，craft agent 的 models 为对话可用集。
//   - 反代：POST {chat}/v2/chat/completions（OpenAI 兼容 SSE，强制 stream + include_usage）。
//   - 端点：CN auth/chat=copilot.tencent.com，billing=www.codebuddy.cn；GLOBAL 全部 www.workbuddy.ai。
package workbuddy

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"k7m3p/internal/agents/workbuddy/b2a/auth"
	"k7m3p/internal/agents/workbuddy/b2a/billing"
	"k7m3p/internal/agents/workbuddy/b2a/upstream"
	"k7m3p/internal/core"
	"k7m3p/internal/netfix"
)

const (
	modelPrefix = "workbuddy:"

	chatBaseCN     = "https://copilot.tencent.com"
	billingBaseCN  = "https://www.codebuddy.cn"
	chatBaseGlobal = "https://www.workbuddy.ai"
	billingBaseGlo = "https://www.workbuddy.ai"

	chatTimeoutSeconds = 300
	loginTTL           = 15 * time.Minute
)

func normalizeRegion(region string) string {
	if strings.EqualFold(strings.TrimSpace(region), "global") {
		return "global"
	}
	return "cn"
}

type Module struct {
	dir  string // data/agents/workbuddy/accounts/<region>-<uid>.json
	http *http.Client

	// 端点覆盖（仅测试用；生产为空，走常量里的官方端点）
	ChatBaseCN, BillingBaseCN     string
	ChatBaseGlobal, BillingBaseGl string

	mu       sync.Mutex
	sessions map[string]*loginSession
	clients  map[string]*upstream.Client
}

func New(accountsDir string) *Module {
	return &Module{
		dir:      accountsDir,
		http:     netfix.NewHTTPClient(),
		sessions: map[string]*loginSession{},
		clients:  map[string]*upstream.Client{},
	}
}

func (m *Module) ID() string   { return "workbuddy" }
func (m *Module) Name() string { return "WorkBuddy" }

// ===== 账号（每个账号一个 token.json 形态的文件，直接交给 b2a 的 auth.TokenStore 管） =====

type account struct {
	path   string
	Region string
	UID    string
	store  *auth.TokenStore
	tok    *auth.Token
}

func (m *Module) loadAccounts() []*account {
	ents, err := os.ReadDir(m.dir)
	if err != nil {
		return nil
	}
	var out []*account
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		path := filepath.Join(m.dir, e.Name())
		region := "cn"
		if strings.HasPrefix(e.Name(), "global-") {
			region = "global"
		}
		st, err := auth.NewTokenStorePath(path)
		if err != nil {
			continue
		}
		tok := st.Get()
		if tok == nil || tok.AccessToken == "" {
			continue
		}
		uid := tok.UID
		if uid == "" {
			uid = strings.TrimSuffix(e.Name(), ".json")
		}
		out = append(out, &account{path: path, Region: region, UID: uid, store: st, tok: tok})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Region != out[j].Region {
			return out[i].Region == "cn"
		}
		return out[i].UID < out[j].UID
	})
	return out
}

func (m *Module) pick(region string) *account {
	for _, a := range m.loadAccounts() {
		if region == "" || a.Region == region {
			return a
		}
	}
	return nil
}

// clientFor 返回该账号专属的上游客户端（带自己的 TokenStore，刷新单飞互不串号）。
func (m *Module) chatBase(region string) string {
	if region == "global" {
		if m.ChatBaseGlobal != "" {
			return m.ChatBaseGlobal
		}
		return chatBaseGlobal
	}
	if m.ChatBaseCN != "" {
		return m.ChatBaseCN
	}
	return chatBaseCN
}

func (m *Module) billingBase(region string) string {
	if region == "global" {
		if m.BillingBaseGl != "" {
			return m.BillingBaseGl
		}
		return billingBaseGlo
	}
	if m.BillingBaseCN != "" {
		return m.BillingBaseCN
	}
	return billingBaseCN
}

func (m *Module) clientFor(acc *account) *upstream.Client {
	m.mu.Lock()
	if c, ok := m.clients[acc.path]; ok {
		m.mu.Unlock()
		return c
	}
	region := acc.Region
	c := upstream.New(acc.store, func() string { return region }, chatTimeoutSeconds)
	c.ChatBaseOverride = m.chatBase(region)
	c.BillingBaseOverride = m.billingBase(region)
	c.AuthBaseOverride = m.chatBase(region)
	c.ConfigBaseOverride = m.chatBase(region)
	if region == "global" {
		c.BillingNoV2 = true
	}
	m.clients[acc.path] = c
	m.mu.Unlock()
	return c
}

func (m *Module) clientForRegion(region string) *upstream.Client {
	region = normalizeRegion(region)
	c := upstream.New(nil, func() string { return region }, chatTimeoutSeconds)
	c.ChatBaseOverride = m.chatBase(region)
	c.BillingBaseOverride = m.billingBase(region)
	c.AuthBaseOverride = m.chatBase(region)
	c.ConfigBaseOverride = m.chatBase(region)
	if region == "global" {
		c.BillingNoV2 = true
	}
	return c
}

func (m *Module) accountPath(region, uid string) string {
	return filepath.Join(m.dir, normalizeRegion(region)+"-"+safeUID(uid)+".json")
}

func safeUID(uid string) string {
	var b strings.Builder
	for _, r := range uid {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	if b.Len() > 80 {
		return b.String()[:80]
	}
	return b.String()
}

// ===== 登录（设备流：state → 轮询 token → login/account 取 uid） =====

type loginSession struct {
	state   string
	region  string
	created time.Time
	done    bool
	err     string
	uid     string
	label   string
}

func (m *Module) StartLogin(ctx context.Context, region string) (core.LoginSession, error) {
	region = normalizeRegion(region)
	cl := m.clientForRegion(region)
	state, authURL, err := cl.OAuthStart()
	if err != nil {
		return core.LoginSession{}, err
	}
	m.mu.Lock()
	for s, ls := range m.sessions {
		if time.Since(ls.created) > loginTTL {
			delete(m.sessions, s)
		}
	}
	m.sessions[state] = &loginSession{state: state, region: region, created: time.Now()}
	m.mu.Unlock()
	msg := "在浏览器打开链接完成 WorkBuddy 登录；登录后网关自动轮询到凭据并保存"
	if region == "global" {
		msg = "在浏览器打开链接完成 WorkBuddy 国际版登录；登录后网关自动轮询到凭据并保存"
	}
	return core.LoginSession{SessionID: state, AuthURL: authURL, Message: msg}, nil
}

func (m *Module) PollLogin(ctx context.Context, sessionID string) (core.LoginResult, error) {
	m.mu.Lock()
	ls := m.sessions[sessionID]
	if ls != nil && time.Since(ls.created) > loginTTL {
		delete(m.sessions, sessionID)
		ls = nil
	}
	m.mu.Unlock()
	if ls == nil {
		return core.LoginResult{}, errors.New("workbuddy 登录会话不存在或已过期（请重新发起登录）")
	}
	m.mu.Lock()
	done, errMsg, uid, label := ls.done, ls.err, ls.uid, ls.label
	m.mu.Unlock()
	if done {
		if errMsg != "" {
			return core.LoginResult{Done: true, Error: errMsg}, nil
		}
		return core.LoginResult{Done: true, UID: uid, Label: label, Message: "WorkBuddy 登录成功"}, nil
	}

	cl := m.clientForRegion(ls.region)
	tok, ok, err := cl.OAuthPoll(sessionID)
	if err != nil {
		m.finish(ls, "", "", err.Error())
		return core.LoginResult{Done: true, Error: err.Error()}, nil
	}
	if !ok {
		return core.LoginResult{Done: false, Message: "等待浏览器完成登录授权"}, nil
	}
	// 取官方 uid / nickname（失败回落 JWT 里解出的 sub / nickname）
	if uid, nick := m.fetchLoginAccount(ctx, ls.region, sessionID, tok.AccessToken, tok.Domain); uid != "" {
		tok.UID = uid
		if nick != "" {
			tok.Nickname = nick
		}
	}
	if tok.UID == "" {
		m.finish(ls, "", "", "登录完成但拿不到 uid（auth/token 未返回可解析 JWT，login/account 也失败）")
		return core.LoginResult{Done: true, Error: "登录完成但拿不到 uid"}, nil
	}
	if tok.Domain == "" {
		if ls.region == "global" {
			tok.Domain = "www.workbuddy.ai"
		} else {
			tok.Domain = "www.codebuddy.cn"
		}
	}
	if err := m.saveToken(ls.region, tok); err != nil {
		m.finish(ls, "", "", "保存凭据失败: "+err.Error())
		return core.LoginResult{Done: true, Error: "保存凭据失败: " + err.Error()}, nil
	}
	label = tok.Nickname
	if label == "" {
		label = tok.UID
	}
	m.finish(ls, tok.UID, label, "")
	return core.LoginResult{Done: true, UID: tok.UID, Label: label, Message: "WorkBuddy 登录成功"}, nil
}

func (m *Module) finish(ls *loginSession, uid, label, errMsg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ls.done = true
	ls.uid = uid
	ls.label = label
	ls.err = errMsg
}

// saveToken 把凭证落盘到 accounts/<region>-<uid>.json（b2a 的 token.json 形态）。
func (m *Module) saveToken(region string, tok *auth.Token) error {
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	path := m.accountPath(region, tok.UID)
	st, err := auth.NewTokenStorePath(path)
	if err != nil {
		return err
	}
	if err := st.Save(tok); err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.clients, path) // 重新登录后丢弃旧 client，重新建
	m.mu.Unlock()
	return nil
}

// fetchLoginAccount GET {ep}/v2/plugin/login/account?state= 带 Bearer 取 uid / nickname。
func (m *Module) fetchLoginAccount(ctx context.Context, region, state, accessToken, domain string) (uid, nickname string) {
	ep := upstream.EndpointOf(region)
	if domain == "" {
		domain = ep.Domain
	}
	q := url.Values{}
	q.Set("state", state)
	u := m.chatBase(region) + "/v2/plugin/login/account?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Domain", domain)
	req.Header.Set("X-Product", "SaaS")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("User-Agent", "CLI/2.63.2 CodeBuddy/2.63.2")
	resp, err := m.http.Do(req)
	if err != nil {
		return "", ""
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", ""
	}
	var r struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			UID      string `json:"uid"`
			Nickname string `json:"nickname"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &r) != nil || r.Code != 0 {
		return "", ""
	}
	return r.Data.UID, r.Data.Nickname
}

// ===== 签到 =====

func (m *Module) Checkin(ctx context.Context) (core.CheckinResult, error) {
	accs := m.loadAccounts()
	if len(accs) == 0 {
		return core.CheckinResult{Status: core.CheckinFailed, Message: "workbuddy 没有账号（请先登录）", At: time.Now()}, nil
	}
	var okN, alreadyN, noTaskN, failN int
	var msgs []string
	for _, acc := range accs {
		st, msg := m.checkinOne(ctx, acc)
		switch st {
		case core.CheckinOK:
			okN++
		case core.CheckinAlready:
			alreadyN++
		case core.CheckinNoTask:
			noTaskN++
		default:
			failN++
		}
		if msg != "" {
			msgs = append(msgs, acc.Region+"/"+shortUID(acc.UID)+": "+msg)
		}
	}
	res := core.CheckinResult{At: time.Now()}
	switch {
	case failN > 0 && okN == 0 && alreadyN == 0:
		res.Status = core.CheckinFailed
	case okN > 0:
		res.Status = core.CheckinOK
	case alreadyN > 0:
		res.Status = core.CheckinAlready
	case noTaskN > 0:
		res.Status = core.CheckinNoTask
	default:
		res.Status = core.CheckinFailed
	}
	res.Message = fmt.Sprintf("成功 %d / 已签 %d / 无签到 %d / 失败 %d", okN, alreadyN, noTaskN, failN)
	if len(msgs) > 0 {
		res.Message += "；" + strings.Join(msgs, "；")
	}
	return res, nil
}

func (m *Module) checkinOne(ctx context.Context, acc *account) (string, string) {
	// 国际版没有 CN 的签到体系（wb6 实测）：连状态端点都不调。
	if acc.Region == "global" {
		return core.CheckinNoTask, "国际版无签到"
	}
	cl := m.clientFor(acc)
	stRes, err := cl.CheckinStatus()
	if err != nil {
		return core.CheckinFailed, err.Error()
	}
	var st struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Active         bool    `json:"active"`
			TodayCheckedIn bool    `json:"today_checked_in"`
			StreakDays     int     `json:"streak_days"`
			TodayCredit    float64 `json:"today_credit"`
		} `json:"data"`
	}
	_ = json.Unmarshal(stRes.Raw, &st)
	if st.Code != 0 {
		return core.CheckinFailed, fmt.Sprintf("状态查询 code=%d %s", st.Code, st.Msg)
	}
	if !st.Data.Active {
		return core.CheckinNoTask, "该账号未开放签到活动"
	}
	if st.Data.TodayCheckedIn {
		return core.CheckinAlready, "今日已签到"
	}
	claimRes, err := cl.ClaimCheckin()
	if err != nil {
		if isAlreadyMsg(err.Error()) {
			return core.CheckinAlready, "今日已签到"
		}
		return core.CheckinFailed, err.Error()
	}
	var cr struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Credit         float64 `json:"credit"`
			TodayCheckedIn bool    `json:"today_checked_in"`
		} `json:"data"`
	}
	_ = json.Unmarshal(claimRes.Raw, &cr)
	if cr.Code == 0 && (cr.Data.Credit > 0 || cr.Data.TodayCheckedIn) {
		if cr.Data.Credit > 0 {
			return core.CheckinOK, fmt.Sprintf("签到成功 +%g credits", cr.Data.Credit)
		}
		return core.CheckinAlready, "今日已签到"
	}
	if isAlreadyMsg(cr.Msg) {
		return core.CheckinAlready, "今日已签到"
	}
	return core.CheckinFailed, fmt.Sprintf("领取失败 code=%d %s", cr.Code, cr.Msg)
}

func isAlreadyMsg(msg string) bool {
	l := strings.ToLower(msg)
	return strings.Contains(msg, "已签到") || strings.Contains(l, "already")
}

// ===== 查询模型余额 =====

func (m *Module) Balance(ctx context.Context) (core.Balance, error) {
	accs := m.loadAccounts()
	if len(accs) == 0 {
		return core.Balance{}, errors.New("workbuddy 没有账号（请先登录）")
	}
	var total float64
	var earliest time.Time
	var parts []string
	var lastErr error
	for _, acc := range accs {
		res, err := m.clientFor(acc).Resources()
		if err != nil {
			lastErr = err
			parts = append(parts, acc.Region+"/"+shortUID(acc.UID)+": 查询失败（"+err.Error()+"）")
			continue
		}
		sum := billing.QuotaSummary(res.Data)
		total += sum.Total
		parts = append(parts, fmt.Sprintf("%s/%s: %g", acc.Region, shortUID(acc.UID), sum.Total))
		if sum.EarliestExpireAt > 0 {
			et := time.Unix(sum.EarliestExpireAt, 0)
			if earliest.IsZero() || et.Before(earliest) {
				earliest = et
			}
		}
	}
	if len(parts) == 0 && lastErr != nil {
		return core.Balance{}, lastErr
	}
	b := core.Balance{Available: round2(total), Unit: "credit", Note: strings.Join(parts, "；"), FetchedAt: time.Now()}
	if !earliest.IsZero() {
		b.ResetAt = earliest
	}
	return b, nil
}

func round2(f float64) float64 {
	return float64(int64(f*100+0.5)) / 100
}

// ===== 反代 =====

func (m *Module) Models(ctx context.Context) ([]core.ModelInfo, error) {
	acc := m.pick("")
	if acc == nil {
		return nil, errors.New("workbuddy 没有账号（请先登录）")
	}
	mc, err := m.clientFor(acc).FetchConfig()
	if err != nil {
		return nil, err
	}
	craft := map[string]bool{}
	for _, id := range mc.Craft {
		craft[id] = true
	}
	out := make([]core.ModelInfo, 0, len(mc.Models))
	for _, mm := range mc.Models {
		if len(craft) > 0 && !craft[mm.ID] {
			continue
		}
		mi := core.ModelInfo{ID: mm.ID, Name: firstNonEmpty(mm.Name, mm.ID)}
		if mm.Credits != "" {
			mi.Description = "倍率 " + mm.Credits
			mi.Rate = core.ParseRate(mm.Credits)
		}
		out = append(out, mi)
	}
	if len(out) == 0 {
		for _, mm := range mc.Models {
			mi := core.ModelInfo{ID: mm.ID, Name: firstNonEmpty(mm.Name, mm.ID)}
			if mm.Credits != "" {
				mi.Description = "倍率 " + mm.Credits
				mi.Rate = core.ParseRate(mm.Credits)
			}
			out = append(out, mi)
		}
	}
	return out, nil
}

func (m *Module) Chat(ctx context.Context, req core.ChatRequest) (core.ChatResponse, error) {
	accs := m.loadAccounts()
	if len(accs) == 0 {
		return core.ChatResponse{}, errors.New("workbuddy 没有账号（请先登录）")
	}
	payload := map[string]any{
		"model":          req.Model,
		"messages":       req.Messages,
		"stream":         true,
		"stream_options": map[string]bool{"include_usage": true},
	}
	raw, _ := json.Marshal(payload)
	var lastErr error
	for _, acc := range accs {
		resp, err := m.clientFor(acc).DoChat(ctx, raw)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			resp.Body.Close()
			lastErr = fmt.Errorf("workbuddy 上游 HTTP %d: %s", resp.StatusCode, truncate(string(body), 200))
			continue
		}
		agg, err := aggregateSSE(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		out := core.ChatResponse{ID: agg.id, Model: firstNonEmpty(agg.model, modelPrefix+req.Model), Content: agg.content}
		out.Usage = core.Usage{PromptTokens: agg.promptTokens, CompletionTokens: agg.completionTokens}
		if out.ID == "" {
			out.ID = "wb-" + randHex(8)
		}
		return out, nil
	}
	if lastErr == nil {
		lastErr = errors.New("workbuddy 所有账号均失败")
	}
	return core.ChatResponse{}, lastErr
}

type sseAgg struct {
	id, model, content string
	promptTokens       int
	completionTokens   int
}

// aggregateSSE 读上游 SSE 流，聚合 choices[0].delta.content 与 usage。
func aggregateSSE(body io.Reader) (*sseAgg, error) {
	agg := &sseAgg{}
	r := bufio.NewReaderSize(body, 64<<10)
	sawData := false
	for {
		line, err := r.ReadString('\n')
		if line != "" {
			trimmed := strings.TrimRight(line, "\r\n")
			if strings.HasPrefix(trimmed, "data: ") {
				data := trimmed[6:]
				if data == "[DONE]" {
					break
				}
				var chunk struct {
					ID      string `json:"id"`
					Model   string `json:"model"`
					Choices []struct {
						Delta struct {
							Content string `json:"content"`
						} `json:"delta"`
					} `json:"choices"`
					Usage *struct {
						PromptTokens     int `json:"prompt_tokens"`
						CompletionTokens int `json:"completion_tokens"`
					} `json:"usage"`
					Error json.RawMessage `json:"error"`
				}
				if json.Unmarshal([]byte(data), &chunk) == nil {
					sawData = true
					if chunk.ID != "" {
						agg.id = chunk.ID
					}
					if chunk.Model != "" {
						agg.model = chunk.Model
					}
					for _, c := range chunk.Choices {
						agg.content += c.Delta.Content
					}
					if chunk.Usage != nil {
						agg.promptTokens = chunk.Usage.PromptTokens
						agg.completionTokens = chunk.Usage.CompletionTokens
					}
					if len(chunk.Error) > 0 && string(chunk.Error) != "null" {
						return nil, fmt.Errorf("workbuddy 流内错误: %s", truncate(string(chunk.Error), 200))
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	if !sawData {
		return nil, errors.New("workbuddy 上游未返回任何 SSE 数据")
	}
	return agg, nil
}

// ===== util =====

func shortUID(uid string) string {
	if len(uid) > 8 {
		return uid[:8]
	}
	return uid
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

func randHex(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}
