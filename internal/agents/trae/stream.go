package trae

import (
	"context"
	"encoding/json"
	"errors"

	"k7m3p/internal/agents/trae/traectl"
	"k7m3p/internal/core"
)

// ChatStream 实现 core.Streamer：逐 token 流式（走 traectl 的 onDelta 回调）。
//
// traectl.Client.Chat(ctx, req, onDelta) 本身就是逐 delta 回调的（还带 Keepalive 心跳帧），
// 之前只在 Aggregate 里被聚合掉。这里直接把 Delta 转成 core.Chunk emit 出去。
func (m *Module) ChatStream(ctx context.Context, req core.ChatRequest, emit func(core.Chunk) error) error {
	acc := m.pick("")
	if acc == nil {
		return errors.New("trae 没有账号（请先登录）")
	}
	msgs := make([]traectl.ChatMessage, 0, len(req.Messages))
	for _, mm := range req.Messages {
		msgs = append(msgs, traectl.ChatMessage{
			Role:  mm.Role,
			Parts: []traectl.ChatPart{{Type: "text", Text: mm.Content}},
		})
	}
	tReq := traectl.ChatRequest{Model: req.Model, Messages: msgs, MaxTokens: req.MaxTokens}
	// tools 透传（OpenAI tools[] → traectl.Tool）
	if len(req.Tools) > 0 {
		if tools, ok := parseOpenAITools(req.Tools); ok {
			tReq.Tools = tools
		}
	}
	if len(req.ToolChoice) > 0 {
		var tc any
		if json.Unmarshal(req.ToolChoice, &tc) == nil {
			tReq.ToolChoice = tc
		}
	}
	cl := &traectl.Client{Store: acc.store, Base: chatBaseOf(acc.product)}
	return cl.Chat(ctx, tReq, func(d traectl.Delta) error {
		c := core.Chunk{
			Content:      d.Content,
			Reasoning:    d.Reasoning,
			FinishReason: d.FinishReason,
		}
		if d.Usage != nil {
			c.Usage = &core.Usage{PromptTokens: d.Usage.PromptTokens, CompletionTokens: d.Usage.CompletionTokens}
		}
		for _, tc := range d.ToolCalls {
			c.ToolCalls = append(c.ToolCalls, core.ToolCallChunk{
				Index: tc.Index, ID: tc.ID, Type: "function", Name: tc.Name, Args: tc.Args,
			})
		}
		return emit(c)
	})
}

// parseOpenAITools 把 OpenAI 的 tools[] 转成 traectl.Tool。
func parseOpenAITools(raw json.RawMessage) ([]traectl.Tool, bool) {
	var in []struct {
		Type     string `json:"type"`
		Function struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Parameters  json.RawMessage `json:"parameters"`
		} `json:"function"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, false
	}
	out := make([]traectl.Tool, 0, len(in))
	for _, t := range in {
		if t.Function.Name == "" {
			continue
		}
		out = append(out, traectl.Tool{
			Name: t.Function.Name, Description: t.Function.Description,
			Parameters: t.Function.Parameters,
		})
	}
	return out, len(out) > 0
}
