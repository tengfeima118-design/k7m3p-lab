package core

import (
	"testing"
	"time"
)

func TestDailyFlowsNetGain(t *testing.T) {
	d := t.TempDir()
	SetStatsDir(d)
	t.Cleanup(func() { SetStatsDir("data/stats") })
	// 同一天两次采样：100 → 110（净 +10），再 110 → 95（净 -15）
	day := time.Date(2026, 12, 17, 10, 0, 0, 0, time.Local)
	for i, v := range []float64{100, 110, 95} {
		p := BalancePoint{At: day.Add(time.Duration(i) * time.Hour), Agent: "trae", Available: v, Unit: "credit"}
		AppendBalanceAt(p)
	}
	fs := DailyFlows(30)
	if len(fs) != 1 {
		t.Fatalf("daily=%+v", fs)
	}
	if fs[0].Gained != 10 || fs[0].Consumed != 15 || fs[0].Change != -5 {
		t.Fatalf("flow=%+v", fs[0])
	}
	if fs[0].N != 2 {
		t.Fatalf("N=%d", fs[0].N)
	}
}

func TestDailyFlowsGainMeansCheckinOK(t *testing.T) {
	d := t.TempDir()
	SetStatsDir(d)
	t.Cleanup(func() { SetStatsDir("data/stats") })
	day := time.Date(2026, 12, 18, 9, 0, 0, 0, time.Local)
	AppendBalanceAt(BalancePoint{At: day, Agent: "workbuddy", Available: 50})
	AppendBalanceAt(BalancePoint{At: day.Add(time.Hour), Agent: "workbuddy", Available: 60})
	fs := DailyFlows(30)
	if len(fs) != 1 || fs[0].Gained != 10 {
		t.Fatalf("expected gained 10: %+v", fs)
	}
}
