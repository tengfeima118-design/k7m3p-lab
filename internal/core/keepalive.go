package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

// token 保活巡检（照 wb6 internal/scheduler/scheduler.go 的 RunKeepaliveNow 机制）。
//
// wb6 的做法（已实测可用）：
//   - 独立的「保活」排程，默认 keepalive_hours=[22]，每天那个点把所有号的 token
//     刷一遍（防止上游 session 闲置过期）；
//   - 面板有 POST /panel/api/keepalive_all 手动触发一次全量保活；
//   - 刷新失败（session dead）连续 N 次才禁用账号，成功一次就清计数。
//
// gw7 的差异：四家模块各自实现，没有一个统一的 pool/auth 抽象。这里加一个
// **可选能力接口 Refresher**（记忆约束 #21：功能级可替换，不加大 Provider 接口），
// 模块实现它就能被保活巡检刷到；没实现就跳过并记一行日志。
//
// 巡检本身不认 agent：只问「谁实现了 Refresher」。

// Refresher 可选能力：刷新本模块所有账号的 access token。
// 返回 (成功号数, 失败号数, 每个失败的原因)。模块自行写回磁盘。
type Refresher interface {
	Name() string // 模块展示名（日志用）
	RefreshAllTokens(ctx context.Context) (okN int, failN int, errs []string)
}

// KeepaliveConfig 保活排程配置（json 落在 config.json 的 schedule.keepalive_hours）。
type KeepaliveConfig struct {
	Hours    []int `json:"keepalive_hours,omitempty"`    // 默认 [22]
	Disabled bool  `json:"keepalive_disabled,omitempty"` // true = 关闭定时保活
}

var (
	keepaliveMu      sync.Mutex
	keepaliveCfg     KeepaliveConfig
	keepaliveLastAt  time.Time
	keepaliveLastOK  int
	keepaliveLastBad int
	keepaliveLastErr []string
)

// SetKeepaliveConfig 设置定时保活的小时（空 = 默认 [22]）。
func SetKeepaliveConfig(c KeepaliveConfig) {
	keepaliveMu.Lock()
	defer keepaliveMu.Unlock()
	if len(c.Hours) == 0 {
		c.Hours = []int{22}
	}
	keepaliveCfg = c
}

// KeepaliveStatus 给面板/MCP 读最近一次保活的结果。
func KeepaliveStatus() map[string]any {
	keepaliveMu.Lock()
	defer keepaliveMu.Unlock()
	last := map[string]any{}
	if !keepaliveLastAt.IsZero() {
		last = map[string]any{
			"at": keepaliveLastAt, "ok": keepaliveLastOK, "failed": keepaliveLastBad,
			"errors": keepaliveLastErr,
		}
	}
	return map[string]any{
		"hours": keepaliveCfg.Hours, "disabled": keepaliveCfg.Disabled,
		"last": last,
	}
}

// RefreshAllTokens 对每个实现了 Refresher 的 agent 刷新全部账号 token（手动保活）。
// 同步执行；面板/接口调用方自己决定超时。
func RefreshAllTokens(ctx context.Context, reg *Registry) map[string]any {
	keepaliveMu.Lock()
	okN, badN, errs := 0, 0, []string{}
	keepaliveLastAt = time.Now()
	keepaliveMu.Unlock()

	out := map[string]any{}
	for _, a := range reg.All() {
		// 能力挂在 Relay 槽之外：模块实例本身可能实现了 Refresher（四家的 Module 都实现了，
		// 但它们是通过各槽注入的同一个对象）。这里直接看各槽的实例。
		rf := refresherOf(a)
		if rf == nil {
			out[a.ID] = map[string]any{"ok": false, "error": "该 agent 未实现 token 保活"}
			errs = append(errs, a.ID+": 未实现 token 保活")
			if len(errs) > keepaliveLastErrMax {
				break
			}
			continue
		}
		subCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		ok, bad, e := rf.RefreshAllTokens(subCtx)
		cancel()
		okN += ok
		badN += bad
		for _, s := range e {
			errs = append(errs, a.ID+": "+s)
		}
		out[a.ID] = map[string]any{"ok": bad == 0, "refreshed": ok, "failed": bad, "errors": e}
		Logf("info", a.ID, fmt.Sprintf("token 保活：刷新 %d 个、失败 %d 个", ok, bad))
	}
	keepaliveMu.Lock()
	keepaliveLastOK, keepaliveLastBad, keepaliveLastErr = okN, badN, errs
	keepaliveMu.Unlock()
	Logf("info", "", fmt.Sprintf("全量 token 保活完成：成功 %d、失败 %d", okN, badN))
	return out
}

const keepaliveLastErrMax = 20

// refresherOf 找 agent 身上实现了 Refresher 的模块实例（四个槽任一即可，
// 因为四家在 gw7 里是同一个 Module 对象注入到四个槽）。
func refresherOf(a *Agent) Refresher {
	for _, slot := range []any{a.Login(), a.Checkin(), a.Relay(), a.Quota()} {
		if slot == nil {
			continue
		}
		if r, ok := slot.(Refresher); ok {
			return r
		}
	}
	return nil
}

// StartKeepaliveScheduler 起定时保活：到了配置的小时就刷一遍（每天一次）。
func StartKeepaliveScheduler(reg *Registry) {
	go func() {
		for {
			time.Sleep(time.Minute)
			keepaliveMu.Lock()
			cfg := keepaliveCfg
			keepaliveMu.Unlock()
			if cfg.Disabled {
				continue
			}
			now := time.Now()
			hit := false
			for _, h := range cfg.Hours {
				if now.Hour() == h {
					hit = true
					break
				}
			}
			if !hit {
				continue
			}
			keepaliveMu.Lock()
			last := keepaliveLastAt
			keepaliveMu.Unlock()
			if !last.IsZero() && last.Year() == now.Year() && last.YearDay() == now.YearDay() {
				continue // 今天已经跑过
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			RefreshAllTokens(ctx, reg)
			cancel()
		}
	}()
}

// LoadKeepaliveConfigFromFile 从 config.json 读 schedule.keepalive_hours（没有就用默认）。
// 配置格式与 wb6 对齐，直接同一份 schema 的字段名，便于从 wb6 搬配置。
func LoadKeepaliveConfigFromFile(path string) KeepaliveConfig {
	var raw struct {
		Schedule struct {
			KeepaliveHours    []int `json:"keepalive_hours"`
			KeepaliveDisabled bool  `json:"keepalive_disabled"`
		} `json:"schedule"`
	}
	b, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(b, &raw)
	}
	c := KeepaliveConfig{Hours: raw.Schedule.KeepaliveHours, Disabled: raw.Schedule.KeepaliveDisabled}
	if len(c.Hours) == 0 {
		c.Hours = []int{22}
	}
	SetKeepaliveConfig(c)
	return c
}
