package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// 回调用例：DevEco 授权页是 POST 表单提交到 /callback，
// 只注册 GET 会让 Go 1.22 ServeMux 回 405 Method Not Allowed（用户真机碰到）。
type fakeLogin struct{ cb CallbackHandler }

func (f fakeLogin) StartLogin(ctx context.Context, region string) (LoginSession, error) {
	return LoginSession{}, nil
}
func (f fakeLogin) PollLogin(ctx context.Context, id string) (LoginResult, error) {
	return LoginResult{}, nil
}

type fakeCallback struct{}

func (fakeCallback) HandleCallback(q url.Values) (bool, string) {
	if q.Get("tempToken") == "" {
		return false, ""
	}
	return true, "ok"
}

func TestCallbackAcceptsGetAndPost(t *testing.T) {
	reg := NewRegistry()
	a := NewAgent("deveco", "DevEco", "deveco:")
	a.SetLogin(fakeLogin{cb: fakeCallback{}})
	reg.Register(a)
	mux := http.NewServeMux()
	RegisterAgentRoutes(mux, reg)

	for _, method := range []string{"GET", "POST"} {
		var req *http.Request
		if method == "POST" {
			req = httptest.NewRequest("POST", "/callback", nil)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.PostForm = url.Values{"tempToken": {"t"}, "siteId": {"1"}}
		} else {
			req = httptest.NewRequest("GET", "/callback?tempToken=t&siteId=1", nil)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s /callback = %d (want 200)", method, w.Code)
		}
	}
}
