package traectl

import (
	"encoding/json"
	"os"
	"testing"
)

// fixture 取自 shuishuipingan/trae2api-hub 的 trae_catalog_cn.json（真实客户端
// 目录快照），整成 remote/v1/models 的响应形状：
//
//	{"code":0,"data":{"list":[{"function":"chat_v3","models":[...]}]}}
//
// 这三个模型覆盖了真实数据的代表情况：
//   - kimi-k3           窗口 200000、倍率 1.83、有 features.consumption_rate
//   - Doubao-Seed-Code  窗口 256000、倍率 0.06
//   - code-review-judge 窗口 112000、倍率 null（没有 consumption_rate）
const remoteModelsFixture = "fixture_remote_models.json"

func loadFixture(t *testing.T) []byte {
	t.Helper()
	raw, err := readFixture()
	if err != nil {
		t.Skipf("fixture 缺失（%v），跳过", err)
	}
	return raw
}

func readFixture() ([]byte, error) {
	return os.ReadFile(remoteModelsFixture)
}

// TestParseRemoteModelsRealData 是本次修复的验收点：官方真实目录必须解析出
// 正确的 display_name / context_window / 倍率，而不是 0。
func TestParseRemoteModelsRealData(t *testing.T) {
	raw := loadFixture(t)
	entries, err := parseRemoteModels(raw)
	if err != nil {
		t.Fatalf("parseRemoteModels 失败: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("期望 3 个模型，得到 %d：%+v", len(entries), entries)
	}
	byID := map[string]ModelListEntry{}
	for _, e := range entries {
		byID[e.ID] = e
	}

	cases := []struct {
		id      string
		display string
		ctx     int64
		rate    float64
		hasRate bool
	}{
		{"kimi-k3", "Kimi-K3", 200000, 1.83, true},
		{"Doubao-Seed-Code", "Seed-Code", 256000, 0.06, true},
		{"code-review-judge", "DeepSeek-V3.1-Terminus", 112000, 0, false},
	}
	for _, c := range cases {
		e, ok := byID[c.id]
		if !ok {
			t.Fatalf("缺少模型 %s（实际：%v）", c.id, keysOf(byID))
		}
		if e.Display != c.display {
			t.Errorf("%s display = %q，期望 %q", c.id, e.Display, c.display)
		}
		if e.ContextWindow != c.ctx {
			t.Errorf("%s context_window = %d，期望 %d", c.id, e.ContextWindow, c.ctx)
		}
		if c.hasRate {
			if e.Rate != c.rate {
				t.Errorf("%s rate = %v，期望 %v", c.id, e.Rate, c.rate)
			}
		} else if e.Rate != 0 {
			t.Errorf("%s rate 应为 0（官方无倍率），得到 %v", c.id, e.Rate)
		}
		if !e.Enabled {
			t.Errorf("%s 应 enabled（status=true, selectable=true）", c.id)
		}
	}
}

// TestParseRemoteModelsArrayMax 覆盖 context_window_size.max 是数组的坑：
// 官方 kimi-k3 的 max 是 [1000000]，default 是数字。解析必须优先取 default。
func TestParseRemoteModelsArrayMax(t *testing.T) {
	raw := loadFixture(t)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	entries, err := parseRemoteModels(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.ID == "kimi-k3" && e.ContextWindow != 200000 {
			t.Fatalf("kimi-k3 default 应为 200000，得到 %d", e.ContextWindow)
		}
	}
}

func TestParseRemoteModelsRejectsNonZeroCode(t *testing.T) {
	if _, err := parseRemoteModels([]byte(`{"code":401,"message":"auth"}`)); err == nil {
		t.Fatal("code!=0 应当报错")
	}
}

func TestParseRemoteModelsRejectsEmpty(t *testing.T) {
	if _, err := parseRemoteModels([]byte(`{"code":0,"data":{"list":[]}}`)); err == nil {
		t.Fatal("空 list 应当报错")
	}
}

func keysOf(m map[string]ModelListEntry) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
