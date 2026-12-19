package workbuddy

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

// ChatStream 实现 core.Streamer：逐 token 流式。
//
// workbuddy 上游是 OpenAI 兼容 SSE（强制 stream:true + include_usage），
// 之前的 aggregateSSE 是「读完再返回」；这里改成边读边 emit。
func (m *Module) ChatStream(ctx context.Context, req core.ChatRequest, emit func(core.Chunk) error) error {
	accs := m.loadAccounts()
	if len(accs) == 0 {
		return errors.New("workbuddy 没有账号（请先登录）")
	}
	payload := map[string]any{
		"model":          req.Model,
		"messages":       req.Messages,
		"stream":         true,
		"stream_options": map[string]bool{"include_usage": true},
	}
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
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		payload["top_p"] = *req.TopP
	}
	raw, _ := json.Marshal(payload)

	var lastErr error
	for _, acc := range accs {
		resp, err := m.clientFor(acc).DoChat(ctx, raw)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			resp.Body.Close()
			lastErr = fmt.Errorf("workbuddy 上游 HTTP %d: %s", resp.StatusCode, truncate(string(body), 200))
			continue
		}
		err = streamWorkbuddySSE(resp.Body, emit)
		resp.Body.Close()
		if err == nil {
			return nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("workbuddy 所有账号均失败")
	}
	return lastErr
}

// streamWorkbuddySSE 逐行读 OpenAI 兼容 SSE，把 delta.content 等 emit 出去。
func streamWorkbuddySSE(body io.Reader, emit func(core.Chunk) error) error {
	r := bufio.NewReaderSize(body, 64<<10)
	sawData := false
	for {
		line, rerr := r.ReadString('\n')
		if line != "" {
			trimmed := strings.TrimRight(line, "\r\n")
			if strings.HasPrefix(trimmed, "data: ") {
				data := trimmed[6:]
				if data == "[DONE]" {
					break
				}
				var chunk struct {
					ID      string `json:"id"`
					Model   string `json:"model"`
					Choices []struct {
						Delta struct {
							Content          string `json:"content"`
							ReasoningContent string `json:"reasoning_content"`
							ToolCalls        []struct {
								Index    int    `json:"index"`
								ID       string `json:"id"`
								Type     string `json:"type"`
								Function struct {
									Name      string `json:"name"`
									Arguments string `json:"arguments"`
								} `json:"function"`
							} `json:"tool_calls"`
						} `json:"delta"`
						FinishReason *string `json:"finish_reason"`
					} `json:"choices"`
					Usage *struct {
						PromptTokens     int `json:"prompt_tokens"`
						CompletionTokens int `json:"completion_tokens"`
					} `json:"usage"`
					Error json.RawMessage `json:"error"`
				}
				if json.Unmarshal([]byte(data), &chunk) == nil {
					sawData = true
					if len(chunk.Error) > 0 && string(chunk.Error) != "null" {
						return fmt.Errorf("workbuddy 流内错误: %s", truncate(string(chunk.Error), 200))
					}
					c := core.Chunk{}
					if chunk.Usage != nil {
						c.Usage = &core.Usage{
							PromptTokens:     chunk.Usage.PromptTokens,
							CompletionTokens: chunk.Usage.CompletionTokens,
						}
					}
					for _, ch := range chunk.Choices {
						if ch.Delta.Content != "" {
							c.Content += ch.Delta.Content
						}
						if ch.Delta.ReasoningContent != "" {
							c.Reasoning += ch.Delta.ReasoningContent
						}
						for _, tc := range ch.Delta.ToolCalls {
							c.ToolCalls = append(c.ToolCalls, core.ToolCallChunk{
								Index: tc.Index, ID: tc.ID, Type: firstNonEmpty(tc.Type, "function"),
								Name: tc.Function.Name, Args: tc.Function.Arguments,
							})
						}
						if ch.FinishReason != nil && *ch.FinishReason != "" {
							c.FinishReason = *ch.FinishReason
						}
					}
					if c.Content != "" || c.Reasoning != "" || len(c.ToolCalls) > 0 || c.FinishReason != "" || c.Usage != nil {
						if err := emit(c); err != nil {
							return err
						}
					}
				}
			}
		}
		if rerr != nil {
			break
		}
	}
	if !sawData {
		return errors.New("workbuddy 上游未返回任何 SSE 数据")
	}
	return nil
}
