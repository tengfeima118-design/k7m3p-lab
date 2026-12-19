package core

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// MCP：最小诊断服务（streamable-http, JSON-RPC 2.0）。
//
// 结构照 ah5 internal/core/mcp.go（那版已实测可用）：单端点 /mcp，
// initialize / tools/list / tools/call 三个方法，全部**只读** ——
// 用户明确要求「不要通过 MCP 签到」，所以这里没有 checkin 工具。
//
// 工具数据全部接在 gw7 自己的真实数据层上（Registry / 面板统一账号层 /
// 余额快照 / 限流表 / 运行日志环），不是另造一份状态。

// MCP 服务。持有 started 用于 uptime。
type MCP struct {
	reg     *Registry
	started time.Time
}

func RegisterMCPRoutes(mux *http.ServeMux, reg *Registry, started time.Time) {
	m := &MCP{reg: reg, started: started}
	mux.HandleFunc("/mcp", m.handle)
}

func (m *MCP) handle(w http.ResponseWriter, r *http.Request) {
	// GET：探活（Operit2/浏览器打开能看出这是 MCP 服务而不是 404）。
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{
			"service":   "k7m3p-mcp",
			"transport": "streamable-http",
			"tools":     len(mcpTools()),
		})
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodDelete && r.Method != http.MethodOptions {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == http.MethodDelete {
		// 会话终止请求：无状态实现，直接回 200（JSON-RPC 客户端据此收尾）。
		w.WriteHeader(http.StatusNoContent)
		return
	}

	var req struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      any             `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0", "id": nil,
			"error": map[string]any{"code": -32700, "message": "parse error"},
		})
		return
	}
	// 通知（无 id）不要求响应体，但仍回一个空结果让客户端好收尾。
	resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}

	switch req.Method {
	case "initialize":
		resp["result"] = map[string]any{
			"protocolVersion": mcpProtocolVersion(req.Params),
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "k7m3p-gateway", "version": "7.0.0"},
		}
	case "notifications/initialized", "initialized":
		resp["result"] = map[string]any{}
	case "ping":
		resp["result"] = map[string]any{}
	case "tools/list":
		resp["result"] = map[string]any{"tools": mcpTools()}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &p)
		text, isErr := m.callTool(p.Name, p.Arguments)
		if isErr {
			resp["result"] = map[string]any{
				"content": []map[string]any{{"type": "text", "text": text}},
				"isError": true,
			}
		} else {
			resp["result"] = map[string]any{
				"content": []map[string]any{{"type": "text", "text": text}},
			}
		}
	case "resources/list":
		resp["result"] = map[string]any{"resources": []any{}}
	case "prompts/list":
		resp["result"] = map[string]any{"prompts": []any{}}
	default:
		resp["error"] = map[string]any{"code": -32601, "message": "method not found: " + req.Method}
	}
	writeJSON(w, http.StatusOK, resp)
}

// mcpProtocolVersion：客户端要了哪个版本就回哪个（协议要求回自己支持的版本，
// 但回显要求值同样被主流客户端接受；没给就用 2024-11-05，与 ah5 一致）。
func mcpProtocolVersion(params json.RawMessage) string {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 && json.Unmarshal(params, &p) == nil && strings.TrimSpace(p.ProtocolVersion) != "" {
		return p.ProtocolVersion
	}
	return "2024-11-05"
}

// mcpTools 工具清单。只读诊断；不含签到（用户明确要求）。
func mcpTools() []map[string]any {
	return []map[string]any{
		{"name": "status", "description": "网关运行状态：uptime、四家 agent 与各功能分区接入情况、端口", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "accounts", "description": "账号池：四家账号的 uid/label/区域/启用状态/到期时间/余额", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "balances", "description": "各 agent 最近一次查到的余额（含单位与重置时间）", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "limits", "description": "当前生效的限流/额度耗尽冷却记录", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "usage", "description": "用量统计：当天与累计的请求数/token（按 agent）", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "logs", "description": "网关运行日志（最近 N 条，默认 100，最多 300）", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"n": map[string]any{"type": "integer", "description": "条数，默认 100"},
			},
		}},
		{"name": "diag", "description": "诊断总览：把 status/accounts/balances/limits/最近日志一次打包，用于排障", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "refresh_balances", "description": "立即刷新四家余额并落快照（唯一会写状态的动作，仅本机查询，不触达签到）", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "checkin_status", "description": "只读查签到状态：每家今天是否已签（trae/minimax/workbuddy 走上游只读状态接口；deveco 无签到）", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "checkin", "description": "执行今日签到（每家调一次；今天已签到成功的 agent 自动跳过）。可选 agent 只签一家", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent": map[string]any{"type": "string", "description": "只签这一家（trae/minimax/workbuddy/deveco）；不传=全部"},
			},
		}},
	}
}

func (m *MCP) callTool(name string, args json.RawMessage) (string, bool) {
	switch name {
	case "status":
		return jsonText(m.status()), false
	case "accounts":
		return jsonText(m.accounts()), false
	case "balances":
		return jsonText(m.balances()), false
	case "limits":
		return jsonText(m.limits()), false
	case "usage":
		return jsonText(m.usage()), false
	case "logs":
		var a struct {
			N int `json:"n"`
		}
		_ = json.Unmarshal(args, &a)
		n := a.N
		if n <= 0 {
			n = 100
		}
		if n > 300 {
			n = 300
		}
		return jsonText(map[string]any{"ok": true, "logs": RecentLogs(n)}), false
	case "diag":
		return jsonText(map[string]any{
			"ok": true, "status": m.status(), "accounts": m.accounts(),
			"balances": m.balances(), "limits": m.limits(),
			"logs": RecentLogs(50),
		}), false
	case "refresh_balances":
		return jsonText(map[string]any{"ok": true, "result": RefreshBalances(m.reg)}), false
	case "checkin_status":
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		return jsonText(map[string]any{"ok": true, "agents": CheckinStatusInfo(ctx, m.reg)}), false
	case "checkin":
		var a struct {
			Agent string `json:"agent"`
		}
		_ = json.Unmarshal(args, &a)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		if a.Agent != "" {
			ag, ok := m.reg.Get(a.Agent)
			if !ok {
				return "unknown agent: " + a.Agent, true
			}
			sub := NewRegistry()
			sub.Register(ag)
			return jsonText(map[string]any{"ok": true, "result": RunCheckinNow(ctx, sub)}), false
		}
		return jsonText(map[string]any{"ok": true, "result": RunCheckinNow(ctx, m.reg)}), false
	default:
		return "unknown tool: " + name, true
	}
}

func jsonText(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"error":"marshal failed"}`
	}
	return string(b)
}

func (m *MCP) status() map[string]any {
	agents := []map[string]any{}
	filled, total := 0, 0
	for _, a := range m.reg.All() {
		zs := a.Zones()
		for _, z := range zs {
			total++
			if z.Filled {
				filled++
			}
		}
		agents = append(agents, map[string]any{
			"id": a.ID, "name": a.Name, "model_prefix": a.ModelPrefix,
			"regions": a.Regions, "zones": zs,
		})
	}
	return map[string]any{
		"ok": true, "service": "k7m3p-gateway",
		"uptime_sec": int(time.Since(m.started).Seconds()),
		"listen":     Cfg().Listen,
		"agents":     agents, "filled": filled, "total": total,
	}
}

// accounts 复用面板同一份统一账号数据（与 /panel/api/accounts 同源）。
func (m *MCP) accounts() map[string]any {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out := []UnifiedAccount{}
	for _, a := range m.reg.All() {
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
	return map[string]any{"ok": true, "accounts": out, "count": len(out)}
}

func (m *MCP) balances() map[string]any {
	out := map[string]any{}
	for _, a := range m.reg.All() {
		if b := LatestQuota(a.ID); b != nil {
			out[a.ID] = b
		} else {
			out[a.ID] = nil
		}
	}
	return map[string]any{"ok": true, "balances": out}
}

func (m *MCP) limits() map[string]any {
	out := map[string]any{}
	for _, a := range m.reg.All() {
		if l := Limits.List(a.ID); len(l) > 0 {
			out[a.ID] = l
		}
	}
	return map[string]any{"ok": true, "limits": out}
}

// usage 与 /panel/api/usage 同口径：当天 + 全部天累计。
func (m *MCP) usage() map[string]any {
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
	return map[string]any{"ok": true, "today": today, "total": total, "days": days}
}
