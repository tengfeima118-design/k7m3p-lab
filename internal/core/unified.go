package core

import (
	"context"
	"net/http"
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
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "today": today, "total": total, "days": days,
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
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "days": days, "points": BalanceHistory(days)})
	})

	// 模型与档位：四家模型合并。
	mux.HandleFunc("GET /panel/api/models", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		out := []map[string]any{}
		for _, a := range reg.All() {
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

	// 运行日志。
	mux.HandleFunc("GET /panel/api/logs", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "logs": RecentLogs(200)})
	})
}
