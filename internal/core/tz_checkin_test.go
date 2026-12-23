package core

import (
	"testing"
	"time"
)

// TestAppLocDefault 统一时区默认应为 +08:00（北京）。
//
// 为什么锁死这个：Android 壳里进程 Local 是 UTC，签到巡检按小时触发，
// 时区错了就整条巡检跑在错误的钟点上（实测 2026-12-23：checkin_hours=[9,21]
// 实际跑到北京 17:00 / 05:00）。
func TestAppLocDefault(t *testing.T) {
	InitTimezone()
	t.Cleanup(func() { InitTimezone() })
	_, off := time.Now().In(AppLoc()).Zone()
	if off != 8*3600 {
		t.Fatalf("AppLoc 偏移 = %d 秒，期望 28800（+08:00）", off)
	}
}

// TestDayKeyUsesAppLoc dayKey 必须按统一时区切日，不受进程 Local 影响。
func TestDayKeyUsesAppLoc(t *testing.T) {
	InitTimezone()
	t.Cleanup(func() { InitTimezone() })
	// UTC 2026-12-22 20:30 = 北京 2026-12-23 04:30，必须落 12-23。
	ts := time.Date(2026, 12, 22, 20, 30, 0, 0, time.UTC)
	if got := dayKey(ts); got != "2026-12-23" {
		t.Fatalf("dayKey(%v) = %q，期望 2026-12-23（北京时间）", ts, got)
	}
}

// TestDailyFlowsUsesAppLoc 余额趋势按北京日分组：
// UTC 12-22 20:30 的 +50 必须记到 12-23，而不是 12-22。
func TestDailyFlowsUsesAppLoc(t *testing.T) {
	InitTimezone()
	t.Cleanup(func() { InitTimezone() })
	dir := t.TempDir()
	SetStatsDir(dir)

	AppendBalanceAt(BalancePoint{At: time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC), Agent: "traetest", Available: 1700})
	AppendBalanceAt(BalancePoint{At: time.Date(2026, 12, 22, 20, 30, 0, 0, time.UTC), Agent: "traetest", Available: 1750})

	rows := DailyFlows(3)
	found := false
	for _, r := range rows {
		if r.Agent != "traetest" {
			continue
		}
		if r.Day == "2026-12-23" {
			found = true
			if r.Gained != 50 {
				t.Fatalf("12-23 gained = %v，期望 50", r.Gained)
			}
		}
		if r.Day == "2026-12-22" && r.Gained != 0 {
			t.Fatalf("12-22 不应有 gained，实际 %v（按 UTC 分组的旧行为）", r.Gained)
		}
	}
	if !found {
		t.Fatalf("没有 2026-12-23 的 traetest 行: %+v", rows)
	}
}
