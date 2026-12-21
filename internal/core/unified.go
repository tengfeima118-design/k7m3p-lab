package core

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 四家共用一个面板的统一数据层：一个接口返回四家合并的数据，每条带 agent 字段。

// Package 积分/额度构成的一条（额度包）。
type Package struct {
	Agent    string     `json:"agent"`
	Name     string     `json:"name"`
	Remain   float64    `json:"remain,omitempty"`
	Total    float64    `json:"total,omitempty"`
	Used     float64    `json:"used,omitempty"`
	ExpireAt *time.Time `json:"expire_at,omitempty"`
	Note     string     `json:"note,omitempty"`
}

// PackageLister 可选接口：模块实现它，面板就能显示积分构成。
type PackageLister interface {
	Packages(ctx context.Context) ([]Package, error)
}

// UnifiedAccount 面板账号池的一行（四家混排）。
type UnifiedAccount struct {
	Agent       string     `json:"agent"`
	AgentName   string     `json:"agent_name"`
	UID         string     `json:"uid"`
	Label       string     `json:"label,omitempty"`
	Region      string     `json:"region,omitempty"`
	Enabled     bool       `json:"enabled"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	Balance     *Balance   `json:"balance,omitempty"`
	Limits      []Cooldown `json:"limits,omitempty"`
	Zones       []ZoneCap  `json:"zones,omitempty"`
	ModelPrefix string     `json:"model_prefix,omitempty"`
}

// ===== 运行日志（内存环形，最近 N 条） =====

type LogEntry struct {
	At    time.Time `json:"at"`
	Level string    `json:"level"`
	Agent string    `json:"agent,omitempty"`
	Msg   string    `json:"msg"`
}

var logs = struct {
	mu  sync.Mutex
	buf []LogEntry
}{}

const logCap = 300

func Logf(level, agent, msg string) {
	logs.mu.Lock()
	defer logs.mu.Unlock()
	logs.buf = append(logs.buf, LogEntry{At: time.Now(), Level: level, Agent: agent, Msg: msg})
	if len(logs.buf) > logCap {
		logs.buf = logs.buf[len(logs.buf)-logCap:]
	}
}

func RecentLogs(n int) []LogEntry {
	logs.mu.Lock()
	defer logs.mu.Unlock()
	if n <= 0 || n > len(logs.buf) {
		n = len(logs.buf)
	}
	out := make([]LogEntry, 0, n)
	for i := len(logs.buf) - n; i < len(logs.buf); i++ {
		out = append(out, logs.buf[i])
	}
	return out
}

// RegisterUnifiedRoutes 注册四家共用的统一面板接口。
func RegisterUnifiedRoutes(mux *http.ServeMux, reg *Registry) {

	// 账号池：四家账号混排一张表（每条带 agent）。
	mux.HandleFunc("GET /panel/api/accounts", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		out := []UnifiedAccount{}
		for _, a := range reg.All() {
			var accs []AccountInfo
			if al, ok := a.Login().(AccountLister); ok {
				accs = al.Accounts(ctx)
			}
			if len(accs) == 0 {
				if al, ok := a.Quota().(AccountLister); ok {
					accs = al.Accounts(ctx)
				}
			}
			for _, ai := range accs {
				out = append(out, UnifiedAccount{
					Agent: a.ID, AgentName: a.Name, UID: ai.UID, Label: ai.Label,
					Region: ai.Region, Enabled: ai.Enabled, ExpiresAt: ai.ExpiresAt,
					Balance: LatestQuota(a.ID), Limits: Limits.List(a.ID),
					Zones: a.Zones(), ModelPrefix: a.ModelPrefix,
				})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "accounts": out, "count": len(out)})
	})

	// 用量：当天 + 累计（按 agent）。
	mux.HandleFunc("GET /panel/api/usage", func(w http.ResponseWriter, r *http.Request) {
		today := UsageDay("")
		days := UsageDays()
		total := map[string]*AgentStats{}
		for _, d := range days {
			for agent, st := range UsageDay(d) {
				t := total[agent]
				if t == nil {
					t = &AgentStats{}
					total[agent] = t
				}
				t.Requests += st.Requests
				t.OK += st.OK
				t.Errors += st.Errors
				t.PromptTokens += st.PromptTokens
				t.CompTokens += st.CompTokens
			}
		}

		// 时间窗口（照 wb2api：from/to 显式区间，hours 滚动窗口，hours=0 全部历史；
		// 都不给 = 近 72 小时，与 wb2api 缺省一致）。统计按天文件聚合，
		// 所以窗口边界落到「本地日」：整天的数据要么全算要么全不算。
		q := r.URL.Query()
		now := time.Now()
		from := parseUsageTime(q.Get("from"))
		to := parseUsageTime(q.Get("to"))
		if from.IsZero() && to.IsZero() {
			hours := 72
			if v := q.Get("hours"); v != "" {
				if n, err := strconv.Atoi(v); err == nil && n >= 0 {
					hours = n
				}
			}
			if hours > 0 {
				from = now.Add(-time.Duration(hours) * time.Hour)
			}
		}
		var winDays []string
		for _, d := range days {
			t, err := time.ParseInLocation("2006-01-02", d, time.Local)
			if err != nil {
				continue
			}
			if !from.IsZero() && t.Add(24*time.Hour).Before(from) {
				continue
			}
			if !to.IsZero() && t.After(to) {
				continue
			}
			winDays = append(winDays, d)
		}
		byAgent := map[string]*AgentStats{}
		byModel := map[string]*AgentStats{}
		series := []map[string]any{}
		for i := len(winDays) - 1; i >= 0; i-- {
			d := winDays[i]
			p, c, rq := int64(0), int64(0), int64(0)
			for agent, st := range UsageDay(d) {
				t := byAgent[agent]
				if t == nil {
					t = &AgentStats{}
					byAgent[agent] = t
				}
				t.Requests += st.Requests
				t.OK += st.OK
				t.Errors += st.Errors
				t.PromptTokens += st.PromptTokens
				t.CompTokens += st.CompTokens
				p += st.PromptTokens
				c += st.CompTokens
				rq += st.Requests
			}
			for k, st := range UsageDayModels(d) {
				t := byModel[k]
				if t == nil {
					t = &AgentStats{}
					byModel[k] = t
				}
				t.Requests += st.Requests
				t.OK += st.OK
				t.Errors += st.Errors
				t.PromptTokens += st.PromptTokens
				t.CompTokens += st.CompTokens
			}
			series = append(series, map[string]any{
				"day": d, "prompt": p, "completion": c,
				"total": p + c, "requests": rq,
			})
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "today": today, "total": total, "days": days,
			"today_models": UsageDayModels(""), "models": usageModelsTotal(days),
			"window_days": winDays, "by_account": byAgent, "by_model": byModel,
			"series": series, "buckets": len(winDays),
			"window_from": from, "window_to": to,
		})
	})

	// 积分构成：四家的额度包合并。
	mux.HandleFunc("GET /panel/api/packages", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		out := []Package{}
		for _, a := range reg.All() {
			if pl, ok := a.Quota().(PackageLister); ok {
				ps, err := pl.Packages(ctx)
				if err != nil {
					Logf("warn", a.ID, "积分构成查询失败: "+err.Error())
					continue
				}
				out = append(out, ps...)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "packages": out})
	})

	// 余额趋势：落盘的余额快照。
	mux.HandleFunc("GET /panel/api/balance_history", func(w http.ResponseWriter, r *http.Request) {
		days := 30
		if v := r.URL.Query().Get("days"); v != "" {
			n := 0
			for _, c := range v {
				if c >= '0' && c <= '9' {
					n = n*10 + int(c-'0')
				}
			}
			if n > 0 && n <= 365 {
				days = n
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "days": days, "points": BalanceHistory(days),
			"daily": DailyFlows(days), "samples": BalancePointCount(),
		})
	})

	// 模型与档位：四家模型合并。支持 ?agent=trae 只查一家；每条带 rate（统一倍率，0=未知）。
	mux.HandleFunc("GET /panel/api/models", func(w http.ResponseWriter, r *http.Request) {
		want := r.URL.Query().Get("agent")
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		out := []map[string]any{}
		for _, a := range reg.All() {
			if want != "" && a.ID != want {
				continue
			}
			rel := a.Relay()
			if rel == nil {
				continue
			}
			ms, err := rel.Models(ctx)
			if err != nil {
				Logf("warn", a.ID, "模型列表查询失败: "+err.Error())
				continue
			}
			for _, m := range ms {
				out = append(out, map[string]any{
					"agent": a.ID, "id": m.ID, "name": m.Name,
					"context_window": m.ContextWindow, "max_output": m.MaxOutput,
					"description": m.Description,
					"input_price": m.InputPrice, "output_price": m.OutputPrice,
					"rate":           m.Rate,
					"thinking":       m.Thinking,
					"efforts":        m.Efforts,
					"default_effort": m.DefaultEffort,
				})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "models": out})
	})

	// API 接口设置：api_key、监听地址、端口。
	mux.HandleFunc("GET /panel/api/config", func(w http.ResponseWriter, r *http.Request) {
		c := Cfg()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "api_key_set": c.APIKey != "", "api_key_empty": c.APIKey == "",
			"listen": c.Listen, "base_url": "/v1",
			"routes": []string{"/v1/models", "/v1/chat/completions"},
		})
	})

	// 立即刷新四家余额（面板按钮；自动每 30 分钟也会跑一次）。
	mux.HandleFunc("POST /panel/api/refresh_balances", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": RefreshBalances(reg)})
	})

	// 运行日志。
	mux.HandleFunc("GET /panel/api/logs", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "logs": RecentLogs(200)})
	})

	// token 保活：读状态（上次保活时间/结果 + 排程小时）。
	mux.HandleFunc("GET /panel/api/keepalive", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, KeepaliveStatus())
	})

	// token 保活：手动触发一次全量刷新（照 wb6 的 POST /panel/api/keepalive_all）。
	mux.HandleFunc("POST /panel/api/keepalive_all", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
		defer cancel()
		res := RefreshAllTokens(ctx, reg)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "started": true, "result": res})
	})
}

// 下游 Key 管理 + API 接入信息（照 wb2api internal/panel/access.go 的路由）。
func RegisterAccessRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /panel/api/access", func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if l := Cfg().Listen; l != "" {
			host = l
		}
		base := "http://" + host
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "openai_base_url": base + "/v1", "claude_base_url": base,
			"auth_header": "Authorization: Bearer <你的 Key> 或 x-api-key: <你的 Key>",
			"has_dkeys":   true,
		})
	})

	mux.HandleFunc("GET /panel/api/dkeys", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "keys": DKeys.List()})
	})

	mux.HandleFunc("POST /panel/api/dkeys", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name          string  `json:"name"`
			Unlimited     *bool   `json:"unlimited"`
			CreditLimit   float64 `json:"credit_limit"`
			MaxConcurrent *int    `json:"max_concurrent"`
			RatePerMinute *int    `json:"rate_per_minute"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
			return
		}
		unlimited := body.Unlimited == nil || *body.Unlimited
		mc, rpm := 0, 0
		if body.MaxConcurrent != nil {
			mc = *body.MaxConcurrent
		}
		if body.RatePerMinute != nil {
			rpm = *body.RatePerMinute
		}
		k, secret, err := DKeys.Create(strings.TrimSpace(body.Name), unlimited, body.CreditLimit, mc, rpm)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		Logf("info", "", "已创建下游 API Key id="+k.ID+" name="+k.Name)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "key": k, "secret": secret})
	})

	mux.HandleFunc("POST /panel/api/dkeys/{id}/toggle", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Enabled bool `json:"enabled"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if !DKeys.SetEnabled(r.PathValue("id"), body.Enabled) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "key not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /panel/api/dkeys/{id}/remove", func(w http.ResponseWriter, r *http.Request) {
		if !DKeys.Delete(r.PathValue("id")) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "key not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
}

// parseUsageTime 解析时间查询参数：unix 秒/毫秒 或 RFC3339（照 wb2api 的
// parseTimeParam）。空串与非法值返零值 = 该侧不设界。
func parseUsageTime(v string) time.Time {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		if n <= 0 {
			return time.Time{}
		}
		if n > 1e12 {
			return time.UnixMilli(n)
		}
		return time.Unix(n, 0)
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t
	}
	if t, err := time.ParseInLocation("2006-01-02", v, time.Local); err == nil {
		return t
	}
	return time.Time{}
}

// usageModelsTotal 汇总所有天的按模型用量（key: agent|model）。
func usageModelsTotal(days []string) map[string]*AgentStats {
	out := map[string]*AgentStats{}
	for _, d := range days {
		for k, st := range UsageDayModels(d) {
			t := out[k]
			if t == nil {
				t = &AgentStats{}
				out[k] = t
			}
			t.Requests += st.Requests
			t.OK += st.OK
			t.Errors += st.Errors
			t.PromptTokens += st.PromptTokens
			t.CompTokens += st.CompTokens
		}
	}
	return out
}
