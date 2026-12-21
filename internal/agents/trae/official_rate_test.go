package trae

import "testing"

// TestOfficialRateMatchesDocs 断言官方倍率表与 docs.trae.cn 折扣页一致。
//
// 来源：docs.trae.cn/ide_limited-time-discount-for-builtin-models.md（2026-12-21 拉取）
func TestOfficialRateMatchesDocs(t *testing.T) {
	want := map[string]float64{
		"doubao-seed-2.2-turbo":    0.22,
		"Doubao-Seed-2.1-Turbo":    0.4,
		"Doubao-Seed-Code":         0.12,
		"deepseek-v4.1-flash-1214": 0.12,
		"deepseek-v4.1-flash":      0.12,
		"DeepSeek-V4-Pro-Official": 0.72,
	}
	for id, w := range want {
		got, ok := OfficialRate(id)
		if !ok {
			t.Errorf("%s 官方倍率缺失", id)
			continue
		}
		if got != w {
			t.Errorf("%s 官方倍率 = %v，期望 %v", id, got, w)
		}
	}
	// 官方没公开的模型不得编造
	for _, id := range []string{"glm-5.4", "kimi-k3", "qwen4-max"} {
		if _, ok := OfficialRate(id); ok {
			t.Errorf("%s 官方没公开倍率，不应出现在表里", id)
		}
	}
}

func TestFixDisplayName(t *testing.T) {
	if got := FixDisplayName("step-5-preview", "Step-5"); got != "Step-5-Preview" {
		t.Errorf("step-5-preview 显示名 = %q，期望 Step-5-Preview", got)
	}
	if got := FixDisplayName("kimi-k3", "Kimi-K3"); got != "Kimi-K3" {
		t.Errorf("kimi-k3 不应被改：%q", got)
	}
}
