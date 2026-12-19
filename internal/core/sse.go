package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// SSE 输出层：把 Streamer 的 Chunk 转成 OpenAI 的 chat.completion.chunk 流。
//
// 格式（客户端认的标准 OpenAI 流）：
//
//	data: {"id":"…","object":"chat.completion.chunk","created":…,"model":"…",
//	       "choices":[{"index":0,"delta":{"content":"…"},"finish_reason":null}]}
//	data: [DONE]
//
// 注意：首块发 role=assistant 的空 delta（OpenAI 客户端靠它初始化 message），
// 结尾补一个带 usage 的 chunk（stream_options.include_usage 的语义）。
// 每块都 Flush —— 不 Flush 客户端收不到增量（会被缓冲到连接关闭才一次性到）。

type sseWriter struct {
	w        http.ResponseWriter
	flusher  http.Flusher
	id       string
	model    string
	created  int64
	started  bool
	closed   bool
	usage    *Usage
	finish   string
	emitErr  error
	chunkNum int
}

func newSSEWriter(w http.ResponseWriter, model string) *sseWriter {
	fl, _ := w.(http.Flusher)
	return &sseWriter{
		w: w, flusher: fl, model: model,
		created: time.Now().Unix(),
		id:      fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()),
	}
}

// start 写响应头（第一个 chunk 之前调用一次）。
func (s *sseWriter) start() {
	if s.started {
		return
	}
	s.started = true
	s.w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	s.w.Header().Set("Cache-Control", "no-cache")
	s.w.Header().Set("Connection", "keep-alive")
	// 关掉 nginx 之类的代理缓冲（本地直连无害）
	s.w.Header().Set("X-Accel-Buffering", "no")
	s.w.WriteHeader(http.StatusOK)
	// 首块：role
	s.raw(map[string]any{
		"id": s.id, "object": "chat.completion.chunk",
		"created": s.created, "model": s.model,
		"choices": []map[string]any{{"index": 0, "delta": map[string]any{"role": "assistant", "content": ""}, "finish_reason": nil}},
	})
}

func (s *sseWriter) raw(payload map[string]any) {
	if s.emitErr != nil || s.closed {
		return
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	if _, err := fmt.Fprintf(s.w, "data: %s\n\n", b); err != nil {
		s.emitErr = err
		return
	}
	if s.flusher != nil {
		s.flusher.Flush()
	}
	s.chunkNum++
}

// chunk 写一个增量。
func (s *sseWriter) chunk(c Chunk) {
	s.start()
	if c.Content == "" && c.Reasoning == "" && len(c.ToolCalls) == 0 && c.FinishReason == "" {
		if c.Usage != nil {
			s.usage = c.Usage
		}
		return
	}
	delta := map[string]any{}
	if c.Content != "" {
		delta["content"] = c.Content
	}
	if c.Reasoning != "" {
		delta["reasoning_content"] = c.Reasoning
	}
	if len(c.ToolCalls) > 0 {
		tcs := make([]map[string]any, 0, len(c.ToolCalls))
		for _, tc := range c.ToolCalls {
			fn := map[string]any{}
			if tc.Name != "" {
				fn["name"] = tc.Name
			}
			if tc.Args != "" {
				fn["arguments"] = tc.Args
			}
			item := map[string]any{"index": tc.Index, "function": fn}
			if tc.ID != "" {
				item["id"] = tc.ID
			}
			if tc.Type != "" {
				item["type"] = tc.Type
			}
			tcs = append(tcs, item)
		}
		delta["tool_calls"] = tcs
	}
	var fr any
	if c.FinishReason != "" {
		s.finish = c.FinishReason
		fr = c.FinishReason
	}
	if c.Usage != nil {
		s.usage = c.Usage
	}
	s.raw(map[string]any{
		"id": s.id, "object": "chat.completion.chunk",
		"created": s.created, "model": s.model,
		"choices": []map[string]any{{"index": 0, "delta": delta, "finish_reason": fr}},
	})
}

// done 收尾：finish_reason + usage chunk + [DONE]。
func (s *sseWriter) done() {
	s.start()
	if s.closed {
		return
	}
	s.closed = true
	fr := s.finish
	if fr == "" {
		fr = "stop"
	}
	// 结尾 chunk：空 delta + finish_reason
	s.raw(map[string]any{
		"id": s.id, "object": "chat.completion.chunk",
		"created": s.created, "model": s.model,
		"choices": []map[string]any{{"index": 0, "delta": map[string]any{}, "finish_reason": fr}},
	})
	// usage chunk（stream_options.include_usage 的语义：最后一块带 usage）
	if s.usage != nil {
		s.raw(map[string]any{
			"id": s.id, "object": "chat.completion.chunk",
			"created": s.created, "model": s.model,
			"choices": []any{},
			"usage": map[string]any{
				"prompt_tokens":     s.usage.PromptTokens,
				"completion_tokens": s.usage.CompletionTokens,
				"total_tokens":      s.usage.PromptTokens + s.usage.CompletionTokens,
			},
		})
	}
	_, _ = fmt.Fprint(s.w, "data: [DONE]\n\n")
	if s.flusher != nil {
		s.flusher.Flush()
	}
}

// sseError 在流已开始后出错时，把错误以 OpenAI error 事件发给客户端（不能改 HTTP 状态码了）。
func (s *sseWriter) sseError(msg string) {
	if !s.started {
		return
	}
	b, _ := json.Marshal(map[string]any{
		"error": map[string]any{"message": msg, "type": "gateway_error"},
	})
	if _, err := fmt.Fprintf(s.w, "data: %s\n\n", b); err == nil {
		if s.flusher != nil {
			s.flusher.Flush()
		}
	}
	_, _ = fmt.Fprint(s.w, "data: [DONE]\n\n")
	if s.flusher != nil {
		s.flusher.Flush()
	}
	s.closed = true
}

// handleStream 跑一次流式对话：调 Streamer，边收边写。
// 返回 (是否成功, 错误文本)。
func handleStream(w http.ResponseWriter, ctx context.Context, a *Agent, model string, req ChatRequest, st Streamer) (bool, string) {
	sw := newSSEWriter(w, req.Model)
	// 立刻写响应头 + role 块：客户端马上拿到 200，不再干等（之前是等第一个 chunk 才写头，
	// 上游排队时客户端会以为没响应）。之后出错只能走 SSE error 事件。
	sw.start()
	var usage Usage
	hasUsage := false
	err := st.ChatStream(ctx, req, func(c Chunk) error {
		if c.Usage != nil {
			usage = *c.Usage
			hasUsage = true
		}
		sw.chunk(c)
		return sw.emitErr
	})
	if err != nil {
		sw.sseError(err.Error())
		return false, err.Error()
	}
	if hasUsage {
		u := usage
		sw.usage = &u
	}
	sw.done()
	return true, ""
}
