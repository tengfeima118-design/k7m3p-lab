// 空网关：只提供 HTTP 服务器 + 模块注册表 + 最小面板，不含任何渠道逻辑。
// 各 agent 的反代/登录/签到/余额/模型都以 Module 形式注册进来（见 internal/core）。
package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"k7m3p/internal/core"
	"k7m3p/internal/netfix"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:17864", "监听地址")
	cfgPath := flag.String("config", "./data/config.json", "配置路径（同时用作数据根）")
	flag.Parse()

	netfix.Init() // Android: DNS + 系统证书池修复

	// 数据根 = 配置文件所在目录（Android 上 exe 在 APK 的 lib 目录不可写）。
	if dir := filepath.Dir(*cfgPath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
		_ = os.Chdir(dir)
	}

	reg := core.NewRegistry()
	// 模块挂载点：现在为空。以后每个 agent 在这里 Register(...)。

	mux := http.NewServeMux()
	core.RegisterGatewayRoutes(mux, reg, time.Now())

	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatalf("listen %s: %v", *listen, err)
	}
	log.Printf("k7m3p gateway listening on %s (modules=%d)", *listen, len(reg.All()))
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
