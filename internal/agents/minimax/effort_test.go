package minimax

import "testing"

// TestParseModelsEfforts 锁住思考档位解析。
//
// fixture 取自上游原样（agent.minimax.cn/mavis/api/v1/models，2026-12-23）：
// M4 / M3.1-Flash / DeepSeek-Flash 有 effort_options + default_effort，
// M3 只有 thinking_config.mode=switchable、没有 effort_options。
func TestParseModelsEfforts(t *testing.T) {
	raw := []byte(`{"providers":[{"providerId":"minimax","config":{"models":{
		"MiniMax-M4":{"name":"M4","reasoning":true,"effort_options":["low","medium","high","xhigh","max","default"],"default_effort":"default","thinking_config":{"mode":"forced_on"}},
		"MiniMax-M3":{"name":"M3","reasoning":true,"thinking_config":{"mode":"switchable","default_value":"true"}},
		"MiniMax-M3.1-Flash":{"name":"M3.1-Flash","reasoning":true,"effort_options":["default","low","medium","high","xhigh","max"],"default_effort":"default","thinking_config":{"mode":"forced_on"}}
	}}}}]}`)
	ms := parseModels(raw)
	if len(ms) != 3 {
		t.Fatalf("模型数 = %d，期望 3", len(ms))
	}
	byID := map[string]Model{}
	for _, m := range ms {
		byID[m.ID] = m
	}
	m4 := byID["MiniMax-M4"]
	if len(m4.Efforts) != 6 || m4.DefaultEffort != "default" || m4.ThinkingMode != "forced_on" {
		t.Errorf("M4 档位解析错: %+v", m4)
	}
	m3 := byID["MiniMax-M3"]
	if len(m3.Efforts) != 0 || m3.ThinkingMode != "switchable" || !m3.Reasoning {
		t.Errorf("M3 应无档位但可开关: %+v", m3)
	}
	m31 := byID["MiniMax-M3.1-Flash"]
	if len(m31.Efforts) != 6 {
		t.Errorf("M3.1 档位数 = %d，期望 6", len(m31.Efforts))
	}
}
