package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenAI 兼容统一入口：/v1/models 与 /v1/chat/completions。
// 模型名带 agent 前缀（trae:xxx / workbuddy:xxx / minimax:xxx / deveco:xxx），
// 网关按前缀找 agent，去掉前缀后交给该 agent 的 Relayer。
// 鉴权与 wb2api 同语义：config.json 的 api_key 为空 = 不鉴权；非空则要求 Bearer。

func reqToken(r *http.Request) string {
	a := r.Header.Get("Authorization")
	if strings.HasPrefix(a, "Bearer ") {
		a = strings.TrimSpace(a[len("Bearer "):])
	}
	if a == "" {
		a = strings.TrimSpace(r.Header.Get("x-api-key"))
	}
	return a
}

// bearerOK 鉴权。
//
// 规则（修过）：api_key 为空时**不是无条件放行** —— 请求带了 key 就按下游 Key 校验
// （错 key → 401），没带 key 才放行（本机 127.0.0.1 免鉴权的老语义）。
// 之前写的是 `if key == "" { return true }`，实测把无效 sk-dk-INVALID 也放成 200。
func bearerOK(r *http.Request) bool {
	key := Cfg().APIKey
	tok := reqToken(r)
	if key == "" {
		if tok == "" {
			return true // 本机、无 key → 免鉴权
		}
		return DKeys.Verify(tok) != nil // 带了 key 就必须是有效下游 Key
	}
	return VerifyDKeyOrAdmin(key, tok)
}

// dkeyOf 若请求用的是下游 Key 则返回它（用于记账）。
func dkeyOf(r *http.Request) *DKey {
	return DKeys.Verify(reqToken(r))
}

func writeOpenAIError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{
		"error": map[string]any{"message": msg, "type": "gateway_error", "code": code},
	})
}

// relayStreamer 取 agent 身上的 Streamer（可选能力：四个槽任一实现了就算）。
func relayStreamer(a *Agent) (Streamer, bool) {
	for _, slot := range []any{a.Relay(), a.Login(), a.Checkin(), a.Quota()} {
		if slot == nil {
			continue
		}
		if st, ok := slot.(Streamer); ok {
			return st, true
		}
	}
	return nil, false
}

// RegisterV1Routes 注册 /v1 统一入口。
func RegisterV1Routes(mux *http.ServeMux, reg *Registry) {
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r) {
			writeOpenAIError(w, http.StatusUnauthorized, "invalid api key")
			return
		}
		type item struct {
			ID      string `json:"id"`
			Object  string `json:"object"`
			OwnedBy string `json:"owned_by"`
		}
		data := []item{}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		for _, a := range reg.All() {
			rel := a.Relay()
			if rel == nil {
				continue
			}
			prefix := a.ModelPrefix
			if prefix == "" {
				prefix = a.ID + ":"
			}
			ms, err := rel.Models(ctx)
			if err != nil {
				continue
			}
			for _, m := range ms {
				data = append(data, item{ID: prefix + m.ID, Object: "model", OwnedBy: a.ID})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
	})

	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r) {
			writeOpenAIError(w, http.StatusUnauthorized, "invalid api key")
			return
		}
		// 请求体先读原样（Raw 给需要自己解析的模块，如 minimax 的 Anthropic 转换）
		bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
		if err != nil {
			writeOpenAIError(w, http.StatusBadRequest, "read body failed")
			return
		}
		var req struct {
			Model       string          `json:"model"`
			Messages    []Message       `json:"messages"`
			Stream      bool            `json:"stream"`
			Tools       json.RawMessage `json:"tools"`
			ToolChoice  json.RawMessage `json:"tool_choice"`
			MaxTokens   int             `json:"max_tokens"`
			Temperature *float64        `json:"temperature"`
			TopP        *float64        `json:"top_p"`
			Stop        json.RawMessage `json:"stop"`
		}
		if err := json.Unmarshal(bodyBytes, &req); err != nil {
			writeOpenAIError(w, http.StatusBadRequest, "invalid json")
			return
		}
		a, model, err := reg.FindByModel(req.Model)
		if err != nil {
			writeOpenAIError(w, http.StatusNotFound, err.Error())
			return
		}
		rel := a.Relay()
		if rel == nil {
			writeOpenAIError(w, http.StatusNotImplemented, a.ID+" relay 未接入")
			return
		}
		dk := dkeyOf(r)
		if dk != nil && !DKeys.Admit(dk, 0) {
			writeOpenAIError(w, http.StatusTooManyRequests, "下游 Key 额度已用尽")
			return
		}
		// 本地 in-flight 并发限制（按各家官方 RPM 设的保守值，见 inflight.go）。
		// 已达上限 → 429，避免把同一账号并发打爆触发上游限流。
		if !InFlight.AcquireWait(a.ID, inflightMaxWait) {
			writeBusy(w, a.ID)
			return
		}
		defer InFlight.Release(a.ID)
		// 前置冷却检查：该 agent 的该模型还在冷却里 → 直接 429，别再去打上游。
		// （口径来自 NoteError 的官方错误码分类：4011 日额度→到次日；4007/3004 限流→2min；
		//  4015 风控→10min；4050-4052 排队超时→30s。）
		if cd := Limits.Find(a.ID, model); cd != nil {
			writeOpenAIError(w, http.StatusTooManyRequests,
				"冷却中（"+cd.Kind+"）："+cd.Message)
			return
		}
		// 统一请求结构（四家共用；tools 等字段原样透传）
		creq := ChatRequest{
			Model: model, Messages: req.Messages, Stream: req.Stream,
			Tools: req.Tools, ToolChoice: req.ToolChoice, MaxTokens: req.MaxTokens,
			Temperature: req.Temperature, TopP: req.TopP, Stop: req.Stop,
			Raw: bodyBytes,
		}

		// === 流式分支：agent 实现了 Streamer 就走逐 token SSE ===
		if req.Stream {
			if st, ok := relayStreamer(a); ok {
				ctx, cancel := context.WithTimeout(r.Context(), 600*time.Second)
				defer cancel()
				okStream, errMsg := handleStream(w, ctx, a, model, creq, st)
				if okStream {
					// 用 handleStream 算出的用量记账：上游不给 usage 时它是按字符估算的，
					// 否则用量页会永远是 0（实测 deveco 流式完全不带 usage 帧，
					// 余额却掉了 50M+，两边完全对不上）。
					Stats.RecordModel(a.ID, model, "v1_chat", lastStreamUsage, nil)
					if dk != nil {
						DKeys.Record(dk, 0)
					}
				} else {
					Stats.RecordModel(a.ID, model, "v1_chat", Usage{}, errors.New(errMsg))
					Limits.NoteError(a.ID, model, errors.New(errMsg))
				}
				return
			}
			// 没有 Streamer → 落到下面聚合后一次性返回（客户端会拿到 JSON，不理想但不会崩）
		}

		ctx, cancel := context.WithTimeout(r.Context(), 300*time.Second)
		defer cancel()
		resp, err := rel.Chat(ctx, creq)
		if err != nil {
			Stats.RecordModel(a.ID, model, "v1_chat", Usage{}, err)
			Limits.NoteError(a.ID, model, err)
			writeOpenAIError(w, http.StatusBadGateway, err.Error())
			return
		}
		Stats.RecordModel(a.ID, model, "v1_chat", resp.Usage, nil)
		if dk != nil {
			DKeys.Record(dk, 0)
		}
		id := resp.ID
		if id == "" {
			id = "chatcmpl-" + fmt.Sprint(time.Now().UnixNano())
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": id, "object": "chat.completion", "created": time.Now().Unix(),
			"model": req.Model,
			"choices": []map[string]any{{
				"index": 0, "finish_reason": "stop",
				"message": map[string]any{"role": "assistant", "content": resp.Content},
			}},
			"usage": map[string]any{
				"prompt_tokens": resp.Usage.PromptTokens, "completion_tokens": resp.Usage.CompletionTokens,
				"total_tokens": resp.Usage.PromptTokens + resp.Usage.CompletionTokens,
			},
		})
	})
}
