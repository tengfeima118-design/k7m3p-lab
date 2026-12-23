package deveco

import (
	"testing"

	"k7m3p/internal/core"
)

// TestApplyThinking 锁住 deveco 思考档位解析。
//
// fixture 取自上游原样（/codeGenie/modelConfig，2026-12-23）：
// DeepSeek 是 thinking_mode=on + reasoning_effort（转义 JSON 字符串）；
// Qwen 只有 thinking_mode=configurable，没有档位。
func TestApplyThinking(t *testing.T) {
	var ds core.ModelInfo
	ok := applyThinking(&ds, "on", `{"level":["low","high","max"],"default":"high"}`)
	if !ok || !ds.Thinking {
		t.Fatalf("DeepSeek 应支持思考: %+v", ds)
	}
	if len(ds.Efforts) != 3 || ds.Efforts[0] != "low" || ds.DefaultEffort != "high" {
		t.Errorf("DeepSeek 档位解析错: %+v", ds)
	}

	var qw core.ModelInfo
	ok2 := applyThinking(&qw, "configurable", "")
	if !ok2 || !qw.Thinking {
		t.Errorf("Qwen 应支持思考（可开关）: %+v", qw)
	}
	if len(qw.Efforts) != 0 {
		t.Errorf("Qwen 不应编造档位: %+v", qw)
	}

	var none core.ModelInfo
	if applyThinking(&none, "", "") || none.Thinking {
		t.Errorf("无 thinking_mode 不应标支持: %+v", none)
	}
}
