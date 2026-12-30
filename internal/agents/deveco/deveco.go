// Package deveco: 华为 DevEco Code（CodeGenie）的四功能分区模块。
//
// 没有现成反代项目可拆（唯一手写的模块）；协议事实来自 2026-12 实测：
//   - 登录：https://cn.devecostudio.huawei.com/console/DevEcoIDE/apply?port=<port>&appid=1008&code=<state>
//     回调 http://localhost:<port>/callback?tempToken=&siteId=1&code= （siteId 必须为 1，仅中国大陆实名账号）
//     port 官方只校验 /^[0-9]*$/。网关统一回调：port=17864 → http://localhost:17864/callback。
//   - 换 JWT：GET /authrouter/auth/api/temptoken/check?tempToken=&site=CN&version=1.0.0&appid=1008 → 纯 JWT
//   - 换 accessToken：GET /authrouter/auth/api/jwToken/check，头 jwtToken + refresh:false|true
//     → {status, userInfo:{accessToken, refreshToken, realName}}，30 分钟有效
//   - 额度：POST /sse/codeGenie/queryUsageQuota {} → data.userHourly.{enabled,usage,nextResetTime}
//     回退 POST /codeGenie/credit/query → availableCredit/totalUsedCredit/totalGrantedCredit
//   - 模型：GET /codeGenie/modelConfig?localVersion=0&pluginVersion=CLI.<ver>
//   - 推理：POST /sse/codeGenie/maas/v2/chat/completions（上游强制 stream:true）
//     头：Authorization Bearer、Chat-Id 32hex、Session-Id ≤32、x-deveco-client、x-deveco-agent、UA、lang cn
//     每轮结束/异常必 POST /sse/codeGenie/exitSessionQueue?modelId=<model>（释放并发槽）
//   - 无签到（额度每日 00:00 自动重置）→ Checkiner 返回 no_task。
package deveco

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"k7m3p/internal/core"
	"k7m3p/internal/netfix"
)

const (
	studioBase    = "https://cn.devecostudio.huawei.com"
	appID         = "1008"
	clientVersion = "0.2.6"
	modelPrefix   = "deveco:"
	authUA        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	maasBase      = studioBase + "/sse/codeGenie/maas/v2"

	// CallbackPort 统一回调端口（网关 17864），回调路径 /callback。
	CallbackPort = 17864
)

type Module struct {
	dir    string // data/agents/deveco/accounts.json
	http   *http.Client
	mu     sync.Mutex
	login  *loginSession
	fileMu sync.Mutex // 串行化 accounts.json 的读-改-写（apiHeaders/ensureToken/登录并发）

	// lastUserID 侧路返回 refreshWith 拿到的华为账号 userId（不改函数签名）。
	// 由调用方在 fileMu 下使用（addAccount / ensureToken 均在锁内）。
	lastUserID string

	// 模型目录缓存（实测 /codeGenie/modelConfig 单次 10s 级；面板每次进页都查会把
	// 页面拖成 10s 白屏。与 trae 同口径：30 分钟有效，失败不缓存）。
	mdlMu    sync.Mutex
	mdlCache []core.ModelInfo
	mdlAt    time.Time
}

func New(accountsFile string) *Module {
	return &Module{dir: accountsFile, http: netfix.NewHTTPClient()}
}

func (m *Module) ID() string   { return "deveco" }
func (m *Module) Name() string { return "DevEco Code" }

// ===== 账号表 =====

type account struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	// UserID 是华为账号的稳定标识（jwToken/check 的 userInfo.userId）。
	//
	// 为什么要存它：账号 ID 以前用 fingerprint(jwtToken)，而 jwtToken 每次重新
	// 登录都会换 → 同一个华为账号登录 N 次就生成 N 条账号记录（实测 2026-12-30：
	// 重新登录后变成 3 条，其中 2 条是新签发的 jwtToken、label 已是 true 已实名，
	// 但 pick() 只取第一条旧记录 → 一直报“未实名”）。
	// 有 UserID 后按 UserID 去重，同一账号只保留一条。
	UserID       string `json:"user_id,omitempty"`
	JWTToken     string `json:"jwt_token,omitempty"`
	AccessToken  string `json:"access_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	AccessExpMs  int64  `json:"access_exp_ms,omitempty"`
	RealName     string `json:"real_name,omitempty"`
	SavedAt      string `json:"saved_at,omitempty"`
	// ChatID / SessionID 按账号固定（照 ah5 internal/providers/deveco/deveco.go:
	// 257-277 用 acc.Metadata["chat_id"/"session_id"] 持久化）。
	//
	// 为什么不固定会出事：本文件 apiHeaders 原先是每次请求随机 hexN(16)，
	// 上游把每个随机 Session-Id 当成「新开会话」，短时多次请求就返回
	// HTTP 403 UserSessionLimitExceeded（"新增会话请求过于频繁"）—— 真机
	// 表现为「Deveco 成功一次，然后一下就停」。固定后同一个账号复用同一个会话。
	ChatID    string `json:"chat_id,omitempty"`
	SessionID string `json:"session_id,omitempty"`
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
		return nil, fmt.Errorf("deveco 账号文件损坏: %w", err)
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

func (m *Module) pick() *account {
	f, err := m.load()
	if err != nil {
		return nil
	}
	var first *account
	for _, a := range f.Accounts {
		if a == nil || a.JWTToken == "" {
			continue
		}
		if first == nil {
			first = a
		}
		// 优先选已实名的账号。
		// 实测 2026-12-30：重新登录后账号表里有一条旧未实名（real_name=false）
		// 排在前面，pick 取第一条就一直报 RealNameRequired；
		// 真正的已实名账号在后面却永远选不到。
		if a.RealName != "" && a.RealName != "false" {
			return a
		}
	}
	return first
}

// ===== 登录 =====

type loginSession struct {
	state   string
	created time.Time
	done    bool
	err     string
	acc     *account
	added   bool
}

func (m *Module) StartLogin(ctx context.Context, region string) (core.LoginSession, error) {
	state := hexN(16)
	m.mu.Lock()
	m.login = &loginSession{state: state, created: time.Now()}
	m.mu.Unlock()
	q := url.Values{}
	q.Set("port", strconv.Itoa(CallbackPort))
	q.Set("appid", appID)
	q.Set("code", state)
	authURL := studioBase + "/console/DevEcoIDE/apply?" + q.Encode()
	return core.LoginSession{
		SessionID: state,
		AuthURL:   authURL,
		Message:   "用中国大陆已实名的华为账号登录；完成后浏览器会提示，回调网关自动保存",
	}, nil
}

func (m *Module) PollLogin(ctx context.Context, sessionID string) (core.LoginResult, error) {
	m.mu.Lock()
	ls := m.login
	m.mu.Unlock()
	if ls == nil || ls.state != sessionID {
		return core.LoginResult{Error: "登录会话不存在或已过期（请重新发起登录）"}, nil
	}
	if !ls.done {
		if time.Since(ls.created) > 15*time.Minute {
			m.mu.Lock()
			m.login = nil
			m.mu.Unlock()
			return core.LoginResult{Error: "登录会话已超时（15 分钟），请重新发起"}, nil
		}
		return core.LoginResult{Done: false, Message: "等待华为账号授权"}, nil
	}
	if ls.err != "" {
		return core.LoginResult{Done: true, Error: ls.err}, nil
	}
	return core.LoginResult{Done: true, UID: ls.acc.ID, Label: ls.acc.Label, Message: "DevEco 登录成功"}, nil
}

// HandleCallback 实现 core.CallbackHandler：接住官方回调的 tempToken。
func (m *Module) HandleCallback(q url.Values) (bool, string) {
	tempToken := q.Get("tempToken")
	if tempToken == "" {
		return false, ""
	}
	siteID := q.Get("siteId")
	if siteID != "1" {
		m.finish(nil, false, fmt.Sprintf("仅支持中国大陆华为账号（siteId=%q）", siteID))
		return true, "登录失败：仅支持中国大陆华为账号（需已实名）"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	jwtToken, access, refresh, expAt, realName, err := m.ExchangeTempToken(ctx, tempToken)
	if err != nil {
		m.finish(nil, false, err.Error())
		return true, "登录失败：" + err.Error()
	}
	acc, added, err := m.addAccount(jwtToken, access, refresh, expAt, realName)
	if err != nil {
		m.finish(nil, false, err.Error())
		return true, "登录失败：" + err.Error()
	}
	m.finish(acc, added, "")
	return true, "登录成功：" + acc.Label + " 已加入号池"
}

func (m *Module) finish(acc *account, added bool, errMsg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.login == nil {
		return
	}
	m.login.done = true
	m.login.acc = acc
	m.login.added = added
	m.login.err = errMsg
}

func (m *Module) addAccount(jwtToken, access, refresh string, expAt time.Time, realName string) (*account, bool, error) {
	m.fileMu.Lock()
	defer m.fileMu.Unlock()
	label := strings.TrimSpace(realName)
	if label == "" {
		label = "DevEco 账号"
	}
	// 稳定标识：优先用华为账号 userId（jwtToken 每次登录都换，不能用它当 ID）。
	// userId 拿不到时退回 fingerprint(jwtToken)（旧行为）。
	uid := strings.TrimSpace(m.lastUserID)
	if uid == "" {
		uid = fingerprint(jwtToken)
	}
	id := "dv" + uid
	f, err := m.load()
	if err != nil {
		return nil, false, err
	}
	// 按 ID 去重（同一华为账号只保留一条）
	for i, a := range f.Accounts {
		if a != nil && (a.ID == id || (uid != "" && a.UserID == uid)) {
			a.ID = id
			a.UserID = uid
			a.JWTToken, a.AccessToken, a.RefreshToken = jwtToken, access, refresh
			a.AccessExpMs = expAt.UnixMilli()
			a.RealName, a.Label = realName, label
			a.SavedAt = time.Now().Format(time.RFC3339)
			f.Accounts[i] = a
			m.dedupAccounts(f, id, uid)
			return a, false, m.save(f)
		}
	}
	acc := &account{ID: id, Label: label, UserID: uid, JWTToken: jwtToken, AccessToken: access, RefreshToken: refresh,
		AccessExpMs: expAt.UnixMilli(), RealName: realName, SavedAt: time.Now().Format(time.RFC3339)}
	f.Accounts = append(f.Accounts, acc)
	m.dedupAccounts(f, id, uid)
	return acc, true, m.save(f)
}

// dedupAccounts 清掉同一账号的历史重复记录（同 ID 或同 UserID）。
//
// 背景：旧版用 fingerprint(jwtToken) 当 ID，重新登录一次就多一条，
// 实测 2026-12-30 变成 3 条（其中两条已实名、一条旧未实名），
// 而 pick() 只取第一条 → 一直报“未实名”。
func (m *Module) dedupAccounts(f *poolFile, keepID, uid string) {
	if f == nil {
		return
	}
	out := make([]*account, 0, len(f.Accounts))
	seen := false
	for _, a := range f.Accounts {
		if a == nil {
			continue
		}
		same := a.ID == keepID || (uid != "" && a.UserID == uid)
		if same {
			if seen {
				continue // 重复的丢掉
			}
			seen = true
		}
		out = append(out, a)
	}
	f.Accounts = out
}

// ===== 换票 =====

func (m *Module) ExchangeTempToken(ctx context.Context, tempToken string) (jwtToken, access, refresh string, expAt time.Time, realName string, err error) {
	if i := strings.Index(tempToken, "&"); i >= 0 {
		tempToken = tempToken[:i]
	}
	q := url.Values{}
	q.Set("tempToken", tempToken)
	q.Set("site", "CN")
	q.Set("version", "1.0.0")
	q.Set("appid", appID)
	st, raw, err := m.authGet(ctx, studioBase+"/authrouter/auth/api/temptoken/check?"+q.Encode(), nil)
	if err != nil {
		return "", "", "", time.Time{}, "", fmt.Errorf("deveco: 交换 JWT 请求失败: %w", err)
	}
	if st != http.StatusOK {
		return "", "", "", time.Time{}, "", fmt.Errorf("deveco: 交换 JWT 失败 HTTP %d: %s", st, truncate(string(raw), 160))
	}
	jwtToken = strings.TrimSpace(string(raw))
	if len(strings.Split(jwtToken, ".")) != 3 {
		return "", "", "", time.Time{}, "", fmt.Errorf("deveco: 未返回合法 JWT（前 80 字节: %s）", truncate(jwtToken, 80))
	}
	access, refresh, expAt, realName, err = m.refreshWith(ctx, jwtToken, false)
	if err != nil {
		return jwtToken, "", "", time.Time{}, "", err
	}
	return jwtToken, access, refresh, expAt, realName, nil
}

func (m *Module) refreshWith(ctx context.Context, jwtToken string, refresh bool) (access, refreshTok string, expAt time.Time, realName string, err error) {
	// 注意：userId 通过 m.lastUserID 侧路返回（不改签名，避免改动全部调用方）。
	m.lastUserID = ""
	h := http.Header{}
	h.Set("jwtToken", jwtToken)
	if refresh {
		h.Set("refresh", "true")
	} else {
		h.Set("refresh", "false")
	}
	st, raw, err := m.authGet(ctx, studioBase+"/authrouter/auth/api/jwToken/check", h)
	if err != nil {
		return "", "", time.Time{}, "", fmt.Errorf("deveco: 校验 JWT 请求失败: %w", err)
	}
	if st == http.StatusUnauthorized || st == http.StatusForbidden {
		return "", "", time.Time{}, "", fmt.Errorf("deveco: 华为登录已失效（HTTP %d），请重新登录", st)
	}
	if st != http.StatusOK {
		return "", "", time.Time{}, "", fmt.Errorf("deveco: 校验 JWT 失败 HTTP %d: %s", st, truncate(string(raw), 160))
	}
	var out struct {
		Status   bool `json:"status"`
		UserInfo struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
			RealName     any    `json:"realName"`
			UserID       any    `json:"userId"`
		} `json:"userInfo"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", "", time.Time{}, "", fmt.Errorf("deveco: 解析 JWT 校验响应失败: %w", err)
	}
	if out.UserInfo.AccessToken == "" {
		return "", "", time.Time{}, "", fmt.Errorf("deveco: JWT 校验未返回 accessToken（status=%v）", out.Status)
	}
	if id, ok := out.UserInfo.UserID.(string); ok && id != "" {
		m.lastUserID = id
	} else if id, ok := out.UserInfo.UserID.(float64); ok {
		m.lastUserID = fmt.Sprintf("%.0f", id)
	}
	// realName 上游对未实名返回 false（布尔）→ 不能直接 fmt 成 "false" 当实名信息。
	rn := ""
	if v, ok := out.UserInfo.RealName.(bool); ok {
		if v {
			rn = "true"
		}
	} else if v, ok := out.UserInfo.RealName.(string); ok {
		rn = strings.TrimSpace(v)
		if rn == "false" {
			rn = ""
		}
	}
	return out.UserInfo.AccessToken, out.UserInfo.RefreshToken, time.Now().Add(28 * time.Minute), rn, nil
}

func (m *Module) ensureToken(ctx context.Context, acc *account) (string, error) {
	if acc.AccessToken != "" && acc.AccessExpMs > 0 && time.Now().UnixMilli() < acc.AccessExpMs {
		return acc.AccessToken, nil
	}
	if acc.JWTToken == "" {
		return "", errors.New("deveco: 未登录（缺 jwt_token），请先在面板完成浏览器登录")
	}
	access, refresh, expAt, realName, err := m.refreshWith(ctx, acc.JWTToken, true)
	if err != nil {
		return "", err
	}
	acc.AccessToken = access
	if refresh != "" {
		acc.RefreshToken = refresh
	}
	acc.AccessExpMs = expAt.UnixMilli()
	// 不要把 realName="false" 当实名信息写进去：上游对未实名账号
	// 返回 realName:false，fmt.Sprintf 后就是字符串 "false"。
	// 写进去会让 label 变成 "false"（面板显示“false”）、
	// 也会让 pick() 的“已实名优先”判断失效。
	if realName != "" && realName != "false" {
		acc.RealName = realName
	}
	_ = m.updateAccount(acc)
	return access, nil
}

func (m *Module) updateAccount(a *account) error {
	m.fileMu.Lock()
	defer m.fileMu.Unlock()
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
	return nil
}

func (m *Module) authGet(ctx context.Context, u string, h http.Header) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", authUA)
	req.Header.Set("accept-language", "zh-CN")
	for k, vs := range h {
		for _, v := range vs {
			req.Header.Set(k, v)
		}
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, raw, nil
}

// apiHeaders 构造上游请求头。
//
// Chat-Id / Session-Id 按账号固定（首次生成后写回 accounts.json 复用）：
// 上游把每次换 Session-Id 都当成「新开会话」，随机生成会导致短时多次请求
// 返回 403 UserSessionLimitExceeded（"新增会话请求过于频繁"），表现为
// 「成功一次就停」。参考 ah5 prov der/deveco 用 acc.Metadata 持久化的同款做法。
// Session-Id 上限 32 字符（超长上游返回 400）。
func (m *Module) apiHeaders(acc *account, tok string) http.Header {
	h := http.Header{}
	h.Set("Authorization", "Bearer "+tok)
	h.Set("Content-Type", "application/json")
	h.Set("lang", "cn")
	h.Set("User-Agent", "deveco/"+clientVersion)
	h.Set("x-deveco-client", "deveco-code@"+clientVersion)
	h.Set("x-deveco-agent", "build")

	chatID, sess := "", ""
	if acc != nil {
		chatID, sess = acc.ChatID, acc.SessionID
	}
	if chatID == "" {
		chatID = hexN(16)
	}
	if sess == "" {
		sess = hexN(16)
	}
	if len(sess) > 32 {
		sess = sess[:32]
	}
	if acc != nil && (acc.ChatID != chatID || acc.SessionID != sess) {
		acc.ChatID, acc.SessionID = chatID, sess
		_ = m.updateAccount(acc)
	}
	h.Set("Chat-Id", chatID)
	h.Set("Session-Id", sess)
	return h
}

func (m *Module) doJSON(ctx context.Context, method, u string, h http.Header, body []byte) (int, []byte, error) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return 0, nil, err
	}
	req.Header = h
	resp, err := m.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return resp.StatusCode, raw, nil
}

// ===== 签到（无） =====

func (m *Module) Checkin(ctx context.Context) (core.CheckinResult, error) {
	return core.CheckinResult{Status: core.CheckinNoTask, Message: "DevEco 无签到（额度每日 00:00 自动重置）", At: time.Now()}, nil
}

// ===== 查询模型余额 =====

func (m *Module) Balance(ctx context.Context) (core.Balance, error) {
	acc := m.pick()
	if acc == nil {
		return core.Balance{}, errors.New("deveco 没有账号（请先登录）")
	}
	tok, err := m.ensureToken(ctx, acc)
	if err != nil {
		return core.Balance{}, err
	}
	h := m.apiHeaders(acc, tok)
	st, raw, err := m.doJSON(ctx, http.MethodPost, studioBase+"/sse/codeGenie/queryUsageQuota", h, []byte("{}"))
	if err == nil && st == http.StatusOK {
		if b, ok := parseQuota(raw); ok {
			b.FetchedAt = time.Now()
			return b, nil
		}
	}
	st, raw, err = m.doJSON(ctx, http.MethodPost, studioBase+"/codeGenie/credit/query", h, []byte("{}"))
	if err != nil {
		return core.Balance{}, fmt.Errorf("deveco: 额度查询失败: %w", err)
	}
	if st != http.StatusOK {
		return core.Balance{}, fmt.Errorf("deveco: 额度查询 HTTP %d: %s", st, truncate(string(raw), 160))
	}
	var cc struct {
		Code int `json:"code"`
		Data struct {
			AvailableCredit    json.Number `json:"availableCredit"`
			TotalUsedCredit    json.Number `json:"totalUsedCredit"`
			TotalGrantedCredit json.Number `json:"totalGrantedCredit"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &cc); err != nil {
		return core.Balance{}, fmt.Errorf("deveco: 解析积分响应失败: %w", err)
	}
	avail, _ := cc.Data.AvailableCredit.Float64()
	used, _ := cc.Data.TotalUsedCredit.Float64()
	return core.Balance{Available: avail, Used: used, Unit: "积分", FetchedAt: time.Now()}, nil
}

func parseQuota(raw []byte) (core.Balance, bool) {
	var out struct {
		Data struct {
			UserHourly struct {
				Enabled bool                      `json:"enabled"`
				Usage   map[string]map[string]any `json:"usage"`
				Next    string                    `json:"nextResetTime"`
			} `json:"userHourly"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return core.Balance{}, false
	}
	w := out.Data.UserHourly
	if !w.Enabled {
		return core.Balance{}, false
	}
	var total, used float64
	for _, mm := range w.Usage {
		if t, ok := num(mm["total"]); ok && t > total {
			total = t
		}
		if u, ok := num(mm["used"]); ok && u > used {
			used = u
		}
	}
	if total <= 0 {
		return core.Balance{}, false
	}
	b := core.Balance{Available: total - used, Used: used, Unit: "token", Note: "每小时窗口，重置: " + w.Next}
	if t, ok := parseResetTime(w.Next); ok {
		b.ResetAt = t
	}
	return b, true
}

func parseResetTime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	loc := time.FixedZone("CST", 8*3600)
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(x, 64)
		return f, err == nil
	}
	return 0, false
}

// ===== 模型目录 =====

const devecoModelsTTL = 30 * time.Minute

// applyThinking 把 deveco 的 thinking_mode / reasoning_effort 写进 ModelInfo。
//
// 实测（2026-12-23 /codeGenie/modelConfig 原样）：
//
//	{"model_id":"DeepSeek-V4.1-Flash-1017","thinking_mode":"on",
//	 "reasoning_effort":"{\"level\":[\"low\",\"high\",\"max\"],\"default\":\"high\"}"}
//	{"model_id":"Qwen3_5_397B_A17B_w8a8_single","thinking_mode":"configurable"}
//
// reasoning_effort 是**被转义的 JSON 字符串**，必须二次 Unmarshal。
// Qwen 只有可开关、无档位 → Thinking=true、Efforts 为空。
func applyThinking(mi *core.ModelInfo, mode, effortJSON string) bool {
	switch mode {
	case "on", "configurable", "switchable":
		mi.Thinking = true
	}
	if effortJSON != "" {
		var re struct {
			Level   []string `json:"level"`
			Default string   `json:"default"`
		}
		if json.Unmarshal([]byte(effortJSON), &re) == nil && (len(re.Level) > 0 || re.Default != "") {
			mi.Efforts = re.Level
			mi.DefaultEffort = re.Default
			mi.Thinking = true
		}
	}
	return mi.Thinking
}

func (m *Module) Models(ctx context.Context) ([]core.ModelInfo, error) {
	m.mdlMu.Lock()
	if len(m.mdlCache) > 0 && time.Since(m.mdlAt) < devecoModelsTTL {
		c := m.mdlCache
		m.mdlMu.Unlock()
		return c, nil
	}
	m.mdlMu.Unlock()

	acc := m.pick()
	if acc == nil {
		return nil, errors.New("deveco 没有账号（请先登录）")
	}
	tok, err := m.ensureToken(ctx, acc)
	if err != nil {
		return nil, err
	}
	h := m.apiHeaders(acc, tok)
	u := studioBase + "/codeGenie/modelConfig?localVersion=0&pluginVersion=CLI." + clientVersion
	st, raw, err := m.doJSON(ctx, http.MethodGet, u, h, nil)
	if err != nil {
		return nil, fmt.Errorf("deveco: 拉模型清单失败: %w", err)
	}
	if st != http.StatusOK {
		return nil, fmt.Errorf("deveco: 模型清单 HTTP %d: %s", st, truncate(string(raw), 160))
	}
	var out struct {
		Body struct {
			InnerModels []struct {
				Protocol  string `json:"protocol"`
				ModelCfgs []struct {
					ModelID       string `json:"model_id"`
					ContextWindow int64  `json:"context_window"`
					Output        any    `json:"output"`
					// thinking_mode: on / configurable / off
					// reasoning_effort 是**被转义的 JSON 字符串**，例如
					//   "{\"level\":[\"low\",\"high\",\"max\"],\"default\":\"high\"}"
					// 必须二次 Unmarshal（实测 2026-12-23 modelConfig 原样返回）。
					ThinkingMode    string `json:"thinking_mode"`
					ReasoningEffort string `json:"reasoning_effort"`
				} `json:"model_configs"`
			} `json:"inner_models"`
		} `json:"body"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("deveco: 解析模型清单失败: %w", err)
	}
	var models []core.ModelInfo
	for _, im := range out.Body.InnerModels {
		for _, mc := range im.ModelCfgs {
			if mc.ModelID == "" {
				continue
			}
			mi := core.ModelInfo{ID: mc.ModelID, Name: mc.ModelID, ContextWindow: mc.ContextWindow}
			if f, ok := num(mc.Output); ok {
				mi.MaxOutput = int64(f)
			}
			if im.Protocol != "" {
				mi.Description = "协议:" + im.Protocol
			}
			// 思考档位：thinking_mode 决定是否支持，reasoning_effort 给档位列表。
			if applyThinking(&mi, mc.ThinkingMode, mc.ReasoningEffort) && mc.ThinkingMode != "" {
				mi.Description += " · thinking_mode:" + mc.ThinkingMode
			}
			models = append(models, mi)
		}
	}
	if len(models) == 0 {
		return nil, errors.New("deveco: modelConfig 未返回任何模型（可能需要实名/中国区账号）")
	}
	m.mdlMu.Lock()
	m.mdlCache, m.mdlAt = models, time.Now()
	m.mdlMu.Unlock()
	return models, nil
}

// ===== 反代 =====

func (m *Module) Chat(ctx context.Context, req core.ChatRequest) (core.ChatResponse, error) {
	acc := m.pick()
	if acc == nil {
		return core.ChatResponse{}, errors.New("deveco 没有账号（请先登录）")
	}
	tok, err := m.ensureToken(ctx, acc)
	if err != nil {
		return core.ChatResponse{}, err
	}
	model := strings.TrimPrefix(req.Model, modelPrefix)
	msgs := make([]map[string]any, 0, len(req.Messages))
	for _, mm := range req.Messages {
		role := mm.Role
		switch role {
		case "system", "assistant", "user", "tool":
		default:
			role = "user"
		}
		msg := map[string]any{"role": role, "content": mm.Content}
		if len(mm.ToolCalls) > 0 {
			var tcs any
			if json.Unmarshal(mm.ToolCalls, &tcs) == nil {
				msg["tool_calls"] = tcs
			}
		}
		if mm.ToolCallID != "" {
			msg["tool_call_id"] = mm.ToolCallID
		}
		if mm.Name != "" {
			msg["name"] = mm.Name
		}
		msgs = append(msgs, msg)
	}
	payloadMap := map[string]any{"model": model, "messages": msgs, "stream": true}
	if len(req.Tools) > 0 {
		var tools any
		if json.Unmarshal(req.Tools, &tools) == nil {
			payloadMap["tools"] = tools
		}
		if len(req.ToolChoice) > 0 {
			var tc any
			if json.Unmarshal(req.ToolChoice, &tc) == nil {
				payloadMap["tool_choice"] = tc
			}
		}
	}
	if req.MaxTokens > 0 {
		payloadMap["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payloadMap["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		payloadMap["top_p"] = *req.TopP
	}
	payload, _ := json.Marshal(payloadMap)
	h := m.apiHeaders(acc, tok)
	h.Set("Accept", "text/event-stream")
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, maasBase+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return core.ChatResponse{}, err
	}
	httpReq.Header = h
	resp, err := m.http.Do(httpReq)
	if err != nil {
		return core.ChatResponse{}, fmt.Errorf("deveco: 推理请求失败: %w", err)
	}
	defer resp.Body.Close()
	defer m.exitQueue(acc, model, tok)
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusUnauthorized {
			return core.ChatResponse{}, fmt.Errorf("deveco: 登录态失效（401），请重新登录: %s", truncate(string(raw), 120))
		}
		return core.ChatResponse{}, fmt.Errorf("deveco: 推理 HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	var text strings.Builder
	var respID string
	var usage core.Usage
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 8<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var ev map[string]any
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		if id, ok := ev["id"].(string); ok && id != "" {
			respID = id
		}
		if u, ok := ev["usage"].(map[string]any); ok {
			if v, ok := num(u["prompt_tokens"]); ok {
				usage.PromptTokens = int(v)
			}
			if v, ok := num(u["completion_tokens"]); ok {
				usage.CompletionTokens = int(v)
			}
		}
		if chs, ok := ev["choices"].([]any); ok && len(chs) > 0 {
			if ch, ok := chs[0].(map[string]any); ok {
				if d, ok := ch["delta"].(map[string]any); ok {
					if s, ok := d["content"].(string); ok {
						text.WriteString(s)
					}
					if s, ok := d["reasoning_content"].(string); ok {
						text.WriteString(s)
					}
				}
				if msg, ok := ch["message"].(map[string]any); ok {
					if s, ok := msg["content"].(string); ok {
						text.WriteString(s)
					}
				}
			}
		}
	}
	// 上游流式不返回 usage（实测），必须自己估，否则用量页恒为 0。
	out := text.String()
	if usage.PromptTokens == 0 && usage.CompletionTokens == 0 {
		var in strings.Builder
		for _, mm := range req.Messages {
			in.WriteString(mm.Content)
		}
		usage = core.EstimateUsage(in.String(), out)
	}
	return core.ChatResponse{ID: respID, Model: model, Content: out, Usage: usage}, nil
}

func (m *Module) exitQueue(acc *account, model, tok string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	u := studioBase + "/sse/codeGenie/exitSessionQueue?modelId=" + url.QueryEscape(model)
	_, _, _ = m.doJSON(ctx, http.MethodPost, u, m.apiHeaders(acc, tok), []byte("{}"))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func hexN(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func fingerprint(tok string) string {
	sum := sha1.Sum([]byte(tok))
	return hex.EncodeToString(sum[:5])
}
