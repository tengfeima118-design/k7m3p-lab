package traectl

// 固定端口 17388 的本地回调 + 在线探测服务。
//
// 为什么必须固定 17388（两个独立现成项目都写死，不是猜的）:
//   - wb6 internal/panel/trae_login.go L1-140: traeOAuthCallbackPort = 17388，
//     注释「官网授权页在「认证中，正在验证身份」阶段会探测本地 127.0.0.1:17388 是否有客户端在监听」。
//   - MangMax/trae-workbuddy-switch crates/buddy-switch-core/src/modules/trae/oauth.rs:
//     CALLBACK_PORT = 17388，「端口不能交给系统随机分配」「第一条请求通常是探测，必须回 200 + CORS」
//     「OPTIONS 预检回 204 + CORS」「探不到就永远卡在认证中」「被占时绝不回退随机端口，要明确报错」。
//
// 少了 CORS，浏览器会拦掉跨源（https 页 → http://127.0.0.1）探测响应，授权页照样判「不在线」。

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// TraeCallbackPort 授权页探测的固定端口。
const TraeCallbackPort = 17388

// hasCredentialMarker 区分「授权回调」与「在线探测」。
var cbCredentialMarkers = []string{"authCodeInfo", "code=", "code&", "accessToken", "access_token", "refreshToken", "refresh_token"}

func queryHasCredential(rawQuery string) bool {
	if rawQuery == "" {
		return false
	}
	for _, k := range cbCredentialMarkers {
		if strings.Contains(rawQuery, k) {
			return true
		}
	}
	return false
}

func writeCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	w.Header().Set("Access-Control-Max-Age", "600")
}

// StartLoginWithFixedCallback 在固定端口起本地回调服务（探测应答 + 回调换票）。
func StartLoginWithFixedCallback(p Product, opt LoginOptions, port int) (*LoginSession, error) {
	cbURL := fmt.Sprintf("http://127.0.0.1:%d%s", port, CallbackPath)
	s, err := StartLoginWithCallback(p, opt, cbURL)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("本地回调端口 %d 绑定失败：%v（可能被 Trae 客户端或其它程序占用，请关闭后重试）", port, err)
	}
	s.port = port
	s.listener = ln

	mux := http.NewServeMux()
	handler := func(w http.ResponseWriter, r *http.Request) {
		writeCORS(w)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !queryHasCredential(r.URL.RawQuery) {
			// 授权页的在线探测：必须 200（不能结束会话）。
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "ok")
			return
		}
		if _, err := s.ProcessCallback(r.URL.RawQuery); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, "<html><head><meta charset=utf-8><title>登录失败</title></head><body style='font-family:system-ui;padding:24px'><h3>Trae 登录失败："+escHTML(err.Error())+"</h3><p>请回到面板重新发起登录。</p></body></html>")
			// 会话失败也释放 17388（MangMax oauth.rs：成功/失败/超时都释放端口）。
			go func() { time.Sleep(300 * time.Millisecond); s.Close() }()
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<html><head><meta charset=utf-8><title>登录成功</title></head><body style='font-family:system-ui;padding:24px'><h3>Trae 账号授权成功</h3><p>凭据已保存，可以关闭此页回到面板。</p></body></html>")
		// 拿到凭据后立即关闭本地监听（只在拿到凭据前应答探测）。
		go func() { time.Sleep(300 * time.Millisecond); s.Close() }()
	}
	mux.HandleFunc(CallbackPath, handler)
	mux.HandleFunc("/", handler)
	s.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := s.srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			s.fail(fmt.Errorf("traectl: 本地回调服务异常: %w", err))
		}
	}()
	return s, nil
}

func escHTML(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&#34;")
	return r.Replace(s)
}
