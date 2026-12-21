package core

import (
	"testing"
	"time"
)

// TestUsageByModel 按 model 的用量维度必须能落盘并按天取回。
func TestUsageByModel(t *testing.T) {
	dir := t.TempDir()
	oldDir := statsDir
	SetStatsDir(dir)
	defer SetStatsDir(oldDir)

	Stats.RecordModel("agentX", "modelY", "v1_chat", Usage{PromptTokens: 100, CompletionTokens: 20}, nil)
	m := UsageDayModels("")
	key := ModelKey("agentX", "modelY")
	st, ok := m[key]
	if !ok {
		t.Fatalf("按模型用量没落盘（key=%s 不在 %v）", key, keys(m))
	}
	if st.Requests != 1 || st.PromptTokens != 100 || st.CompTokens != 20 {
		t.Fatalf("按模型统计不对: %+v", st)
	}
	// agent 维度也要有
	a := UsageDay("")
	if a["agentX"] == nil || a["agentX"].Requests != 1 {
		t.Fatalf("agent 维度统计缺失: %+v", a)
	}
	// 无 model 时不该产生 "agentX|" 这种 key
	Stats.RecordModel("agentX", "", "checkin", Usage{}, nil)
	for k := range UsageDayModels("") {
		if k == "agentX|" {
			t.Error("空 model 不该记成 agentX|")
		}
	}
}

// TestUsageModelsTotal 多天累计。
func TestUsageModelsTotal(t *testing.T) {
	dir := t.TempDir()
	oldDir := statsDir
	SetStatsDir(dir)
	defer SetStatsDir(oldDir)

	Stats.RecordModel("a", "m", "v1_chat", Usage{PromptTokens: 10}, nil)
	tot := usageModelsTotal(UsageDays())
	if st := tot[ModelKey("a", "m")]; st == nil || st.Requests < 1 {
		t.Fatalf("累计按模型统计缺失: %+v", tot)
	}
	_ = time.Now()
}

func keys(m map[string]*AgentStats) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
