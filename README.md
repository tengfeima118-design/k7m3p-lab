# k7m3p — 空网关（模块化底座）

单进程 Go HTTP 网关：**只提供服务器 + 模块注册表 + 最小面板**，不含任何渠道逻辑。
各 agent（WorkBuddy / Trae / MiniMax / DevEco）的反代、登录、签到、余额、模型
全部作为可插拔 Module 挂进来。

## 目录

```
main.go                     入口：netfix.Init() → 注册模块 → 起 HTTP
internal/core/module.go     Module 接口 + Registry（挂载点）
internal/core/panel.go      网关自身路由：/healthz、/panel/api/overview、/panel/
internal/netfix/netfix.go   Android 必需：公共 DNS dialer + 系统证书池回退
shell-src/                  Java 壳（前台服务 + WebView 面板 + wakelock）
patches/build_apk.sh        无 Gradle 手编 APK 链
.github/workflows/          GHA 构建 → Release rolling-v7
```

## 模块契约（internal/core/module.go）

```go
type Module interface {
    ID() string                 // 短名，用于路由与面板
    Name() string
    Caps() []string             // login/checkin/balance/models/relay
    Routes(mux *http.ServeMux)  // 自己注册路由：数据面 /v1/*，管理面 /panel/api/<id>/*
    Status() map[string]any     // 面板/状态摘要（不含凭证）
}
```

新增一个 agent = 写一个包实现 Module，在 `main.go` 里 `reg.Register(x.New())`；
核心（服务器、面板、注册表）不改。

## 当前状态

**空网关**：`modules=0`。`/healthz` 200、`/panel/` 最小面板（显示已注册模块列表）。
端口 17864，无 api_key，只监听 127.0.0.1。
