package core

import (
	"context"
	"encoding/json"
	"fmt"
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

// bearerOK 鉴权：api_key 为空 = 不鉴权；非空则接受 admin api_key 或启用的下游 Key（sk-dk-…）。
func bearerOK(r *http.Request) bool {
	key := Cfg().APIKey
	if key == "" {
		return true
	}
	return VerifyDKeyOrAdmin(key, reqToken(r))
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
		var req struct {
			Model    string    `json:"model"`
			Messages []Message `json:"messages"`
			Stream   bool      `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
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
		ctx, cancel := context.WithTimeout(r.Context(), 300*time.Second)
		defer cancel()
		resp, err := rel.Chat(ctx, ChatRequest{Model: model, Messages: req.Messages, Stream: false})
		if err != nil {
			Stats.Record(a.ID, "v1_chat", Usage{}, err)
			Limits.NoteError(a.ID, model, err)
			writeOpenAIError(w, http.StatusBadGateway, err.Error())
			return
		}
		Stats.Record(a.ID, "v1_chat", resp.Usage, nil)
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
