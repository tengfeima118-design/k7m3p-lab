package minimax

import "testing"

// TestOfficialDescFromDocs 断言描述来自 official docs（非编造）。
func TestOfficialDescFromDocs(t *testing.T) {
	// 官方原文：platform.minimaxi.com/docs/faq/models.md
	if d := OfficialDesc("MiniMax-M4"); d == "" || !contains(d, "2.74T") {
		t.Errorf("MiniMax-M4 描述缺失或内容不对: %q", d)
	}
	if d := OfficialDesc("MiniMax-M4-Highspeed"); d == "" || !contains(d, "2~3 倍") {
		t.Errorf("MiniMax-M4-Highspeed 描述不对: %q", d)
	}
	if d := OfficialDesc("DeepSeek-Flash"); d == "" || !contains(d, "1214") {
		t.Errorf("DeepSeek-Flash 描述不对: %q", d)
	}
	if d := OfficialDesc("不存在的模型"); d != "" {
		t.Errorf("未知模型应返回空串，得到 %q", d)
	}
}

// TestIsOfficialRetired 断言已下线模型识别（M2.7 于 2026-11-18 下线）。
func TestIsOfficialRetired(t *testing.T) {
	for _, id := range []string{"minimax-m2.7", "MiniMax-M2.7", "minimax-m2.5"} {
		if !IsOfficialRetired(id) {
			t.Errorf("%s 应判为已下线", id)
		}
	}
	for _, id := range []string{"MiniMax-M4", "MiniMax-M3", "DeepSeek-Flash"} {
		if IsOfficialRetired(id) {
			t.Errorf("%s 不应判为已下线", id)
		}
	}
}

// TestOfficialCtxNote 官方标称上下文 1M 的备注。
func TestOfficialCtxNote(t *testing.T) {
	// 上游给 400000，官方标称 1M → 备注需带两者
	n := officialCtxNote("MiniMax-M4", 400000)
	if n == "" || !contains(n, "1M") || !contains(n, "400000") {
		t.Errorf("MiniMax-M4 ctx 备注不对: %q", n)
	}
}

// TestOfficialModelOrderCoversMissing 官方 6 个语言模型都在白名单里。
func TestOfficialModelOrderCoversMissing(t *testing.T) {
	need := map[string]bool{
		"MiniMax-M4": true, "MiniMax-M4-Highspeed": true, "MiniMax-Internal-Model": true,
		"MiniMax-M3.1-Flash": true, "MiniMax-M3": true, "DeepSeek-Flash": true,
	}
	got := map[string]bool{}
	for _, id := range officialModelOrder {
		got[id] = true
	}
	for k := range need {
		if !got[k] {
			t.Errorf("官方模型白名单缺 %s", k)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && indexOf(s, sub) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
