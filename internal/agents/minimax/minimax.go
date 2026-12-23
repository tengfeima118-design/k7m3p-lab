// Package minimax: MiniMax 的四功能分区模块（登录 / 签到 / 反代 / 查询模型余额）。
//
// 实现取自已验证的 workbuddy2api-panel 的 internal/minimax（vendor 到本目录，
// 只改 import 路径 + 加 WithCredentials 固定凭证）。
//
// 协议事实：
//   - 登录：OAuth 2.0 Device Authorization Grant（RFC 8628）+ S256 PKCE，
//     POST {origin}/oauth2/device/code（form）→ device_code/user_code/verification_uri_complete/interval=3；
//     POST {origin}/oauth2/token（grant_type=device_code + device_code + code_verifier）轮询；
//     authorization_pending / slow_down（+5s）/ expired_token / access_denied。
//   - 签到：GET /minimax-cloud/api/v1/signin/status + POST /signin/claim（Bearer）。
//   - 余额：GET /minimax-cloud/api/v1/credit/details。
//   - 模型：GET {base}/models；反代：POST {base}/llm/v1/messages（Anthropic 协议）。
//     CN: account.minimax.cn / agent.minimax.cn；INTL: account.minimax.io / agent.minimax.io
package minimax

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"k7m3p/internal/core"
)

const modelPrefix = "minimax:"

type Module struct {
	dir string // data/agents/minimax/accounts.json

	mu       sync.Mutex
	sessions map[string]*DeviceSession

	// 模型目录缓存：上游 /models 每次都要打网络，面板每次进页都查会白屏。
	mdlMu    sync.Mutex
	mdlCache []core.ModelInfo
	mdlAt    time.Time
}

func NewModule(accountsFile string) *Module {
	return &Module{dir: accountsFile, sessions: map[string]*DeviceSession{}}
}

func (m *Module) ID() string   { return "minimax" }
func (m *Module) Name() string { return "MiniMax" }

// ===== 账号表（本模块自己的 accounts.json） =====

type account struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Region       string `json:"region"`
	UserID       string `json:"user_id,omitempty"`
	UserName     string `json:"user_name,omitempty"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresAtMs  int64  `json:"expires_at_ms,omitempty"`
	SavedAt      string `json:"saved_at,omitempty"`
}

type poolFile struct {
	Accounts []*account `json:"accounts"`
}

func (m *Module) load() (*poolFile, error) {
	raw, err := os.ReadFile(m.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return &poolFile{}, nil
		}
		return nil, err
	}
	var f poolFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("minimax 账号文件损坏: %w", err)
	}
	return &f, nil
}

func (m *Module) save(f *poolFile) error {
	if d := filepath.Dir(m.dir); d != "" && d != "." {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	buf, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.dir + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.dir)
}

func (m *Module) pick(region string) *account {
	f, err := m.load()
	if err != nil {
		return nil
	}
	for _, a := range f.Accounts {
		if a == nil || a.AccessToken == "" {
			continue
		}
		if region != "" && NormalizeRegion(a.Region) != region {
			continue
		}
		return a
	}
	return nil
}

func credsOfAcc(a *account) Credentials {
	c := Credentials{AccessToken: a.AccessToken, RefreshToken: a.RefreshToken, UserID: a.UserID}
	if a.ExpiresAtMs > 0 {
		c.ExpiresAt = time.UnixMilli(a.ExpiresAtMs)
	}
	return c
}

func (m *Module) clientFor(a *account) *Client {
	cl := New().ForRegion(NormalizeRegion(a.Region))
	return cl.WithCredentials(credsOfAcc(a))
}

// ensureFresh 临期（<5min）就用 refresh_token 续期并写回。
func (m *Module) ensureFresh(ctx context.Context, a *account) error {
	c := credsOfAcc(a)
	if !c.Expired() && (c.ExpiresAt.IsZero() || time.Until(c.ExpiresAt) > 5*time.Minute) {
		return nil
	}
	if a.RefreshToken == "" {
		return nil
	}
	cl := New().ForRegion(NormalizeRegion(a.Region))
	nw, err := cl.Refresh(ctx, a.RefreshToken)
	if err != nil {
		return err
	}
	a.AccessToken = nw.AccessToken
	if nw.RefreshToken != "" {
		a.RefreshToken = nw.RefreshToken
	}
	if !nw.ExpiresAt.IsZero() {
		a.ExpiresAtMs = nw.ExpiresAt.UnixMilli()
	}
	_ = m.updateAccount(a)
	return nil
}

func (m *Module) updateAccount(a *account) error {
	f, err := m.load()
	if err != nil {
		return err
	}
	for i, x := range f.Accounts {
		if x != nil && x.ID == a.ID {
			f.Accounts[i] = a
			return m.save(f)
		}
	}
	f.Accounts = append(f.Accounts, a)
	return m.save(f)
}

// ===== 登录（设备码 + PKCE） =====

func (m *Module) StartLogin(ctx context.Context, region string) (core.LoginSession, error) {
	if region == "" {
		region = "cn"
	}
	region = NormalizeRegion(region)
	cl := New().ForRegion(region)
	sess, err := StartDeviceAuth(ctx, cl.HTTP, region)
	if err != nil {
		return core.LoginSession{}, err
	}
	state := randomHex(24)
	sess.State = state
	m.mu.Lock()
	m.sessions[state] = sess
	m.mu.Unlock()
	return core.LoginSession{
		SessionID: state,
		AuthURL:   sess.VerifyURICComplete,
		UserCode:  sess.UserCode,
		Message:   "在浏览器打开链接并输入验证码完成授权",
	}, nil
}

func (m *Module) PollLogin(ctx context.Context, sessionID string) (core.LoginResult, error) {
	m.mu.Lock()
	sess := m.sessions[sessionID]
	m.mu.Unlock()
	if sess == nil {
		return core.LoginResult{}, errors.New("授权会话不存在或已过期（请重新发起登录）")
	}
	cl := New().ForRegion(sess.Region)
	st, tok, err := PollDeviceAuth(ctx, cl.HTTP, sess)
	switch st {
	case DeviceOK:
		acc, err := m.addAccount(ctx, cl, tok, sess.Region)
		if err != nil {
			return core.LoginResult{Done: true, Error: "写入账号失败: " + err.Error()}, nil
		}
		m.mu.Lock()
		delete(m.sessions, sessionID)
		m.mu.Unlock()
		return core.LoginResult{Done: true, UID: acc.ID, Label: acc.Label, Message: "MiniMax 登录成功"}, nil
	case DeviceDenied, DeviceExpired:
		m.mu.Lock()
		delete(m.sessions, sessionID)
		m.mu.Unlock()
		msg := "授权被拒绝"
		if err != nil {
			msg = err.Error()
		}
		return core.LoginResult{Done: true, Error: msg}, nil
	default:
		res := core.LoginResult{Done: false, Message: fmt.Sprintf("等待授权（每 %d 秒轮询一次）", sess.Interval)}
		if err != nil {
			res.Error = err.Error()
		}
		return res, nil
	}
}

func (m *Module) addAccount(ctx context.Context, cl *Client, tok *DeviceAuthResult, region string) (*account, error) {
	f, err := m.load()
	if err != nil {
		return nil, err
	}
	id := "mm" + fingerprint(tok.AccessToken)
	label := "MiniMax 账号"
	userID, userName := "", ""
	if prof, perr := cl.WithCredentials(Credentials{AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken}).FetchProfile(ctx, Credentials{AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken}); perr == nil && prof != nil {
		if prof.UserID != "" {
			userID = prof.UserID
			id = "u" + prof.UserID
		}
		if prof.UserName != "" {
			userName = prof.UserName
			label = prof.UserName
		}
	}
	var expMs int64
	if !tok.ExpiresAt.IsZero() {
		expMs = tok.ExpiresAt.UnixMilli()
	}
	for i, a := range f.Accounts {
		if a != nil && (a.ID == id || (userID != "" && a.UserID == userID)) {
			a.AccessToken, a.RefreshToken, a.ExpiresAtMs = tok.AccessToken, tok.RefreshToken, expMs
			a.Region = region
			a.SavedAt = time.Now().Format(time.RFC3339)
			if userID != "" {
				a.UserID = userID
			}
			if userName != "" {
				a.UserName = userName
				a.Label = label
			}
			f.Accounts[i] = a
			return a, m.save(f)
		}
	}
	acc := &account{ID: id, Label: label, Region: region, UserID: userID, UserName: userName,
		AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresAtMs: expMs,
		SavedAt: time.Now().Format(time.RFC3339)}
	f.Accounts = append(f.Accounts, acc)
	return acc, m.save(f)
}

// ===== 签到 =====

func (m *Module) Checkin(ctx context.Context) (core.CheckinResult, error) {
	items, err := m.CheckinAll(ctx)
	if err != nil {
		return core.CheckinResult{}, err
	}
	if len(items) == 0 {
		return core.CheckinResult{Status: core.CheckinFailed, Message: "minimax 没有账号（请先登录）", At: time.Now()}, nil
	}
	var okN, alreadyN, noTaskN, failN int
	var msgs []string
	for _, it := range items {
		switch it["status"] {
		case core.CheckinOK:
			okN++
		case core.CheckinAlready:
			alreadyN++
		case core.CheckinNoTask:
			noTaskN++
		default:
			failN++
		}
		if s, _ := it["message"].(string); s != "" {
			msgs = append(msgs, fmt.Sprintf("%v: %s", it["uid"], s))
		} else if s, _ := it["error"].(string); s != "" {
			msgs = append(msgs, fmt.Sprintf("%v: %s", it["uid"], s))
		}
	}
	res := core.CheckinResult{At: time.Now()}
	switch {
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

// ===== 查询模型余额 =====

func (m *Module) Balance(ctx context.Context) (core.Balance, error) {
	acc := m.pick("")
	if acc == nil {
		return core.Balance{}, errors.New("minimax 没有账号（请先登录）")
	}
	_ = m.ensureFresh(ctx, acc)
	cl := m.clientFor(acc)
	cs, err := cl.QueryCredits(ctx, credsOfAcc(acc))
	if err != nil {
		return core.Balance{}, err
	}
	b := core.Balance{Available: cs.Remaining, Used: cs.Granted - cs.Remaining, Unit: "credit", FetchedAt: time.Now()}
	if cs.ExpireAt > 0 {
		b.ResetAt = time.UnixMilli(cs.ExpireAt)
	}
	return b, nil
}

// ===== 反代 =====

const minimaxModelsTTL = 30 * time.Minute

func (m *Module) Models(ctx context.Context) ([]core.ModelInfo, error) {
	m.mdlMu.Lock()
	if len(m.mdlCache) > 0 && time.Since(m.mdlAt) < minimaxModelsTTL {
		c := m.mdlCache
		m.mdlMu.Unlock()
		return c, nil
	}
	m.mdlMu.Unlock()

	acc := m.pick("")
	if acc == nil {
		return nil, errors.New("minimax 没有账号（请先登录）")
	}
	_ = m.ensureFresh(ctx, acc)
	ms, err := m.clientFor(acc).Models(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]core.ModelInfo, 0, len(ms))
	seen := map[string]bool{}
	for _, x := range ms {
		// 官方已下线的模型（如 MiniMax-M2.7 2026-11-18 下线）：不再展示。
		if IsOfficialRetired(x.ID) {
			continue
		}
		seen[x.ID] = true
		mi := core.ModelInfo{ID: x.ID, Name: x.Name, ContextWindow: int64(x.Context), MaxOutput: int64(x.Output)}
		// 思考档位：上游 /models 原样给的 effort_options / default_effort / thinking_config。
		// 不自己编档位：M3 只有 switchable 开关、没有 effort_options，
		// 这时 Thinking=true 但 Efforts 为空（面板会显示“支持”）。
		if x.Reasoning || x.ThinkingMode != "" {
			mi.Thinking = true
		}
		mi.Efforts = x.Efforts
		mi.DefaultEffort = x.DefaultEffort
		// 上游 /models 不返回价格 → 按官方定价页静态映射（见 officialPrice 注释）。
		if in, outP, ok := officialPrice(x.ID); ok {
			mi.InputPrice, mi.OutputPrice = in, outP
			mi.Description = fmt.Sprintf("官方定价 %.2f/%.2f 元每百万 tokens", in, outP)
		}
		// 官方中文描述（platform.minimaxi.com/docs/faq/models.md）。
		if d := OfficialDesc(x.ID); d != "" {
			mi.Description = strings.TrimSuffix(mi.Description, " ") + " · " + d
		}
		// 官方标称上下文 1M，上游 /models 给的是 400000/512000 → 以备注标注，不改上游值。
		if note := officialCtxNote(x.ID, int64(x.Context)); note != "" {
			if mi.Description != "" {
				mi.Description += " · " + note
			} else {
				mi.Description = note
			}
		}
		out = append(out, mi)
	}
	// 上游 /models 不返回、但官方模型列表里明确存在的模型 → 用官方白名单补齐。
	// 实测 v7.12：MiniMax-M4-Highspeed / MiniMax-Internal-Model 缺（官方 Available 模型表有）。
	for _, id := range officialModelOrder {
		if seen[id] {
			continue
		}
		mi := core.ModelInfo{ID: id, Name: id}
		if in, outP, ok := officialPrice(id); ok {
			mi.InputPrice, mi.OutputPrice = in, outP
			mi.Description = fmt.Sprintf("官方定价 %.2f/%.2f 元每百万 tokens", in, outP)
		}
		if d := OfficialDesc(id); d != "" {
			mi.Description += " · " + d
		}
		if cc, ok := officialCtx[id]; ok {
			mi.Description += " · 官方标称上下文 1M（上游 /models 未返回该模型）"
			mi.ContextWindow = cc.Context
			mi.MaxOutput = cc.DefOut
		}
		out = append(out, mi)
	}
	m.mdlMu.Lock()
	m.mdlCache, m.mdlAt = out, time.Now()
	m.mdlMu.Unlock()
	return out, nil
}

// officialModelOrder 官方「语言模型-官方模型」列表（顺序同官方模型列表页）。
// 用于补齐上游 /models 未返回的官方模型。
var officialModelOrder = []string{
	"MiniMax-M4",
	"MiniMax-M4-Highspeed",
	"MiniMax-Internal-Model",
	"MiniMax-M3.1-Flash",
	"MiniMax-M3",
	"DeepSeek-Flash",
}

// officialPrice MiniMax 官方语言模型定价（元/百万 tokens），来源：
// https://platform.minimaxi.com/document/price （2026-12-20 现场拉取）。
// 上游 /models 只给 id/name/context/output，不给价格 → 只能静态映射。
// 注意：DeepSeek-Flash 有峰谷（高峰 2/8、空闲 1/4），这里取高峰价并在描述里写“高峰”。
func officialPrice(id string) (in, out float64, ok bool) {
	switch id {
	case "MiniMax-M4":
		return 5.00, 20.00, true
	case "MiniMax-M4-Highspeed":
		return 10.00, 40.00, true
	case "MiniMax-Internal-Model":
		return 5.00, 20.00, true
	case "MiniMax-M3.1-Flash":
		return 1.00, 4.00, true
	case "DeepSeek-Flash":
		return 2.00, 8.00, true // 高峰；空闲 1.00/4.00
	case "MiniMax-M3":
		return 2.10, 8.40, true // 永久五折后的≤512k 输入价
	}
	return 0, 0, false
}

func (m *Module) Chat(ctx context.Context, req core.ChatRequest) (core.ChatResponse, error) {
	acc := m.pick("")
	if acc == nil {
		return core.ChatResponse{}, errors.New("minimax 没有账号（请先登录）")
	}
	_ = m.ensureFresh(ctx, acc)
	raw, _ := json.Marshal(map[string]any{"model": req.Model, "messages": req.Messages, "stream": false})
	body, _, err := BuildRequest(raw, req.Model)
	if err != nil {
		return core.ChatResponse{}, err
	}
	cl := m.clientFor(acc)
	resp, err := cl.Do(ctx, body)
	if err != nil {
		return core.ChatResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return core.ChatResponse{}, fmt.Errorf("minimax 上游 HTTP %d", resp.StatusCode)
	}
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	out, err := ConvertResponse(rawResp, modelPrefix+req.Model, time.Now().Unix())
	if err != nil {
		return core.ChatResponse{}, err
	}
	var parsed struct {
		ID      string `json:"id"`
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	_ = json.Unmarshal(out, &parsed)
	text := ""
	if len(parsed.Choices) > 0 {
		text = parsed.Choices[0].Message.Content
	}
	return core.ChatResponse{ID: parsed.ID, Model: parsed.Model, Content: text,
		Usage: core.Usage{PromptTokens: parsed.Usage.PromptTokens, CompletionTokens: parsed.Usage.CompletionTokens}}, nil
}

func fingerprint(tok string) string {
	var b strings.Builder
	for _, r := range tok {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) > 8 {
		s = s[:8]
	}
	if s == "" {
		s = fmt.Sprint(time.Now().UnixNano())
	}
	return s
}

func randomHex(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}
