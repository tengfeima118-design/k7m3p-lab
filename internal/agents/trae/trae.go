// Package trae: Trae 的四功能分区模块（登录 / 签到 / 反代 / 查询模型余额）。
//
// 实现直接取自已验证的 XCool-603/trae2api 的 internal/traectl（整包 vendor 到
// internal/agents/trae/traectl，只改 import 路径 + 回调地址由调用方给定）。
//
// 产品域：
//
//	trae-cn    CN   登录页 www.trae.cn       ExchangeToken api.trae.cn        chat trae-api-cn.mchost.guru
//	trae-intl  INTL 登录页 www.trae.ai       ExchangeToken ug-normal.trae.ai  chat core-normal.trae.ai
//
// 登录：PKCE + EC P-256 设备密钥（服务端绑定，必须随凭据保存）→ 授权页 →
// 回调带 authCodeInfo（JSON 字符串，含 AuthCode）→ POST /trae/api/v3/oauth/ExchangeToken
// → CredentialSnapshot（含私钥）落盘到 data/agents/trae/accounts/<product>-<uid>.json。
package trae

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"k7m3p/internal/agents/trae/traectl"
	"k7m3p/internal/core"
)

const (
	// 回调地址：走网关统一端口 17864 的 /login/callback（由 core 分发）。
	CallbackURL = "http://127.0.0.1:17864/login/callback"

	chatBaseCN   = "https://trae-api-cn.mchost.guru"
	chatBaseIntl = "https://core-normal.trae.ai"
)

// intl 默认端点（取自 trae2api config.Default()，判据见其注释：
// 真 API 返回 JSON 错误信封、非 API 返回 nginx 404 HTML）。
func init() {
	_ = traectl.ConfigureIntl(traectl.IntlConfig{
		Enabled:      true,
		UGHost:       "https://ug-normal.trae.ai",
		ChatHost:     chatBaseIntl,
		TraeClientID: "ono9krqynydwx5",
		SoloClientID: "en1oxy7wnw8j9n",
	})
}

type Module struct {
	dir string // data/agents/trae/accounts

	mu       sync.Mutex
	sessions map[string]*loginSession
}

type loginSession struct {
	sess    *traectl.LoginSession
	product string
	started time.Time
	done    bool
	err     string
	uid     string
	label   string
}

func New(accountsDir string) *Module {
	return &Module{dir: accountsDir, sessions: map[string]*loginSession{}}
}

func (m *Module) ID() string   { return "trae" }
func (m *Module) Name() string { return "Trae" }

func productFor(region string) traectl.Product {
	if region == "global" {
		if p, ok := traectl.ProductByKey("trae-intl"); ok {
			return p
		}
	}
	return traectl.ProductByKeyOrZero("trae-cn")
}

func regionOf(p traectl.Product) string {
	if p.Edition == traectl.EditionIntl {
		return "global"
	}
	return "cn"
}

func chatBaseOf(p traectl.Product) string {
	if p.Edition == traectl.EditionIntl {
		return chatBaseIntl
	}
	return chatBaseCN
}

// ===== 账号（快照文件目录） =====

func (m *Module) snapshotPaths() []string {
	ents, err := os.ReadDir(m.dir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(ents))
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		out = append(out, filepath.Join(m.dir, e.Name()))
	}
	sort.Strings(out)
	return out
}

// accounts 返回全部可用快照（按产品+区域过滤；region 为空则全部）。
type accountRef struct {
	path    string
	product traectl.Product
	store   *traectl.Store
	uid     string
	label   string
}

func (m *Module) accounts(region string) []*accountRef {
	var out []*accountRef
	for _, path := range m.snapshotPaths() {
		// 快照里自带 product 字段：按文件名识别产品（OpenStore 需要 Product 的 ClientID/PlatformCode）。
		prod := productOfPath(path)
		st2, err := traectl.OpenStore(prod, path)
		if err != nil {
			continue
		}
		if region != "" && regionOf(prod) != region {
			continue
		}
		cred2, _, _ := st2.Snapshot()
		out = append(out, &accountRef{path: path, product: prod, store: st2, uid: cred2.UserID, label: prod.Label})
	}
	return out
}

func productOfPath(path string) traectl.Product {
	base := filepath.Base(path)
	switch {
	case strings.HasPrefix(base, "trae-intl-"), strings.HasPrefix(base, "solo-intl-"):
		if strings.HasPrefix(base, "solo-intl-") {
			return traectl.ProductByKeyOrZero("solo-intl")
		}
		return traectl.ProductByKeyOrZero("trae-intl")
	case strings.HasPrefix(base, "solo-cn-"):
		return traectl.ProductByKeyOrZero("solo-cn")
	default:
		return traectl.ProductByKeyOrZero("trae-cn")
	}
}

func (m *Module) pick(region string) *accountRef {
	accs := m.accounts(region)
	if len(accs) == 0 {
		return nil
	}
	return accs[0]
}

// ===== 登录 =====

func (m *Module) StartLogin(ctx context.Context, region string) (core.LoginSession, error) {
	if region == "" {
		region = "cn"
	}
	prod := productFor(region)
	opt := traectl.LoginOptions{
		LoginHost:   "https://www.trae.cn",
		APIHost:     "https://api.trae.cn",
		OpenBrowser: false,
	}
	if prod.Edition == traectl.EditionIntl {
		opt.LoginHost = "https://www.trae.ai"
		opt.APIHost = "https://ug-normal.trae.ai"
	}
	// 17388 是固定端口：发起新登录前先关掉旧会话（否则 bind 失败）。
	m.mu.Lock()
	for _, ls := range m.sessions {
		if ls == nil || ls.sess == nil {
			continue
		}
		ls.sess.Close() // 释放 17388，让新会话能绑定
		if !ls.done {
			ls.done = true
			ls.err = "已被新的登录会话取代，请在最新一次登录里完成授权"
		}
	}
	m.mu.Unlock()
	// 固定 17388 起本地回调 + 在线探测服务（授权页会探 127.0.0.1:17388 判客户端在线）。
	sess, err := traectl.StartLoginWithFixedCallback(prod, opt, traectl.TraeCallbackPort)
	if err != nil {
		return core.LoginSession{}, err
	}
	m.mu.Lock()
	m.sessions[sess.ID] = &loginSession{sess: sess, product: prod.Key, started: time.Now()}
	m.mu.Unlock()
	// 参考实现（workbuddy2api-panel internal/panel/trae_login.go）的实测结论：
	// 直接打开 /authorization 在「认证中」会因拿不到登录态而显示「登录失败 网络错误」，
	// 必须先去站点登录页（/login?redirect_url=<authorization>），登录完成后站点自己
	// 跳回授权页。所以 AuthURL 给登录跳转页，AuthURL2 给授权页，NeedLoginFirst=true。
	loginHost := "https://www.trae.cn"
	if prod.Edition == traectl.EditionIntl {
		loginHost = "https://www.trae.ai"
	}
	loginURL := loginHost + "/login?redirect_url=" + url.QueryEscape(sess.URL)
	return core.LoginSession{
		SessionID:      sess.ID,
		AuthURL:        loginURL,
		AuthURL2:       sess.URL,
		NeedLoginFirst: true,
		Message:        "先打开登录页完成 Trae 登录（登录成功会自动跳到授权页，回调 http://127.0.0.1:17388/authorize）；若已登录，直接打开授权页链接",
	}, nil
}

func (m *Module) PollLogin(ctx context.Context, sessionID string) (core.LoginResult, error) {
	m.mu.Lock()
	ls := m.sessions[sessionID]
	m.mu.Unlock()
	if ls == nil {
		return core.LoginResult{}, fmt.Errorf("unknown trae login session")
	}
	m.mu.Lock()
	if ls.err != "" {
		e := ls.err
		m.mu.Unlock()
		return core.LoginResult{Done: true, Error: e}, nil
	}
	m.mu.Unlock()
	st := ls.sess.Status()
	switch st["state"] {
	case "success":
		// 成功后把快照落盘到账号目录（一次性）
		m.mu.Lock()
		done := ls.done
		uid, _ := st["user_id"].(string)
		m.mu.Unlock()
		if !done {
			snap := ls.sess.Snapshot()
			if snap != nil {
				if err := m.saveSnapshot(snap); err != nil {
					return core.LoginResult{Done: true, Error: "保存凭据失败: " + err.Error()}, nil
				}
				m.mu.Lock()
				ls.done = true
				ls.uid = snap.UserID
				ls.label = snap.Product + " / " + snap.UserID
				m.mu.Unlock()
				uid = snap.UserID
			}
		}
		ls.sess.Close() // 拿到凭据后关掉 17388 监听，不占端口
		return core.LoginResult{Done: true, UID: uid, Label: ls.label, Message: "Trae 登录成功"}, nil
	case "error":
		err, _ := st["error"].(string)
		ls.sess.Close()
		return core.LoginResult{Done: true, Error: err}, nil
	default:
		return core.LoginResult{Done: false, Message: "等待浏览器授权"}, nil
	}
}

func (m *Module) saveSnapshot(snap *traectl.CredentialSnapshot) error {
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	safe := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
				b.WriteRune(r)
			} else {
				b.WriteByte('_')
			}
		}
		if b.Len() == 0 {
			return "unknown"
		}
		return b.String()
	}
	name := fmt.Sprintf("%s-%s.json", safe(snap.Product), safe(snap.UserID))
	path := filepath.Join(m.dir, name)
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// HandleCallback 实现 core.CallbackHandler：把回调 query 交给会话换票。
func (m *Module) HandleCallback(q url.Values) (bool, string) {
	// 回调必须带授权码类参数；否则视为探测/误入，不认领。
	if q.Get("authCodeInfo") == "" && q.Get("code") == "" && q.Get("authCode") == "" && q.Get("error_code") == "" {
		return false, ""
	}
	m.mu.Lock()
	var target *loginSession
	// 优先按 login_trace_id / state 匹配（授权 URL 里带的就是它）
	trace := q.Get("login_trace_id")
	if trace == "" {
		trace = q.Get("state")
	}
	if trace != "" {
		for id, ls := range m.sessions {
			if id == trace || ls.sess.LoginTraceID() == trace {
				target = ls
				break
			}
		}
	}
	if target == nil {
		// 兜底：取最近创建且未完成的会话
		var newest time.Time
		for _, ls := range m.sessions {
			if ls.started.After(newest) {
				target = ls
				newest = ls.started
			}
		}
	}
	m.mu.Unlock()
	if target == nil {
		return false, ""
	}
	if _, err := target.sess.ProcessCallback(q.Encode()); err != nil {
		return true, "登录失败：" + err.Error()
	}
	return true, "授权成功，凭据已保存"
}

// ===== 签到 =====

func (m *Module) Checkin(ctx context.Context) (core.CheckinResult, error) {
	accs := m.accounts("")
	if len(accs) == 0 {
		return core.CheckinResult{Status: core.CheckinFailed, Message: "trae 没有账号（请先登录）", At: time.Now()}, nil
	}
	items, _ := m.CheckinAll(ctx)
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
		return core.Balance{}, errors.New("trae 没有账号（请先登录）")
	}
	u, err := acc.store.EntUsage(ctx)
	if err != nil {
		return core.Balance{}, err
	}
	// 逐包求和（2026-12-20 修）：
	// 以前用 u.UsageSummary.Remaining() = total_amount - consumed_amount，
	// 但 SigninHub sh_trae.py 实测原文：「total_amount 是『历史获得总量』不是余额，
	// total_amount - consumed_amount 也不可靠（会随套餐变化跳变），唯一稳定的是逐包求和」。
	// wb6 的 TraeCreditsUsage 也是 Σ max(credits_limit - credits_amount, 0)。
	rem, limit, used := u.SumPacks()
	if limit <= 0 {
		// 逐包拿不到（上游没给 quota.credits_limit，如国际版）→ 回退旧口径，但标注
		return core.Balance{
			Available: u.UsageSummary.Remaining(),
			Used:      u.UsageSummary.ConsumedAmount,
			Unit:      "credit",
			Note:      fmt.Sprintf("总额度 %.0f（逐包无额度，回退汇总口径）", u.UsageSummary.TotalAmount),
			FetchedAt: time.Now(),
		}, nil
	}
	return core.Balance{
		Available: rem,
		Used:      used,
		Unit:      "credit",
		Note:      fmt.Sprintf("逐包求和：上限 %.0f", limit),
		FetchedAt: time.Now(),
	}, nil
}

// ===== 反代 =====

// Models 返回 trae 模型目录。
//
// 2026-12-20 改：**优先动态拉官方 model_list**（traectl.FetchModelList，照 ah5），
// 再拿 DefaultCatalog 的元信息（倍率/上下文/展示名）去补匹配到的 ID；
// 动态拉不到（没账号/网络错）才回退硬编码 DefaultCatalog。
//
// 为什么：对 docs.trae.cn 内置模型页核实，硬编码表已与官方大幅偏离（缺 GLM-5.4、
// DeepSeek-V4.1-Flash-1214、MiniMax-M4 等，还留着已下线的模型）。
func (m *Module) Models(ctx context.Context) ([]core.ModelInfo, error) {
	acc := m.pick("")
	prod := traectl.ProductByKeyOrZero("trae-cn")
	if acc != nil {
		prod = acc.product
	}
	cat := traectl.DefaultCatalog(prod)
	byID := map[string]traectl.Model{}
	for _, mm := range cat.Models {
		byID[mm.ID] = mm
	}

	// 动态优先
	if acc != nil && acc.store != nil {
		entries := acc.store.CachedModelList(ctx)
		if len(entries) == 0 {
			if e := traectl.ModelListLastErr(); e != nil {
				core.Logf("warn", "trae", "model_list 拉取失败，回退硬编码目录: "+e.Error())
			}
		}
		if len(entries) > 0 {
			core.Logf("info", "trae", fmt.Sprintf("模型目录：动态 %d 个（来源 %s）", len(entries), traectl.ModelListSource()))
			if n := traectl.ModelListLegacyNote(); n != "" {
				core.Logf("warn", "trae", n)
			}
			out := make([]core.ModelInfo, 0, len(entries))
			for _, e := range entries {
				mi := core.ModelInfo{ID: e.ID, Name: firstNonEmpty(e.Display, e.ID)}
				mi.Name = FixDisplayName(e.ID, mi.Name)
				mi.ContextWindow = e.ContextWindow
				mi.Rate = e.Rate
				mi.Thinking = e.Thinking
				mi.Efforts = e.Efforts
				mi.DefaultEffort = e.DefaultEffort
				// 官方目录没有货币价格，只有倍率（照 trae2api-hub：price 留空不编）。
				if e.Rate > 0 {
					mi.Description = fmt.Sprintf("倍率 %.2f", e.Rate)
				}
				// 上下文/倍率若上游没给，再用硬编码表补（有就补，没有就留空）。
				if mm, ok := byID[e.ID]; ok {
					if mi.ContextWindow == 0 {
						mi.ContextWindow = int64(mm.ContextWindow)
					}
					if mi.Rate == 0 {
						mi.Rate = mm.ConsumptionRate
						if mi.Rate > 0 {
							mi.Description = fmt.Sprintf("倍率 %.2f", mi.Rate)
						}
					}
				}
				// 官方公开的积分消耗速度优先于上游（上游 remote 目录对部分模型给 0 或旧值）。
				// 来源：docs.trae.cn/ide_limited-time-discount-for-builtin-models.md
				if r, ok := OfficialRate(e.ID); ok {
					mi.Rate = r
					mi.Description = fmt.Sprintf("倍率 %.2f（官方消耗速度）", r)
				}
				out = append(out, mi)
			}
			return out, nil
		}
	}

	// 回退硬编码
	out := make([]core.ModelInfo, 0, len(cat.Models))
	for _, mm := range cat.Models {
		out = append(out, core.ModelInfo{
			ID:            mm.ID,
			Name:          firstNonEmpty(mm.Display, mm.ID),
			ContextWindow: int64(mm.ContextWindow),
			Description:   fmt.Sprintf("倍率 %.2f", mm.ConsumptionRate),
			Rate:          mm.ConsumptionRate,
		})
	}
	return out, nil
}

// ModelDiag 实现 core.ModelDiagProvider：告知模型目录的真实来源与失败原因。
//
// 排查时不必猜「是动态拉到了还是回退了硬编码」：这里直接给出 source / 错误 /
// legacy 提示。会实际发一次目录请求（带 30 分钟缓存，不会每次打上游）。
func (m *Module) ModelDiag(ctx context.Context) (any, error) {
	acc := m.pick("")
	diag := map[string]any{
		"agent": "trae",
	}
	if acc == nil || acc.store == nil {
		diag["account"] = false
		diag["note"] = "没有 trae 账号（未登录），模型目录将回退硬编码 DefaultCatalog"
		return diag, nil
	}
	diag["account"] = true
	if acc.product.Edition == traectl.EditionIntl {
		diag["edition"] = "intl"
	} else {
		diag["edition"] = "cn"
	}
	entries := acc.store.CachedModelList(ctx)
	diag["count"] = len(entries)
	diag["source"] = traectl.ModelListSource()
	if note := traectl.ModelListLegacyNote(); note != "" {
		diag["legacy_note"] = note
	}
	if e := traectl.ModelListLastErr(); e != nil {
		diag["last_error"] = e.Error()
	}
	if len(entries) > 0 {
		sample := entries
		if len(sample) > 8 {
			sample = sample[:8]
		}
		out := make([]map[string]any, 0, len(sample))
		for _, e := range sample {
			out = append(out, map[string]any{
				"id": e.ID, "display": e.Display,
				"context_window": e.ContextWindow, "rate": e.Rate,
			})
		}
		diag["sample"] = out
	}
	return diag, nil
}

func (m *Module) Chat(ctx context.Context, req core.ChatRequest) (core.ChatResponse, error) {
	acc := m.pick("")
	if acc == nil {
		return core.ChatResponse{}, errors.New("trae 没有账号（请先登录）")
	}
	msgs := make([]traectl.ChatMessage, 0, len(req.Messages))
	for _, mm := range req.Messages {
		msgs = append(msgs, traectl.ChatMessage{Role: mm.Role, Parts: []traectl.ChatPart{{Type: "text", Text: mm.Content}}})
	}
	cl := &traectl.Client{
		Store: acc.store,
		Base:  chatBaseOf(acc.product),
	}
	agg, err := cl.Aggregate(ctx, traectl.ChatRequest{Model: req.Model, Messages: msgs})
	if err != nil {
		return core.ChatResponse{}, err
	}
	resp := core.ChatResponse{ID: newID(), Model: req.Model, Content: agg.Content}
	if agg.Usage != nil {
		resp.Usage = core.Usage{PromptTokens: agg.Usage.PromptTokens, CompletionTokens: agg.Usage.CompletionTokens}
	}
	return resp, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "trae-" + hex.EncodeToString(b)
}
