package workbuddy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"k7m3p/internal/core"
)

func TestModuleStubEndToEnd(t *testing.T) {
	var tokenHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/plugin/auth/state":
			if r.URL.Query().Get("platform") != "CLI" {
				t.Errorf("platform = %q", r.URL.Query().Get("platform"))
			}
			w.Write([]byte(`{"code":0,"data":{"state":"st-123","authUrl":"https://stub/login?state=st-123"}}`))
		case "/v2/plugin/auth/token":
			n := atomic.AddInt32(&tokenHits, 1)
			if n == 1 {
				w.Write([]byte(`{"code":11217,"msg":"login ing..."}`))
				return
			}
			// 造一个带 payload 的假 JWT（sub=uid-from-jwt）
			payload := `{"sub":"uid-from-jwt","nickname":"nick-jwt","exp":2000000000}`
			b := []byte(payload)
			enc := "eyJhbGciOiJub25lIn0." + base64Raw(b) + ".sig"
			w.Write([]byte(fmt.Sprintf(`{"code":0,"data":{"accessToken":"%s","refreshToken":"rt-1","domain":"www.codebuddy.cn","expiresIn":3600}}`, enc)))
		case "/v2/plugin/login/account":
			if r.Header.Get("Authorization") == "" {
				t.Errorf("login/account without bearer")
			}
			w.Write([]byte(`{"code":0,"data":{"uid":"uid-from-account","nickname":"账号昵称"}}`))
		case "/v2/billing/meter/get-user-resource":
			w.Write([]byte(`{"code":0,"data":{"Response":{"Data":{"Accounts":[{"CapacityRemainPrecise":"88.8"}]}}}}`))
		case "/v2/billing/meter/checkin-activity-status":
			w.Write([]byte(`{"code":0,"data":{"active":true,"today_checked_in":false}}`))
		case "/v2/billing/meter/daily-checkin":
			w.Write([]byte(`{"code":0,"data":{"credit":12,"today_checked_in":true}}`))
		case "/v3/config":
			w.Write([]byte(`{"code":0,"data":{"models":[{"id":"auto","name":"Auto","credits":"x1"},{"id":"glm-5.3","name":"GLM","credits":"x0.5"}],"agents":[{"name":"craft","models":["auto","glm-5.3"]}]}}`))
		case "/v2/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			w.Write([]byte("data: {\"id\":\"c1\",\"model\":\"auto\",\"choices\":[{\"delta\":{\"content\":\"hello \"}}]}\n\n"))
			w.Write([]byte("data: {\"id\":\"c1\",\"choices\":[{\"delta\":{\"content\":\"world\"}}],\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":3}}\n\n"))
			w.Write([]byte("data: [DONE]\n\n"))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	m := New(filepath.Join(dir, "accounts"))
	m.ChatBaseCN, m.BillingBaseCN = srv.URL, srv.URL
	m.ChatBaseGlobal, m.BillingBaseGl = srv.URL, srv.URL

	// 1) 登录：start → poll(pending) → poll(success)
	sess, err := m.StartLogin(context.Background(), "cn")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if sess.SessionID != "st-123" || !strings.Contains(sess.AuthURL, "stub/login") {
		t.Fatalf("session: %+v", sess)
	}
	res, err := m.PollLogin(context.Background(), sess.SessionID)
	if err != nil || res.Done {
		t.Fatalf("poll1: %+v err=%v", res, err)
	}
	res, err = m.PollLogin(context.Background(), sess.SessionID)
	if err != nil || !res.Done || res.UID != "uid-from-account" || res.Label != "账号昵称" {
		t.Fatalf("poll2: %+v err=%v", res, err)
	}
	files, _ := os.ReadDir(filepath.Join(dir, "accounts"))
	if len(files) != 1 || files[0].Name() != "cn-uid-from-account.json" {
		t.Fatalf("accounts files: %v", files)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "accounts", files[0].Name()))
	var saved map[string]any
	_ = json.Unmarshal(raw, &saved)
	if saved["access_token"] == "" || saved["refresh_token"] != "rt-1" || saved["uid"] != "uid-from-account" {
		t.Fatalf("saved: %s", raw)
	}

	// 2) 签到
	ck, err := m.Checkin(context.Background())
	if err != nil || ck.Status != core.CheckinOK {
		t.Fatalf("checkin: %+v err=%v", ck, err)
	}

	// 3) 余额
	bal, err := m.Balance(context.Background())
	if err != nil || bal.Available != 88.8 {
		t.Fatalf("balance: %+v err=%v", bal, err)
	}

	// 4) 模型
	ms, err := m.Models(context.Background())
	if err != nil || len(ms) != 2 || ms[0].ID != "auto" {
		t.Fatalf("models: %+v err=%v", ms, err)
	}

	// 5) 反代
	r, err := m.Chat(context.Background(), core.ChatRequest{Model: "auto", Messages: []core.Message{{Role: "user", Content: "hi"}}})
	if err != nil || r.Content != "hello world" || r.Usage.PromptTokens != 7 || r.Usage.CompletionTokens != 3 {
		t.Fatalf("chat: %+v err=%v", r, err)
	}
}
