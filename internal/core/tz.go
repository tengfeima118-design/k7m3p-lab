package core

import (
	"os"
	"sync"
	"time"
)

// 统一时区。
//
// 为什么需要：Android 壳里跑的进程 time.Local 是 UTC（壳没设 TZ，
// 容器 date 也显示 UTC）。于是所有按“本地日”的逻辑全部按 UTC 切：
//   - 签到巡检 checkin_hours=[9,21] 实际在北京 17:00 / 05:00 触发；
//   - 余额趋势按 UTC 分组，“今天获得”把北京时间早上 8 点前算进前一天；
//   - 用量按天文件、daily 分组同样偏移 8 小时。
//
// 用户在北京，且所有上游（trae / minimax / deveco）重置时间都是北京时间。
// 所以这里固定用 Asia/Shanghai，不再依赖进程 Local。
var (
	locMu  sync.RWMutex
	appLoc = mustLoadShanghai()
)

func mustLoadShanghai() *time.Location {
	if l, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return l
	}
	// 没有 tzdata（CGO_ENABLED=0 且无 /usr/share/zoneinfo）时的兜底：
	// 固定 +08:00。中国自 1991 年后无夏令时，固定偏移与 Asia/Shanghai 等价。
	return time.FixedZone("CST", 8*3600)
}

// AppLoc 返回统一时区（默认 Asia/Shanghai，可用 TZ 覆盖）。
func AppLoc() *time.Location {
	locMu.RLock()
	defer locMu.RUnlock()
	return appLoc
}

// SetAppLoc 覆盖时区（测试 / 特殊部署用）。空 = 回默认。
func SetAppLoc(name string) {
	locMu.Lock()
	defer locMu.Unlock()
	if name == "" {
		appLoc = mustLoadShanghai()
		return
	}
	if l, err := time.LoadLocation(name); err == nil {
		appLoc = l
		return
	}
	appLoc = mustLoadShanghai()
}

// InitTimezone 在进程启动最早处调：按 TZ 环境变量设统一时区，
// 同时把进程 time.Local 也设成同一个 —— 让所有直接 use time.Local 的
// 旧代码（面板/日志）自动对齐，不必逐处改。
func InitTimezone() {
	name := os.Getenv("TZ")
	SetAppLoc(name)
	time.Local = AppLoc()
}
