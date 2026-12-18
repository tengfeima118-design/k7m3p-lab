// Package netfix: Android 上 Go 出站网络的两个必需修复（真机实测）。
//
//  1. Android 没有 /etc/resolv.conf → Go 默认 resolver 走 [::1]:53 → 所有域名解析失败。
//     修法：net.Resolver{PreferGo:true, Dial ↔ 公共 DNS}。
//  2. CGO_ENABLED=0 的 Go 二进制在 Android 上 x509.SystemCertPool() 返回
//     “不报错但空”的池 → 所有 HTTPS 报 certificate signed by unknown authority。
//     修法：系统池 len(Subjects())>0 才用；否则扫系统 cacerts 目录。
//
// 接入方式：Init() 在进程启动最早处替换 http.DefaultTransport（覆盖 30 处
// `&http.Client{}` 默认走 DefaultTransport 的调用）；显式自建 Transport 的
// 5 处调用 DialContext()/TLSConfig() 接入。
package netfix

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// DnsServers 由启动方（Android 壳）注入当前网络的 DNS（来自 ConnectivityManager）。
// 为什么必需：Android 防火墙只放行 app uid 向「当前网络配置的 DNS」发 53；
// 写死公网 223.5.5.5/8.8.8.8 会被丢掉 → "write udp …->223.5.5.5:53: operation not permitted"。
var (
	mu         sync.RWMutex
	networkDNS []string
	publicDNS  = []string{"223.5.5.5", "119.29.29.29", "8.8.8.8"}
)

// LoadDNSServersFromFile 从文件读系统 DNS（一行一个；Java 壳用 ConnectivityManager 写）。
func LoadDNSServersFromFile(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var list []string
	for _, line := range strings.Split(string(b), "\n") {
		if s := strings.TrimSpace(line); s != "" {
			list = append(list, s)
		}
	}
	if len(list) == 0 {
		return false
	}
	SetDNSServers(list)
	return true
}

// SetDNSServers 注入系统 DNS（"192.168.1.1" / "fe80::1%wlan0" 均可；带 %zone 的会剥掉 zone）。
func SetDNSServers(servers []string) {
	var global, linkLocal []string
	for _, s := range servers {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		s = strings.TrimPrefix(s, "/") // dumpsys 显示带 / 前缀
		// IPv6 zone（fe80::1%wlan0）保留：link-local 没 zone 不可用；JoinHostPort 会正确括起来
		host := s
		if i := strings.Index(host, "%"); i > 0 {
			host = host[:i]
		}
		if strings.HasPrefix(strings.ToLower(host), "fe80:") {
			linkLocal = append(linkLocal, s) // 链路本地放后面：可能没路由/要多等一轮
		} else {
			global = append(global, s)
		}
	}
	out := append(global, linkLocal...)
	mu.Lock()
	networkDNS = out
	mu.Unlock()
}

func dnsCandidates() []string {
	mu.RLock()
	n := append([]string{}, networkDNS...)
	mu.RUnlock()
	// 先系统 DNS（唯一被防火墙放行的），再公网备用
	return append(n, publicDNS...)
}

func newDialer() *net.Dialer {
	d := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	d.Resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var lastErr error
		for _, s := range dnsCandidates() {
			addr := net.JoinHostPort(s, "53")
			dd := net.Dialer{Timeout: 5 * time.Second}
			c, err := dd.DialContext(ctx, network, addr)
			if err != nil {
				lastErr = err
				continue
			}
			return c, nil
		}
		if lastErr == nil {
			lastErr = errors.New("dns: no servers")
		}
		return nil, lastErr
	}}
	return d
}

// DialContext 供显式自建 Transport 使用。
func DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return newDialer().DialContext(ctx, network, addr)
}

func androidRootPool() *x509.CertPool {
	if pool, err := x509.SystemCertPool(); err == nil && pool != nil && len(pool.Subjects()) > 0 {
		return pool
	}
	dirs := []string{
		"/system/etc/security/cacerts",
		"/apex/com.android.conscrypt/cacerts",
		"/data/misc/user/0/cacerts-added",
	}
	pool := x509.NewCertPool()
	loaded := 0
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			pem, err := os.ReadFile(dir + "/" + e.Name())
			if err != nil {
				continue
			}
			if pool.AppendCertsFromPEM(pem) {
				loaded++
			}
		}
	}
	if loaded == 0 {
		return nil
	}
	return pool
}

// TLSConfig 返回带系统根证书的 TLS 配置（Android 空池已修）。
func TLSConfig() *tls.Config {
	return &tls.Config{RootCAs: androidRootPool()}
}

// NewTransport 返回带 Android 修复的 Transport。
func NewTransport() *http.Transport {
	tr := &http.Transport{
		DialContext:         DialContext,
		TLSClientConfig:     TLSConfig(),
		TLSHandshakeTimeout: 15 * time.Second,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}
	return tr
}

// Init 把 http.DefaultTransport 换成带 DNS/TLS 修复的版本。
// 必须在进程启动最早处（main 开头）调用一次。
func Init() {
	http.DefaultTransport = NewTransport()
}
