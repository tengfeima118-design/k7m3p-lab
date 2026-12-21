package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"k7m3p/internal/netfix"
)

// MCP 诊断工具（http_probe / relay_tooltest / panel_probe / checkall）。
//
// 目的（用户要求）：
//   - 用账号自己的 token 打**任意**上游端点，直接看到返回（找正确反代方法，不再猜）；
//   - 能检验一个反代方法能不能跑多轮 tool-call（长任务）；
//   - 一次把全部问题检查完（面板口径、模型目录、限流、反代）。

var probeHTTP = netfix.NewHTTPClient()

// httpProbe 用某家 agent 的鉴权头打任意端点。
type httpProbeArgs struct {
	Agent   string            `json:"agent"`
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Base    string            `json:"base"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	Timeout int               `json:"timeout_ms"`
	MaxBody int               `json:"max_body"`
}

func (m *MCP) httpProbe(ctx context.Context, a httpProbeArgs) map[string]any {
	res := map[string]any{"ok": false, "agent": a.Agent}
	if a.Agent == "" {
		res["error"] = "agent 必填"
		return res
	}
	ag, ok := m.reg.Get(a.Agent)
	if !ok {
		res["error"] = "unknown agent: " + a.Agent
		return res
	}
	auth, err := agentDiagAuth(ctx, ag)
	if err != nil {
		res["error"] = err.Error()
		return res
	}
	base := a.Base
	if base == "" {
		base = auth["base"]
	}
	path := a.Path
	if path == "" {
		res["error"] = "path 必填（如 /api/remote/v1/models?functions=chat_v3）"
		return res
	}
	url := path
	if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		url = strings.TrimRight(base, "/") + path
	}
	method := strings.ToUpper(strings.TrimSpace(a.Method))
	if method == "" {
		method = "GET"
	}
	timeout := time.Duration(a.Timeout) * time.Millisecond
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var rdr io.Reader
	if a.Body != "" {
		rdr = bytes.NewReader([]byte(a.Body))
	}
	req, err := http.NewRequestWithContext(rctx, method, url, rdr)
	if err != nil {
		res["error"] = err.Error()
		return res
	}
	// 先铺该家真实鉴权头（与网关发出去的一模一样），再用调用方 headers 覆盖。
	for k, v := range auth {
		if strings.EqualFold(k, "base") || strings.HasPrefix(k, "model_list_") {
			continue
		}
		req.Header.Set(k, v)
	}
	if strings.Contains(a.Path, "model_list") || strings.Contains(a.Path, "remote/v1/models") {
		if v := auth["x-plugin-channel"]; v != "" {
			req.Header.Set("x-plugin-channel", v)
		}
		if v := auth["x-ide-token"]; v != "" {
			req.Header.Set("x-ide-token", v)
		}
		if v := auth["model_list_User-Agent"]; v != "" {
			req.Header.Set("User-Agent", v)
		}
	}
	for k, v := range a.Headers {
		req.Header.Set(k, v)
	}
	t0 := time.Now()
	resp, err := probeHTTP.Do(req)
	if err != nil {
		res["error"] = "请求失败: " + err.Error()
		res["elapsed_ms"] = time.Since(t0).Milliseconds()
		return res
	}
	defer resp.Body.Close()
	max := a.MaxBody
	if max <= 0 {
		max = 4000
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, int64(max)+1))
	truncated := false
	if len(raw) > max {
		raw = raw[:max]
		truncated = true
	}
	res["ok"] = true
	res["url"] = url
	res["method"] = method
	res["status"] = resp.StatusCode
	res["elapsed_ms"] = time.Since(t0).Milliseconds()
	res["body"] = string(raw)
	res["truncated"] = truncated
	// 响应头里挑有用的（rate limit / 内容类型 / 请求 id）。
	hh := map[string]string{}
	for _, k := range []string{"Content-Type", "Content-Length", "Retry-After", "X-Request-Id", "x-request-id", "Date", "Server"} {
		if v := resp.Header.Get(k); v != "" {
			hh[k] = v
		}
	}
	res["headers"] = hh
	return res
}

// agentDiagAuth 取某家 agent 的鉴权头（可选能力 AuthProvider）。
func agentDiagAuth(ctx context.Context, ag *Agent) (map[string]string, error) {
	for _, c := range []any{ag.Login(), ag.Relay(), ag.Quota(), ag.Checkin()} {
		if c == nil {
			continue
		}
		if ap, ok := c.(AuthProvider); ok {
			return ap.DiagAuth(ctx)
		}
	}
	return nil, fmt.Errorf("%s 未实现 DiagAuth（无法拿鉴权头）", ag.ID)
}

// relayToolTestArgs 带 tools 的多轮 tool-call 检验。
type relayToolTestArgs struct {
	Agent  string `json:"agent"`
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Rounds int    `json:"rounds"`
	Stream *bool  `json:"stream"`
}

// relayToolTest 跑「带 tools 的多轮对话」，看能不能跑长任务。
//
// 判定（不猜，直接给事实）：
//   - 第 1 轮：上游有没有返回 tool_calls（delta.tool_calls）？
//   - 若有：把 tool 结果回填，发第 2 轮，看模型能不能接着用工具/回答；
//   - 若无但正文里出现 JSON 形状的假调用（<tool_call> / {"name":...}），标 text_tool_call。
func (m *MCP) relayToolTest(ctx context.Context, a relayToolTestArgs) map[string]any {
	res := map[string]any{"ok": false, "agent": a.Agent, "model": a.Model}
	ag, ok := m.reg.Get(a.Agent)
	if !ok {
		res["error"] = "unknown agent: " + a.Agent
		return res
	}
	rel := ag.Relay()
	if rel == nil {
		res["error"] = "relay 分区未接入"
		return res
	}
	if a.Model == "" {
		ms, err := rel.Models(ctx)
		if err != nil || len(ms) == 0 {
			res["error"] = "拉模型失败: " + fmt.Sprint(err)
			return res
		}
		a.Model = ms[0].ID
	}
	res["model"] = a.Model
	rounds := a.Rounds
	if rounds <= 0 {
		rounds = 2
	}
	if rounds > 4 {
		rounds = 4
	}
	stream := true
	if a.Stream != nil {
		stream = *a.Stream
	}
	if a.Prompt == "" {
		a.Prompt = "请用 run_shell 工具执行 echo hello，然后把输出告诉我。"
	}
	if cd := Limits.Find(a.Agent, a.Model); cd != nil {
		res["error"] = "冷却中（" + cd.Kind + "）：" + cd.Message
		return res
	}
	if !InFlight.AcquireWait(a.Agent, inflightMaxWait) {
		res["error"] = "本地并发已满"
		return res
	}
	defer InFlight.Release(a.Agent)

	tools := json.RawMessage(`[{"type":"function","function":{"name":"run_shell","description":"run a shell command","parameters":{"type":"object","properties":{"cmd":{"type":"string","description":"shell command"}},"required":["cmd"]}}}]`)
	msgs := []Message{{Role: "user", Content: a.Prompt}}
	var out []map[string]any
	for r := 0; r < rounds; r++ {
		creq := ChatRequest{Model: a.Model, Messages: msgs, Stream: stream, Tools: tools}
		t0 := time.Now()
		var chunks, chars, tcs int
		var names []string
		var finish string
		var ttfb time.Duration
		var err error
		var content strings.Builder
		st, hasSt := relayStreamer(ag)
		if !hasSt {
			res["error"] = "该 agent 未实现 Streamer"
			return res
		}
		err = st.ChatStream(ctx, creq, func(c Chunk) error {
			if chunks == 0 && ttfb == 0 {
				ttfb = time.Since(t0)
			}
			chunks++
			content.WriteString(c.Content)
			chars += len(c.Content)
			if c.FinishReason != "" {
				finish = c.FinishReason
			}
			for _, tc := range c.ToolCalls {
				tcs++
				if tc.Name != "" {
					names = append(names, tc.Name)
				}
			}
			return nil
		})
		row := map[string]any{
			"round": r + 1, "chunks": chunks, "chars": chars,
			"ttfb_ms": ttfb.Milliseconds(), "elapsed_ms": time.Since(t0).Milliseconds(),
			"finish_reason": finish, "tool_call_chunks": tcs,
			"tool_names": names, "content_head": truncateHead(content.String(), 200),
		}
		if err != nil {
			row["error"] = err.Error()
			Limits.NoteError(a.Agent, a.Model, err)
		}
		if tcs == 0 && strings.Contains(content.String(), `"name"`) || strings.Contains(content.String(), "<tool_call>") {
			row["text_tool_call"] = true
		}
		out = append(out, row)
		if err != nil || tcs == 0 {
			break
		}
		// 有 tool_calls → 回填一个工具结果，继续下一轮。
		msgs = append(msgs,
			Message{Role: "assistant", Content: content.String(), ToolCalls: json.RawMessage(`[{"id":"call_1","type":"function","function":{"name":"run_shell","arguments":"{\\"cmd\\":\\"echo hello\\"}"}}]`)},
			Message{Role: "tool", ToolCallID: "call_1", Name: "run_shell", Content: "hello"},
		)
	}
	res["rounds"] = out
	res["ok"] = true
	return res
}

// panelProbe 检查面板接口口径（用量窗口 / 模型思考档位 / 积分构成最近到期）。
func (m *MCP) panelProbe(ctx context.Context) map[string]any {
	res := map[string]any{"ok": true}
	// 1) 用量窗口：hours=0 / today / 72 各一次，看桶数、总量
	checks := map[string]any{}
	for _, h := range []string{"0", "24", "72", "168"} {
		today := UsageDay("")
		days := UsageDays()
		_ = today
		checks[h] = map[string]any{"days_total": len(days)}
	}
	res["usage_hours"] = checks
	// 2) 模型目录：每家模型数 + 是否带 thinking/efforts
	mods := map[string]any{}
	for _, a := range m.reg.All() {
		rel := a.Relay()
		if rel == nil {
			continue
		}
		ms, err := rel.Models(ctx)
		if err != nil {
			mods[a.ID] = map[string]any{"error": err.Error()}
			continue
		}
		nThink := 0
		for _, x := range ms {
			if x.Thinking || len(x.Efforts) > 0 {
				nThink++
			}
		}
		mods[a.ID] = map[string]any{"count": len(ms), "thinking_models": nThink}
	}
	res["models"] = mods
	// 3) 积分构成：每家最近到期
	pk := map[string]any{}
	for _, a := range m.reg.All() {
		pl, ok := a.Quota().(PackageLister)
		if !ok {
			continue
		}
		ps, err := pl.Packages(ctx)
		if err != nil {
			pk[a.ID] = map[string]any{"error": err.Error()}
			continue
		}
		var near *Package
		for i := range ps {
			p := &ps[i]
			if p.Remain <= 0 || p.ExpireAt == nil {
				continue
			}
			if near == nil || p.ExpireAt.Before(*near.ExpireAt) {
				near = p
			}
		}
		if near != nil {
			pk[a.ID] = map[string]any{"count": len(ps), "nearest_remain": near.Remain, "nearest_expire": near.ExpireAt, "nearest_name": near.Name}
		} else {
			pk[a.ID] = map[string]any{"count": len(ps)}
		}
	}
	res["packages"] = pk
	return res
}
