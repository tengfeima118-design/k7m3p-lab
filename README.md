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
- `GET /panel/` → 面板：表格列出每个 agent × 四个分区（已接入/未接入）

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
