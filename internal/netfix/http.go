package netfix

import "net/http"

// NewHTTPClient 返回带 Android DNS/TLS 修复的 client（各模块共用）。
func NewHTTPClient() *http.Client {
	return &http.Client{Transport: NewTransport()}
}
