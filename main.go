// 空网关：四个功能分区（登录 / 签到 / 反代 / 查询模型余额）的骨架，
// 四个 agent 的槽位都已建好，但分区还没接入任何模块实现。
package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"k7m3p/internal/agents/deveco"
	"k7m3p/internal/agents/minimax"
	"k7m3p/internal/agents/trae"
	"k7m3p/internal/agents/workbuddy"
	"k7m3p/internal/core"
	"k7m3p/internal/netfix"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:17864", "监听地址")
	cfgPath := flag.String("config", "./data/config.json", "配置路径（同时用作数据根）")
	flag.Parse()

	// 统一时区（默认 Asia/Shanghai，可用 TZ 覆盖）。
	// 必须最先调：Android 壳里进程 Local 是 UTC，会让签到巡检按 UTC 小时触发
	// （9/21 点实际跑到北京 17:00/05:00）、余额趋势/用量按 UTC 切日。
	core.InitTimezone()

	netfix.Init() // Android: DNS + 系统证书池修复
	// 系统 DNS：Go 拿不到 ConnectivityManager，Java 壳会把当前网络 DNS 写到 data/dns.txt；
	// Android 防火墙只放行 app → 当前网络 DNS 的 53，写死公网 DNS 会被拦（operation not permitted）。
	if p := filepath.Join(filepath.Dir(*cfgPath), "dns.txt"); netfix.LoadDNSServersFromFile(p) {
		log.Printf("已载入系统 DNS: %s", p)
	} else {
		log.Printf("未找到 %s，DNS 仅用公网候选（可能被 Android 防火墙拦）", p)
	}

	// 数据根 = 配置文件所在目录（Android 上 exe 在 APK 的 lib 目录不可写）。
	if dir := filepath.Dir(*cfgPath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
		_ = os.Chdir(dir)
	}

	cfg := core.LoadConfig(*cfgPath)
	if cfg.APIKey != "" {
		log.Printf("api_key 已设置（/v1 与面板设置页需要 Bearer）")
	} else {
		log.Printf("api_key 为空：/v1 不鉴权（本机 127.0.0.1 监听）")
	}

	reg := core.NewRegistry()

	// 四个 agent 的槽位（四个功能分区都是空的，等以后接模块）。
	wb := core.NewAgent("workbuddy", "WorkBuddy", "workbuddy:")
	wb.Regions = []string{"cn", "global"}
	wbMod := workbuddy.New(filepath.Join("data", "agents", "workbuddy", "accounts"))
	wb.SetLogin(wbMod)
	wb.SetCheckin(wbMod)
	wb.SetRelay(wbMod)
	wb.SetQuota(wbMod)
	reg.Register(wb)

	traeAg := core.NewAgent("trae", "Trae", "trae:")
	traeAg.Regions = []string{"cn", "global"}
	traeMod := trae.New(filepath.Join("data", "agents", "trae", "accounts"))
	traeAg.SetLogin(traeMod)
	traeAg.SetCheckin(traeMod)
	traeAg.SetRelay(traeMod)
	traeAg.SetQuota(traeMod)
	reg.Register(traeAg)

	mm := core.NewAgent("minimax", "MiniMax", "minimax:")
	mm.Regions = []string{"cn", "global"}
	mmMod := minimax.NewModule(filepath.Join("data", "agents", "minimax", "accounts.json"))
	mm.SetLogin(mmMod)
	mm.SetCheckin(mmMod)
	mm.SetRelay(mmMod)
	mm.SetQuota(mmMod)
	reg.Register(mm)

	dv := core.NewAgent("deveco", "DevEco Code", "deveco:")
	dv.Regions = []string{"cn"}
	dvMod := deveco.New(filepath.Join("data", "agents", "deveco", "accounts.json"))
	dv.SetLogin(dvMod)
	dv.SetCheckin(dvMod)
	dv.SetRelay(dvMod)
	dv.SetQuota(dvMod)
	reg.Register(dv)

	// 模块挂载点：以后每个 agent 的四个功能各 Register 实现：
	//   agent.SetLogin(x) / SetCheckin(x) / SetRelay(x) / SetQuota(x)

	started := time.Now()
	mux := http.NewServeMux()
	core.RegisterGatewayRoutes(mux, reg, started)
	core.RegisterAgentRoutes(mux, reg)
	core.RegisterV1Routes(mux, reg)
	core.RegisterUnifiedRoutes(mux, reg)
	core.RegisterAccessRoutes(mux)
	// MCP 端点（/mcp，streamable-http + JSON-RPC）。Operit2 连进来查状态/日志/余额。
	core.RegisterMCPRoutes(mux, reg, started)
	// token 保活排程（照 wb6 keepalive：默认每天 22 点刷新全部账号 token）。
	core.LoadKeepaliveConfigFromFile(*cfgPath)
	core.StartKeepaliveScheduler(reg)
	// 每日签到巡检（照 wb2api scheduler：默认 9/21 点 + 启动补跑 + 按天记账不重复签）。
	core.LoadCheckinConfigFromFile(*cfgPath)
	core.SetCheckinStampFile(filepath.Join("stamps", "checkin.json"))
	core.StartCheckinScheduler(reg)
	core.DKeys.SetDKeysPath(filepath.Join("data", "dkeys.json"))
	core.StartBalanceAutoRefresh(reg, 30*time.Minute)
	core.SetStatsDir("stats") // cwd 已经是数据根（数据根的上一级就是 config 所在目录）

	// 监听：IPv4 回环 + IPv6 回环双栈（不绑 0.0.0.0，不暴露局域网）。
	// 为什么：华为 DevEco 授权页把回调打到 http://localhost:<port>/callback，
	// Android 上 localhost 会先试 ::1，只有 127.0.0.1 监听时浏览器卡在转圈。
	// wb6 internal/deveco/login.go 用 ":port" 双栈就是为了这个。
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	var lns []net.Listener
	ln4, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatalf("listen %s: %v", *listen, err)
	}
	lns = append(lns, ln4)
	// 从 -listen 里拿端口，再补一个 [::1]:<port>。
	if _, port, perr := net.SplitHostPort(*listen); perr == nil && port != "" {
		if ln6, e6 := net.Listen("tcp", "[::1]:"+port); e6 == nil {
			lns = append(lns, ln6)
			log.Printf("IPv6 回环监听已开: [::1]:%s", port)
		} else {
			log.Printf("IPv6 回环监听失败（不影响 IPv4）: %v", e6)
		}
	}
	log.Printf("k7m3p gateway listening on %s (agents=%d, zones=%d)", *listen, len(reg.All()), len(core.Zones))
	// 启动即查一次余额（不用用户手点）。
	go core.RefreshBalances(reg)
	for i, l := range lns {
		if i == 0 {
			go func(l net.Listener) {
				if err := srv.Serve(l); err != nil && err != http.ErrServerClosed {
					log.Fatal(err)
				}
			}(l)
			continue
		}
		go func(l net.Listener) {
			_ = srv.Serve(l)
		}(l)
	}
	select {}
}
