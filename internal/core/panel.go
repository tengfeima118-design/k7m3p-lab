package core

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// 网关自带的面板与状态接口：四个功能分区（登录/签到/反代/查询模型余额）的接入情况
// + 每个分区的实际操作入口 + 四家共用的统一面板（单页面、左侧导航）。

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func agentView(a *Agent) map[string]any {
	return map[string]any{
		"id": a.ID, "name": a.Name, "model_prefix": a.ModelPrefix,
		"regions": a.Regions, "zones": a.Zones(),
	}
}

// RegisterGatewayRoutes 注册网关自身路由（健康、模块/分区总览、面板）。
func RegisterGatewayRoutes(mux *http.ServeMux, reg *Registry, started time.Time) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "k7m3p-gateway"})
	})

	// 四个功能分区的总览：每个 agent 的每个分区是否已接入模块。
	mux.HandleFunc("GET /panel/api/overview", func(w http.ResponseWriter, r *http.Request) {
		agents := []map[string]any{}
		for _, a := range reg.All() {
			agents = append(agents, agentView(a))
		}
		filled := 0
		total := 0
		for _, a := range reg.All() {
			for _, z := range a.Zones() {
				total++
				if z.Filled {
					filled++
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "uptime_sec": int(time.Since(started).Seconds()),
			"zones": Zones, "zone_labels": zoneLabels,
			"agents": agents, "filled": filled, "total": total,
		})
	})

	// 单 agent 的四分区详情
	mux.HandleFunc("GET /panel/api/agents/{id}/zones", func(w http.ResponseWriter, r *http.Request) {
		a, ok := reg.Get(r.PathValue("id"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown agent"})
			return
		}
		writeJSON(w, http.StatusOK, agentView(a))
	})

	// 单 agent 状态汇总：账号 / 最近余额 / 用量计数 / 429 冷却 / 接入情况。
	mux.HandleFunc("GET /panel/api/agents/{id}/state", func(w http.ResponseWriter, r *http.Request) {
		a, ok := reg.Get(r.PathValue("id"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown agent"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		accounts := []AccountInfo{}
		if al, ok := a.Login().(AccountLister); ok {
			accounts = al.Accounts(ctx)
		}
		if al, ok := a.Quota().(AccountLister); ok && len(accounts) == 0 {
			accounts = al.Accounts(ctx)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "agent": a.ID, "name": a.Name, "zones": a.Zones(),
			"accounts": accounts,
			"quota":    LatestQuota(a.ID),
			"checkin":  LatestCheckin(a.ID),
			"stats":    Stats.Get(a.ID),
			"limits":   Limits.List(a.ID),
		})
	})

	// 网关设置：读/改 api_key（空 = 不鉴权，与 wb2api 同语义）。
	mux.HandleFunc("GET /panel/api/settings", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"api_key_empty": Cfg().APIKey == "", "api_key_set": Cfg().APIKey != ""})
	})
	mux.HandleFunc("POST /panel/api/settings/api_key", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			APIKey string `json:"api_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
			return
		}
		if err := SetAPIKey(req.APIKey); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "api_key_empty": Cfg().APIKey == ""})
	})

	mux.HandleFunc("GET /panel/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(panelHTML))
	})
}
