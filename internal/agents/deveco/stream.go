package deveco

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"k7m3p/internal/core"
)

// ChatStream 实现 core.Streamer：逐 token 流式。
//
// deveco 上游强制 stream:true，本身就是 SSE；之前的 Chat 是 scanner 循环里
// 攒完 text 才返回。这里边读边 emit（每行 data: 解析出 delta.content 就发）。
func (m *Module) ChatStream(ctx context.Context, req core.ChatRequest, emit func(core.Chunk) error) error {
	acc := m.pick()
	if acc == nil {
		return errors.New("deveco 没有账号（请先登录）")
	}
	tok, err := m.ensureToken(ctx, acc)
	if err != nil {
		return err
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
		// tools 场景透传：assistant 的 tool_calls、tool 消息的 tool_call_id/name。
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
	payload := map[string]any{"model": model, "messages": msgs, "stream": true}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		payload["top_p"] = *req.TopP
	}
	// tools 透传：之前完全没转发 → 上游不知道客户端给了 tools，就用自己的内置
	// 工具名（list_files 等）并输出 <tool_call> 文本，客户端读不懂就「回一句就停」。
	if len(req.Tools) > 0 {
		var tools any
		if json.Unmarshal(req.Tools, &tools) == nil {
			payload["tools"] = tools
		}
		if len(req.ToolChoice) > 0 {
			var tc any
			if json.Unmarshal(req.ToolChoice, &tc) == nil {
				payload["tool_choice"] = tc
			}
		}
	}
	body, _ := json.Marshal(payload)

	h := m.apiHeaders(acc, tok)
	h.Set("Accept", "text/event-stream")
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, maasBase+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header = h
	resp, err := m.http.Do(httpReq)
	if err != nil {
		return fmt.Errorf("deveco: 推理请求失败: %w", err)
	}
	defer resp.Body.Close()
	defer m.exitQueue(acc, model, tok)
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusUnauthorized {
			return fmt.Errorf("deveco: 登录态失效（401），请重新登录: %s", truncate(string(raw), 120))
		}
		return fmt.Errorf("deveco: 推理 HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}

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
		// 上游流内错误（之前没处理，导致限流/拒绝时返回空流而客户端以为成功）
		if e, ok := ev["error"]; ok && e != nil {
			return fmt.Errorf("deveco 流内错误: %s", truncate(fmt.Sprintf("%v", e), 300))
		}
		c := core.Chunk{}
		if u, ok := ev["usage"].(map[string]any); ok {
			var us core.Usage
			if v, ok := num(u["prompt_tokens"]); ok {
				us.PromptTokens = int(v)
			}
			if v, ok := num(u["completion_tokens"]); ok {
				us.CompletionTokens = int(v)
			}
			c.Usage = &us
		}
		if chs, ok := ev["choices"].([]any); ok && len(chs) > 0 {
			if ch, ok := chs[0].(map[string]any); ok {
				if d, ok := ch["delta"].(map[string]any); ok {
					if s, ok := d["content"].(string); ok {
						c.Content += s
					}
					if s, ok := d["reasoning_content"].(string); ok {
						c.Reasoning += s
					}
					if tcs, ok := d["tool_calls"].([]any); ok {
						for _, t := range tcs {
							tc, _ := t.(map[string]any)
							fn, _ := tc["function"].(map[string]any)
							idx := 0
							if v, ok := num(tc["index"]); ok {
								idx = int(v)
							}
							id, _ := tc["id"].(string)
							typ, _ := tc["type"].(string)
							name, _ := fn["name"].(string)
							args, _ := fn["arguments"].(string)
							c.ToolCalls = append(c.ToolCalls, core.ToolCallChunk{
								Index: idx, ID: id, Type: firstNonEmptyStr(typ, "function"), Name: name, Args: args,
							})
						}
					}
				}
				if fr, ok := ch["finish_reason"].(string); ok && fr != "" {
					c.FinishReason = fr
				}
			}
		}
		if c.Content != "" || c.Reasoning != "" || len(c.ToolCalls) > 0 || c.FinishReason != "" || c.Usage != nil {
			if err := emit(c); err != nil {
				return err
			}
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return nil
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
