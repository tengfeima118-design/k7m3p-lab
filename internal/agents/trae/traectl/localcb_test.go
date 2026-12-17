package traectl

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestQueryHasCredential(t *testing.T) {
	if queryHasCredential("") || queryHasCredential("foo=bar") {
		t.Fatalf("裸探测不应判为回调")
	}
	for _, q := range []string{"authCodeInfo=%7B%7D", "code=abc", "refresh_token=abc", "accessToken=x"} {
		if !queryHasCredential(q) {
			t.Fatalf("%q 应判为回调", q)
		}
	}
}

func TestProbeResponseCORS(t *testing.T) {
	// 复现 Manggrove(oauth.rs) 断言：探测必须 200 + CORS，OPTIONS 预检 204 + CORS，且都不结束会话。
	p := ProductByKeyOrZero("trae-cn")
	s, err := StartLoginWithFixedCallback(p, LoginOptions{}, 17399)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer s.Close()

	r := httptest.NewRequest("GET", "http://127.0.0.1:17399/authorize", nil)
	w := httptest.NewRecorder()
	s.srv.Handler.ServeHTTP(w, r)
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("探测应 200 + CORS，got %d %q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	if st := s.Status()["state"]; st != "waiting" {
		t.Fatalf("探测不应结束会话，state=%v", st)
	}

	r2 := httptest.NewRequest("OPTIONS", "http://127.0.0.1:17399/authorize", nil)
	w2 := httptest.NewRecorder()
	s.srv.Handler.ServeHTTP(w2, r2)
	if w2.Code != 204 || w2.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("OPTIONS 应 204 + CORS，got %d", w2.Code)
	}

	// 授权地址必须带 auth_callback_url=http://127.0.0.1:17388/authorize（FIXED port）
	if !strings.Contains(s.URL, "auth_callback_url=http%3A%2F%2F127.0.0.1%3A17399%2Fauthorize") {
		t.Fatalf("URL 缺固定回调: %s", s.URL)
	}
	// 端口占用时要报错而不是回退随机端口
	if _, err := StartLoginWithFixedCallback(p, LoginOptions{}, 17399); err == nil {
		t.Fatalf("端口被占应报错")
	}
}
