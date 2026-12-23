package core

import (
	"errors"
	"os"
	"testing"
	"time"
)

func TestUsageDayRoundTrip(t *testing.T) {
	d := t.TempDir()
	SetStatsDir(d)
	t.Cleanup(func() { SetStatsDir("data/stats") })
	recordUsageToDisk("trae", "v1_chat", Usage{PromptTokens: 7, CompletionTokens: 3}, nil, time.Now())
	m := UsageDay("")
	st := m["trae"]
	if st == nil || st.Requests != 1 || st.OK != 1 || st.PromptTokens != 7 {
		t.Fatalf("usage day = %+v", st)
	}
	days := UsageDays()
	if len(days) != 1 || days[0] != time.Now().In(AppLoc()).Format("2006-01-02") {
		t.Fatalf("days=%v", days)
	}
	// 重启后再读（清掉内存不影响，因为每次从盘读）
	if m2 := UsageDay(days[0]); m2["trae"] == nil || m2["trae"].Requests != 1 {
		t.Fatalf("reload = %+v", m2)
	}
	if _, err := os.Stat(d + "/usage-" + days[0] + ".json"); err != nil {
		t.Fatalf("file gone: %v", err)
	}
}

func TestBalanceHistory(t *testing.T) {
	d := t.TempDir()
	SetStatsDir(d)
	t.Cleanup(func() { SetStatsDir("data/stats") })
	AppendBalance("workbuddy", Balance{Available: 12.5, Used: 3, Unit: "credit"})
	pts := BalanceHistory(30)
	if len(pts) != 1 || pts[0].Available != 12.5 || pts[0].Agent != "workbuddy" {
		t.Fatalf("points=%+v", pts)
	}
	if len(BalanceHistory(0)) != 1 {
		t.Fatalf("default days")
	}
}

func TestStatsRecordPersistsError(t *testing.T) {
	d := t.TempDir()
	SetStatsDir(d)
	t.Cleanup(func() { SetStatsDir("data/stats") })
	Stats.Record("minimax", "relay", Usage{}, errors.New("boom"))
	st := UsageDay("")["minimax"]
	if st == nil || st.Errors != 1 || st.LastError != "boom" {
		t.Fatalf("st=%+v", st)
	}
}
