package minimax

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"k7m3p/internal/core"
)

// ChatStream 实现 core.Streamer：逐 token 流式（Anthropic SSE → core.Chunk）。
//
// minimax 上游是 Anthropic 协议（/llm/v1/messages），本来就是 SSE 流。
// 这里直接边读边 emit，不再走 ConvertResponse 的「读完再返回」路径。
// 事件：content_block_start / content_block_delta（text_delta、input_json_delta）/
//
//	message_delta（stop_reason）/ message_stop。
func (m *Module) ChatStream(ctx context.Context, req core.ChatRequest, emit func(core.Chunk) error) error {
	acc := m.pick("")
	if acc == nil {
		return errors.New("minimax 没有账号（请先登录）")
	}
	_ = m.ensureFresh(ctx, acc)

	// 用原样请求体（OpenAI 结构）→ BuildRequest 转成 Anthropic 结构（stream 必须 true）
	raw := req.Raw
	if len(raw) == 0 {
		raw, _ = json.Marshal(map[string]any{
			"model": req.Model, "messages": req.Messages, "stream": true,
		})
	} else {
		// 强制 stream:true（BuildRequest 会读 in.Stream）
		var m2 map[string]any
		if json.Unmarshal(raw, &m2) == nil {
			m2["stream"] = true
			raw, _ = json.Marshal(m2)
		}
	}
	body, _, err := BuildRequest(raw, req.Model)
	if err != nil {
		return err
	}
	cl := m.clientFor(acc)
	resp, err := cl.Do(ctx, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusUnauthorized {
			return fmt.Errorf("minimax 登录态失效（401）：请重新登录")
		}
		return fmt.Errorf("minimax 上游 HTTP %d: %s", resp.StatusCode, truncate(string(b), 200))
	}
	return streamAnthropic(resp.Body, emit)
}

// streamAnthropic 把 Anthropic 的 SSE 事件流转成 core.Chunk。
func streamAnthropic(body io.Reader, emit func(core.Chunk) error) error {
	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
	toolIdx := map[int]int{}
	nextTool := 0
	stopReason := ""
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "event:") || strings.HasPrefix(line, ":") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var ev struct {
			Type         string `json:"type"`
			Index        int    `json:"index"`
			ContentBlock struct {
				Type string `json:"type"`
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"content_block"`
			Delta struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				PartialJSON string `json:"partial_json"`
				StopReason  string `json:"stop_reason"`
			} `json:"delta"`
			Message struct {
				Usage struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Usage struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "message_start":
			// usage 先来（input tokens）
			if ev.Message.Usage.InputTokens > 0 {
				if err := emit(core.Chunk{Usage: &core.Usage{PromptTokens: ev.Message.Usage.InputTokens}}); err != nil {
					return err
				}
			}
		case "content_block_start":
			if ev.ContentBlock.Type == "tool_use" {
				toolIdx[ev.Index] = nextTool
				if err := emit(core.Chunk{ToolCalls: []core.ToolCallChunk{{
					Index: nextTool, ID: ev.ContentBlock.ID, Type: "function", Name: ev.ContentBlock.Name,
				}}}); err != nil {
					return err
				}
				nextTool++
			}
		case "content_block_delta":
			switch ev.Delta.Type {
			case "text_delta":
				if ev.Delta.Text != "" {
					if err := emit(core.Chunk{Content: ev.Delta.Text}); err != nil {
						return err
					}
				}
			case "thinking_delta":
				// Anthropic 的思维链 delta
				var d struct {
					Thinking string `json:"thinking"`
				}
				if json.Unmarshal([]byte(data), &d) == nil && d.Thinking != "" {
					if err := emit(core.Chunk{Reasoning: d.Thinking}); err != nil {
						return err
					}
				}
			case "input_json_delta":
				if ev.Delta.PartialJSON != "" {
					if err := emit(core.Chunk{ToolCalls: []core.ToolCallChunk{{
						Index: toolIdx[ev.Index], Args: ev.Delta.PartialJSON,
					}}}); err != nil {
						return err
					}
				}
			}
		case "message_delta":
			if ev.Delta.StopReason != "" {
				stopReason = ev.Delta.StopReason
			}
			if ev.Usage.OutputTokens > 0 {
				if err := emit(core.Chunk{Usage: &core.Usage{CompletionTokens: ev.Usage.OutputTokens}}); err != nil {
					return err
				}
			}
		case "error":
			if ev.Error.Message != "" {
				return fmt.Errorf("minimax 流式错误: %s", ev.Error.Message)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	fr := mapStopReason(stopReason, nextTool > 0)
	return emit(core.Chunk{FinishReason: fr})
}
