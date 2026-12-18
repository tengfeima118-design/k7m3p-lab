# k7m3p — 空网关（四个功能分区 + 模块挂载点）

单进程 Go HTTP 网关。**四个功能分区固定存在**（登录 / 签到 / 反代 / 查询模型余额），
四个 agent 的槽位已建好；每个分区的实现都是可插拔模块，从各反代项目拆出来装进来。

## 功能分区（internal/core/capability.go）

| 分区 | 接口 | 方法 |
|---|---|---|
| 登录 | `Loginner` | `StartLogin(ctx, region)` / `PollLogin(ctx, sessionID)` |
| 签到 | `Checkiner` | `Checkin(ctx)` |
| 反代 | `Relayer` | `Models(ctx)` / `Chat(ctx, req)` |
| 查询模型余额 | `Quotaer` | `Balance(ctx)`（模型目录走 Relayer.Models） |

## agent 槽位（internal/core/agent.go）

`Agent` 四个槽位各自可空：`SetLogin / SetCheckin / SetRelay / SetQuota`。
`Agent.Zones()` 返回四分区接入情况；`Registry.FindByModel("trae:xxx")` 按模型前缀找 agent。

当前已注册 4 个 agent（接入进度）：

| agent | 模型前缀 | 区域 | 登录 | 签到 | 反代 | 查询模型余额 |
|---|---|---|---|---|---|---|
| workbuddy | workbuddy: | cn, global | **已接入** | **已接入** | **已接入** | **已接入** |
| trae | trae: | cn, global | **已接入** | **已接入** | **已接入** | **已接入** |
| minimax | minimax: | cn, global | **已接入** | **已接入** | **已接入** | **已接入** |
| deveco | deveco: | cn | **已接入** | **已接入**（no_task，无签到） | **已接入** | **已接入** |

已接入 4 家（16/16 分区）：
- **workbuddy** = vendor EchoPing07/Buddy-2API-Go 的 `internal/upstream`（client/fingerprint/cache_key/classify/images）
  + `internal/auth`（token.go）+ `internal/billing`；`internal/config` 只取端点表（bcrypt 不要）；
  外层 `internal/agents/workbuddy/workbuddy.go` 实现四接口（设备流登录、CN 签到、get-user-resource 余额、
  /v3/config 模型、/v2/chat/completions 反代 SSE 聚合）。
- **trae** = vendor XCool-603/trae2api 的 `internal/traectl` + `vscdb`（纯标准库）；
- **minimax** = vendor workbuddy2api-panel 的 `internal/minimax`（+ appdir）；
- **deveco** = 无现成项目，按 2026-12 实测协议手写。

## 接口

- `GET /healthz` → `{"ok":true,"service":"k7m3p-gateway"}`
- `GET /panel/api/overview` → 四分区总览（zones / agents / filled / total）
- `GET /panel/api/agents/{id}/zones` → 单 agent 四分区详情
- `GET /panel/` → 面板：四分区操作（登录 / 签到 / 查余额 / 反代）+ 每个 agent 的**状态区**（账号清单、最近余额、用量计数、429 冷却）+ 网关设置（api_key）
- `GET /panel/api/agents/{id}/state` → `{accounts, quota, checkin, stats, limits, zones}`
- `GET /panel/api/settings` / `POST /panel/api/settings/api_key` → 读写 config.json 的 api_key（空 = 不鉴权）

统一 OpenAI 兼容入口（core/v1.go）：
- `GET /v1/models` → 四家模型合并（id 带 agent 前缀）
- `POST /v1/chat/completions` → 按 `模型前缀` 路由到对应 agent 的 Relayer；api_key 非空时需 `Authorization: Bearer <key>`
- 每次请求计入 `stats`，限流/额度错误（429 / 6004 / 14018 / 402）记入 `limits`（含从文案抠出的 UTC+8 重置时间）

## 四家共用面板（单页面，左侧导航）

`/panel/` 一个页面，左侧七项：账号池 / 用量 / 积分构成 / 余额趋势 / 模型与档位 / API 接口设置 / 运行日志。
数据来自统一接口（四家合并，每条带 `agent`）：

| 接口 | 内容 |
|---|---|
| `GET /panel/api/accounts` | 四家账号混排（余额、到期、429 冷却、分区接入） |
| `GET /panel/api/usage` | 当日 + 累计用量（按 agent；落盘 `data/stats/usage-YYYY-MM-DD.json`） |
| `GET /panel/api/packages` | 积分构成：四家额度包逐包明细（PackageLister 可选接口） |
| `GET /panel/api/balance_history?days=30` | 余额趋势（`data/stats/balance.jsonl`，每次查余额落一条） |
| `GET /panel/api/models` | 四家模型合并 |
| `GET /panel/api/config` | api_key 状态、监听地址、路由 |
| `GET /panel/api/logs` | 最近 200 条运行日志 |
| `POST /panel/api/settings/api_key` | 改 api_key（写 config.json） |

用量与余额历史落盘，**重启后不丢**（`core.SetStatsDir("stats")`，相对数据根）。
PackageLister：workbuddy（billing.Accounts 逐包）、trae（EntUsage 权益包）、minimax（credit details 逐包）、deveco（单行）。

## 余额自动刷新 + 每日净获得 + 下游 Key（2026-12-18）

- `internal/core/autobal.go`：`RefreshBalances`（四家各查一次余额并落快照）、`StartBalanceAutoRefresh(reg, 30min)`；
  `DailyFlows` 把 `balance.jsonl` 折成每日：相邻采样差 delta → `gained=max(0,delta)` / `consumed=max(0,-delta)` / `change=delta`，
  按本地日汇总，今日 `full=false`。**净获得 > 0 = 当天真的进账（判签到成功）**。
- `/panel/api/balance_history` 现在同时返回 `daily`（每日流量）与 `samples`（样本数）。
- `POST /panel/api/refresh_balances`：面板「立即刷新余额」按钮（后台每 30 分钟自动跑一次，不点也会有）。
- `internal/core/dkeys.go`：下游 Key（照 workbuddy2api dkeys）：`sk-dk-` + 16B 随机，只存 sha256 摘要（`digest`），
  明文只创建时返回一次；`SetDKeysPath(data/dkeys.json)` 重启不丢；字段 name/unlimited/credit_limit/max_concurrent/rate_per_minute/used_credits/req_count。
- 路由（照 wb2api panel/access.go）：`GET /panel/api/access`、`GET|POST /panel/api/dkeys`、
  `POST /panel/api/dkeys/{id}/toggle`、`POST /panel/api/dkeys/{id}/remove`。
- `/v1/*` 鉴权接受 admin api_key 或启用的下游 Key（`VerifyDKeyOrAdmin`）；下游 Key 请求会计 ReqCount。
- 面板换成 workbuddy2api-android 的 CSS（45.9KB 令牌/组件，`.box`/`.kpis`/`table.acc`/`.tag`/`.bar`/`.vtabs`/`.acts-inner`/明暗）：
  侧栏 7 项带 SVG 图标、顶栏（明暗切换/刷新/添加账号）、账号池 KPI 6 张 + 域筛选（全部/国内/国际）+ 账号表 + 登录弹层；
  余额趋势页有柱状图 + 逐日明细表；API 接口设置页有 Base URL/鉴权 + 下游 Key 表 + 创建 Key + admin api_key。

## 2026-12-18 晚：双栈监听 + 启动即刷余额 + 模型筛选排序

- **双栈监听**（main.go）：除 `127.0.0.1:<port>` 外再起一个 `[::1]:<port>`（只回环，不监听 0.0.0.0）。
  原因：华为 DevEco 授权页（`consent-efd4e863.js`）用 `form POST http://localhost:<port>/callback`，
  Android 上 localhost 先试 ::1 → 只有 v4 监听时页面一直转圈。wb6 `internal/deveco/login.go` 用 `:port` 双栈同理。
- **启动即查一次余额**（main.go `go core.RefreshBalances(reg)`）：之前 `StartBalanceAutoRefresh` 先 sleep 30 分钟才首震，
  面板初开无数据要手点。现在启动立刻刷，并写一条日志「余额刷新：N/4 家成功」。
- **模型页**：`ModelInfo.Rate`（`core.ParseRate` 解析「倍率 0.78 / x0.79 / 0.20x」；无倍率 =0 排最后）；
  `/panel/api/models?agent=trae` 只查一家；面板加 agent 下拉（全部/四家）+ 排序下拉（倍率↑ / 倍率↓ / 上下文↓），表头加「倍率」列。
  实测（17879）：20 个模型；选 trae → 全是 trae；rate_asc 开头 0.06,0.06,0.06,0.08…；rate_desc 开头 1.83,1.50,0.98,0.78…
- 单测：`core.ParseRate`（`internal/core/rate_test.go`）。

## 系统 DNS 注入（2026-12-18 晚，修 operation not permitted）

真机报错：`dial tcp: lookup cn.devecostudio.huawei.com on [::1]:53 … write udp 192.168.1.4->223.5.5.5:53: operation not permitted`。
根因：Android 防火墙只放行 app uid 向**当前网络的 DNS** 发 53；我们 netfix 写死公网 223.5.5.5/119.29.29.29/8.8.8.8，被拦。
（shell uid 2000 不受限，所以探针能通；app uid 10422 受限。）

修法：
- `GatewayService.java`：启动时用 `ConnectivityManager.getLinkProperties(getActiveNetwork()).getDnsServers()` 写 `data/dns.txt`（一行一个）。
- `main.go`：`netfix.LoadDNSServersFromFile(<datadir>/dns.txt)`，日志打「已载入系统 DNS」。
- `netfix.SetDNSServers`：非 link-local 排前（192.168.1.1），`fe80::1%wlan0` 这类带 zone 的排后（保留 %zone）；公网候选仍作尾部备用。
- 单测 `internal/netfix/netfix_test.go`（顺序/文件读取）。

## Trae 登录：固定 17388 本地回调 + 在线探测
`traectl.StartLoginWithFixedCallback(prod, opt, 17388)`：授权页「认证中」会探 `127.0.0.1:17388`，
探不到就不发凭据。所以：① 端口固定 17388（不能随机，被占时报错不回退）；② 无凭据参数的请求回 200 + CORS 且不结束会话；
③ OPTIONS 预检回 204 + CORS；④ 成功/失败回调后关监听。依据：wb6 `internal/panel/trae_login.go` 与
MangMax/trae-workbuddy-switch `crates/buddy-switch-core/src/modules/trae/oauth.rs`。
重复发起登录会关掉旧 17388 会话，旧 session 轮询返回「已被新的登录会话取代」。

## 构建（固定签名）
`patches/build_apk.sh` 从 GitHub Secrets 取 `KEYSTORE_BASE64`（base64 的 `gw7.ks`）与 `KEYSTORE_PASSWORD`，
不再现场 `keytool -genkeypair`。密钥原件在 `/sdcard/opeRit/root/keys/`（`gw7.ks` / `gw7.key` / `gw7.crt` / `gw7.password`）。
指纹（SHA-256）：`01:64:28:89:46:67:44:ED:C2:DE:6A:93:39:84:0D:8F:FA:E6:2C:68:77:73:5E:E3:E7:5D:95:F7:28:3C:E3:D0`

四分区统一接口（core/routes.go）：
- `POST /api/{agent}/login/start` body `{"region":"cn"}` → `{session_id, auth_url}`
- `GET  /api/{agent}/login/poll?session_id=` → `{done, error, uid, label}`
- `POST /api/{agent}/checkin` → `{status, message}`
- `GET  /api/{agent}/quota` → `{available, used, unit}`
- `GET  /api/{agent}/models` → `{models:[...]}`
- `POST /api/{agent}/relay` body `{model, messages}` → `{content, usage}`
- `GET  /login/callback` / `GET /callback` → 各模块自行认领登录回调

## 目录

```
main.go                     入口：netfix.Init() → 注册 4 个 agent → 起 HTTP
internal/core/capability.go 四分区接口与数据类型
internal/core/agent.go      Agent 槽位 + Registry
internal/core/panel.go      /healthz、/panel/api/*、/panel/
internal/netfix/netfix.go   Android 必需：公共 DNS dialer + 系统证书池回退
shell-src/                  Java 壳（com.dsh.gw7；前台服务 + WebView + wakelock）
patches/build_apk.sh        GHA 手编 APK 链 → out/AgentHub-v7.apk
```

## 下一步

四家 16/16 分区全部接入；待真机实测登录/签到/余额/反代。
