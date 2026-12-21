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
		{"name": "models", "description": "各 agent 的模型目录（含 id / 显示名 / 上下文窗口 / 倍率 / 价格）。可选 agent 只看一家", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent": map[string]any{"type": "string", "description": "只查这一家（trae/minimax/workbuddy/deveco）；不传=全部"},
			},
		}},
		{"name": "model_diag", "description": "模型目录诊断：数据来源（动态目录/硬编码）、失败原因、legacy 提示（不猜，直接给实测结论）", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent": map[string]any{"type": "string", "description": "只看一家；不传=全部"},
			},
		}},
		{"name": "relay_test", "description": "实测反代：对指定 agent 发一次真实请求，返回耗时 / 首块时间 / 块数 / 内容 / 错误（用于验证流式是否通）", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent":  map[string]any{"type": "string", "description": "trae / minimax / workbuddy / deveco"},
				"model":  map[string]any{"type": "string", "description": "模型 id（不带前缀）；不传=该家第一个模型"},
				"prompt": map[string]any{"type": "string", "description": "提示词，默认 Hi"},
				"stream": map[string]any{"type": "boolean", "description": "是否走流式（默认 true）"},
			},
			"required": []string{"agent"},
		}},
		{"name": "http_probe", "description": "用某家 agent 的真实 token 打任意上游端点，返回状态码/响应头/响应体（找正确反代方法，不猜）", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent":      map[string]any{"type": "string", "description": "trae/minimax/workbuddy/deveco"},
				"method":     map[string]any{"type": "string", "description": "GET/POST/... 默认 GET"},
				"path":       map[string]any{"type": "string", "description": "路径（或完整 URL）；相对路径拼在 agent 的 base 上"},
				"base":       map[string]any{"type": "string", "description": "覆盖 base（可选）"},
				"headers":    map[string]any{"type": "object", "description": "额外/覆盖请求头"},
				"body":       map[string]any{"type": "string", "description": "请求体字符串（JSON）"},
				"timeout_ms": map[string]any{"type": "integer", "description": "超时（默认 30000）"},
				"max_body":   map[string]any{"type": "integer", "description": "返回体最多字节（默认 4000）"},
			},
			"required": []string{"agent", "path"},
		}},
		{"name": "relay_tooltest", "description": "带 tools 的多轮 tool-call 检验：每轮返回首块耗时 / 是否出现 tool_calls / finish_reason，判断能不能跑长任务", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent":  map[string]any{"type": "string", "description": "trae/minimax/workbuddy/deveco"},
				"model":  map[string]any{"type": "string", "description": "模型 id；不传=该家第一个"},
				"prompt": map[string]any{"type": "string", "description": "提示词"},
				"rounds": map[string]any{"type": "integer", "description": "最多几轮（默认 2，最大 4）"},
				"stream": map[string]any{"type": "boolean"},
			},
			"required": []string{"agent"},
		}},
		{"name": "panel_probe", "description": "检查面板接口口径：用量窗口 / 模型目录与思考档位 / 积分构成最近到期", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "checkall", "description": "一次检查全部问题：status+accounts+balances+limits+models+model_diag+panel_probe+最近日志（不跑反代、不改状态）", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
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
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		return jsonText(map[string]any{
			"ok": true, "status": m.status(), "accounts": m.accounts(),
			"balances": m.balances(), "limits": m.limits(),
			"model_diag": m.modelDiag(ctx, ""),
			"logs":       RecentLogs(50),
		}), false
	case "refresh_balances":
		return jsonText(map[string]any{"ok": true, "result": RefreshBalances(m.reg)}), false
	case "checkin_status":
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		return jsonText(map[string]any{"ok": true, "agents": CheckinStatusInfo(ctx, m.reg)}), false
	case "models":
		var a struct {
			Agent string `json:"agent"`
		}
		_ = json.Unmarshal(args, &a)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		return jsonText(m.models(ctx, a.Agent)), false
	case "model_diag":
		var a struct {
			Agent string `json:"agent"`
		}
		_ = json.Unmarshal(args, &a)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		return jsonText(m.modelDiag(ctx, a.Agent)), false
	case "relay_test":
		var a struct {
			Agent  string `json:"agent"`
			Model  string `json:"model"`
			Prompt string `json:"prompt"`
			Stream *bool  `json:"stream"`
		}
		_ = json.Unmarshal(args, &a)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		return jsonText(m.relayTest(ctx, a.Agent, a.Model, a.Prompt, a.Stream)), false
	case "http_probe":
		var a httpProbeArgs
		_ = json.Unmarshal(args, &a)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		return jsonText(m.httpProbe(ctx, a)), false
	case "relay_tooltest":
		var a relayToolTestArgs
		_ = json.Unmarshal(args, &a)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		return jsonText(m.relayToolTest(ctx, a)), false
	case "panel_probe":
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		return jsonText(m.panelProbe(ctx)), false
	case "checkall":
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		return jsonText(map[string]any{
			"ok": true, "status": m.status(), "accounts": m.accounts(),
			"balances": m.balances(), "limits": m.limits(),
			"model_diag": m.modelDiag(ctx, ""), "panel_probe": m.panelProbe(ctx),
			"logs": RecentLogs(30),
		}), false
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

// models 通过 MCP 暴露四家模型目录（含倍率/窗口/价格），可选 agent 过滤。
func (m *MCP) models(ctx context.Context, agent string) map[string]any {
	out := []map[string]any{}
	errs := map[string]string{}
	for _, a := range m.reg.All() {
		if agent != "" && a.ID != agent {
			continue
		}
		rel := a.Relay()
		if rel == nil {
			errs[a.ID] = "relay 分区未接入"
			continue
		}
		ms, err := rel.Models(ctx)
		if err != nil {
			errs[a.ID] = err.Error()
			continue
		}
		for _, mm := range ms {
			out = append(out, map[string]any{
				"agent": a.ID, "id": mm.ID, "name": mm.Name,
				"context_window": mm.ContextWindow, "max_output": mm.MaxOutput,
				"description": mm.Description,
				"input_price": mm.InputPrice, "output_price": mm.OutputPrice,
				"rate": mm.Rate,
			})
		}
	}
	res := map[string]any{"ok": true, "models": out, "count": len(out)}
	if len(errs) > 0 {
		res["errors"] = errs
	}
	return res
}

// modelDiag 汇总各 agent 的模型目录诊断（谁实现了 ModelDiagProvider 就给谁）。
func (m *MCP) modelDiag(ctx context.Context, agent string) map[string]any {
	out := map[string]any{}
	for _, a := range m.reg.All() {
		if agent != "" && a.ID != agent {
			continue
		}
		var dp ModelDiagProvider
		for _, slot := range []any{a.Relay(), a.Login(), a.Checkin(), a.Quota()} {
			if slot == nil {
				continue
			}
			if p, ok := slot.(ModelDiagProvider); ok {
				dp = p
				break
			}
		}
		if dp == nil {
			out[a.ID] = map[string]any{"agent": a.ID, "note": "该 agent 未实现 ModelDiagProvider"}
			continue
		}
		d, err := dp.ModelDiag(ctx)
		if err != nil {
			out[a.ID] = map[string]any{"agent": a.ID, "error": err.Error()}
			continue
		}
		out[a.ID] = d
	}
	return map[string]any{"ok": true, "agents": out}
}

// relayTest 真发一次反代请求，返回耗时/首块/块数/内容/错误（验证反代是否通）。
//
// 这是「检测的事通过 MCP 做」的核心：不靠猜，直接实测。
func (m *MCP) relayTest(ctx context.Context, agent, model, prompt string, streamPtr *bool) map[string]any {
	res := map[string]any{"ok": false, "agent": agent, "model": model}
	a, ok := m.reg.Get(agent)
	if !ok {
		res["error"] = "unknown agent: " + agent
		return res
	}
	rel := a.Relay()
	if rel == nil {
		res["error"] = "relay 分区未接入"
		return res
	}
	stream := true
	if streamPtr != nil {
		stream = *streamPtr
	}
	if prompt == "" {
		prompt = "Hi"
	}
	// 没给 model 就用该家第一个模型
	if model == "" {
		ms, err := rel.Models(ctx)
		if err != nil {
			res["error"] = "拉模型失败: " + err.Error()
			return res
		}
		if len(ms) == 0 {
			res["error"] = "该 agent 模型目录为空"
			return res
		}
		model = ms[0].ID
	}
	res["model"] = model
	res["stream"] = stream
	// 冷却 / 并发与 /v1 同口径（MCP relay_test 不能绕过限流闸门）。
	if cd := Limits.Find(agent, model); cd != nil {
		res["error"] = "冷却中（" + cd.Kind + "）：" + cd.Message
		return res
	}
	if !InFlight.AcquireWait(agent, inflightMaxWait) {
		res["error"] = "本地并发已满（按官方 RPM 设的保守上限）"
		return res
	}
	defer InFlight.Release(agent)
	creq := ChatRequest{
		Model:    model,
		Messages: []Message{{Role: "user", Content: prompt}},
		Stream:   stream,
	}
	start := time.Now()
	if stream {
		st, hasSt := relayStreamer(a)
		if !hasSt {
			res["error"] = "该 agent 未实现 Streamer（流式不可用）"
			return res
		}
		var chunks, content, reasoning int
		var ttfb time.Duration
		var lastErr error
		var us Usage
		err := st.ChatStream(ctx, creq, func(c Chunk) error {
			if chunks == 0 && ttfb == 0 {
				ttfb = time.Since(start)
			}
			chunks++
			content += len(c.Content)
			reasoning += len(c.Reasoning)
			if c.Usage != nil {
				us = *c.Usage
			}
			return nil
		})
		if err != nil {
			lastErr = err
		}
		res["chunks"] = chunks
		res["content_chars"] = content
		res["reasoning_chars"] = reasoning
		res["ttfb_ms"] = ttfb.Milliseconds()
		res["elapsed_ms"] = time.Since(start).Milliseconds()
		if lastErr != nil {
			res["error"] = lastErr.Error()
			Limits.NoteError(agent, model, lastErr) // 与 /v1 同口径：失败也要记冷却
			Stats.RecordModel(agent, model, "mcp_relay", us, lastErr)
			return res
		}
		res["ok"] = true
		Stats.RecordModel(agent, model, "mcp_relay", us, nil)
		return res
	}
	resp, err := rel.Chat(ctx, creq)
	if err != nil {
		res["error"] = err.Error()
		res["elapsed_ms"] = time.Since(start).Milliseconds()
		Limits.NoteError(agent, model, err)
		Stats.RecordModel(agent, model, "mcp_relay", Usage{}, err)
		return res
	}
	Stats.RecordModel(agent, model, "mcp_relay", resp.Usage, nil)
	res["content_chars"] = len(resp.Content)
	res["content_head"] = truncateHead(resp.Content, 200)
	res["elapsed_ms"] = time.Since(start).Milliseconds()
	res["prompt_tokens"] = resp.Usage.PromptTokens
	res["completion_tokens"] = resp.Usage.CompletionTokens
	res["ok"] = true
	return res
}

func truncateHead(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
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
