package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// 四分区统一路由：每个 agent 的四个功能用同一套 HTTP 接口暴露。
//
//   POST /api/{agent}/login/start      {"region":"cn"}  → {session_id, auth_url, ...}
//   GET  /api/{agent}/login/poll?session_id=           → {done, error, uid, label}
//   POST /api/{agent}/checkin                           → {status, message}
//   GET  /api/{agent}/quota                             → {available, used, unit}
//   GET  /api/{agent}/models                            → {models:[...]}
//   POST /api/{agent}/relay        {"model":"trae:xxx","messages":[...]} → {content, usage}
//   GET  /login/callback（各模块自行认领回调参数）

// CallbackHandler 可选接口：模块实现它就能收到统一回调。
// 返回 (handled, htmlMessage)。
type CallbackHandler interface {
	HandleCallback(q url.Values) (bool, string)
}

// RegisterAgentRoutes 注册四分区统一路由 + 统一回调。
func RegisterAgentRoutes(mux *http.ServeMux, reg *Registry) {
	mux.HandleFunc("POST /api/{agent}/login/start", func(w http.ResponseWriter, r *http.Request) {
		a, ok := reg.Get(r.PathValue("agent"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown agent"})
			return
		}
		lg := a.Login()
		if lg == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "login 分区未接入"})
			return
		}
		var req struct {
			Region string `json:"region"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Region == "" {
			req.Region = "cn"
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		sess, err := lg.StartLogin(ctx, req.Region)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"session_id": sess.SessionID, "auth_url": sess.AuthURL, "auth_url2": sess.AuthURL2,
			"user_code": sess.UserCode, "need_login_first": sess.NeedLoginFirst, "message": sess.Message,
		})
	})

	mux.HandleFunc("GET /api/{agent}/login/poll", func(w http.ResponseWriter, r *http.Request) {
		a, ok := reg.Get(r.PathValue("agent"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown agent"})
			return
		}
		lg := a.Login()
		if lg == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "login 分区未接入"})
			return
		}
		sid := r.URL.Query().Get("session_id")
		if sid == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing session_id"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		res, err := lg.PollLogin(ctx, sid)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"done": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"done": res.Done, "error": res.Error, "uid": res.UID, "label": res.Label, "message": res.Message,
		})
	})

	mux.HandleFunc("POST /api/{agent}/checkin", func(w http.ResponseWriter, r *http.Request) {
		a, ok := reg.Get(r.PathValue("agent"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown agent"})
			return
		}
		ck := a.Checkin()
		if ck == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "checkin 分区未接入"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		res, err := ck.Checkin(ctx)
		if err != nil {
			Stats.Record(a.ID, "checkin", Usage{}, err)
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		Stats.Record(a.ID, "checkin", Usage{}, nil)
		latestMu.Lock()
		resCopy := res
		latestCheckin[a.ID] = &resCopy
		latestMu.Unlock()
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("GET /api/{agent}/quota", func(w http.ResponseWriter, r *http.Request) {
		a, ok := reg.Get(r.PathValue("agent"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown agent"})
			return
		}
		q := a.Quota()
		if q == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "quota 分区未接入"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		b, err := q.Balance(ctx)
		if err != nil {
			Stats.Record(a.ID, "quota", Usage{}, err)
			Limits.NoteError(a.ID, "", err)
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		Stats.Record(a.ID, "quota", Usage{}, nil)
		// 余额缓存到内存（供面板直接显示，不用每次点按钮）
		latestMu.Lock()
		latestQuota[a.ID] = &b
		latestMu.Unlock()
		AppendBalance(a.ID, b) // 余额快照落盘（趋势页用）
		writeJSON(w, http.StatusOK, b)
	})

	mux.HandleFunc("GET /api/{agent}/models", func(w http.ResponseWriter, r *http.Request) {
		a, ok := reg.Get(r.PathValue("agent"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown agent"})
			return
		}
		rel := a.Relay()
		if rel == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "relay 分区未接入"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		ms, err := rel.Models(ctx)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"models": ms})
	})

	mux.HandleFunc("POST /api/{agent}/relay", func(w http.ResponseWriter, r *http.Request) {
		a, ok := reg.Get(r.PathValue("agent"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown agent"})
			return
		}
		rel := a.Relay()
		if rel == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "relay 分区未接入"})
			return
		}
		var req ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
			return
		}
		req.Model = strings.TrimPrefix(req.Model, a.ModelPrefix)
		ctx, cancel := context.WithTimeout(r.Context(), 300*time.Second)
		defer cancel()
		resp, err := rel.Chat(ctx, req)
		if err != nil {
			Stats.RecordModel(a.ID, req.Model, "relay", Usage{}, err)
			Limits.NoteError(a.ID, req.Model, err)
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		Stats.RecordModel(a.ID, req.Model, "relay", resp.Usage, nil)
		writeJSON(w, http.StatusOK, resp)
	})

	// 统一登录回调（Trae/DevEco 都打这里；各模块自行认领）。
	handler := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			for k, vs := range r.PostForm {
				if len(vs) > 0 {
					q.Set(k, vs[0])
				}
			}
		}
		for _, a := range reg.All() {
			lg := a.Login()
			if lg == nil {
				continue
			}
			cb, ok := lg.(CallbackHandler)
			if !ok {
				continue
			}
			if handled, msg := cb.HandleCallback(q); handled {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte("<html><head><meta charset=utf-8><meta name=viewport content='width=device-width,initial-scale=1'></head><body style='font-family:system-ui;padding:24px;background:#0f1115;color:#e6e6e6'><h3>" + msg + "</h3></body></html>"))
				return
			}
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("no pending login session"))
	}
	// 回调入口：华为 DevEco 授权页是「POST 表单」提交到 /callback（wb6 用无方法的 HandleFunc 才能接住，
	// 之前这里只注册了 GET → POST 打到 Go 1.22 ServeMux 直接回 405 Method Not Allowed）。
	// 所以 GET/POST 都要注册，另加 OPTIONS 应对预检。
	for _, pat := range []string{"GET /login/callback", "POST /login/callback", "GET /callback", "POST /callback", "OPTIONS /callback"} {
		mux.HandleFunc(pat, handler)
	}
}
