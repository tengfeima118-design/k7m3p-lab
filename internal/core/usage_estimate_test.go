package core

import (
	"context"
	"net/http/httptest"
	"testing"
)

// TestEstimateTokens 估算口径：中文 1 字 1 token，ASCII 4 字符 1 token。
func TestEstimateTokens(t *testing.T) {
	// 10 个汉字
	if got := estimateTokens(10, 0); got != 10 {
		t.Errorf("纯中文 10 字 = %d，期望 10", got)
	}
	// 8 个 ASCII 字符 → 2 token
	if got := estimateTokens(8, 8); got != 2 {
		t.Errorf("ASCII 8 字符 = %d，期望 2", got)
	}
	// 混合：4 汉字 + 4 ASCII → 4 + 1 = 5
	if got := estimateTokens(8, 4); got != 5 {
		t.Errorf("混合 = %d，期望 5", got)
	}
}

// noUsageStreamer 模拟上游完全不返回 usage 的流（实测 deveco/minimax/trae 都是这样）。
type noUsageStreamer struct{}

func (noUsageStreamer) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) error {
	for _, s := range []string{"你好", "世界你好"} {
		if err := emit(Chunk{Content: s}); err != nil {
			return err
		}
	}
	return emit(Chunk{FinishReason: "stop"})
}

// TestHandleStreamEstimatesUsageWhenUpstreamSilent 上游不给 usage 时必须自己估，
// 否则用量页恒为 0（用户实测：deveco 余额掉 53M，用量页只有 1.5k）。
func TestHandleStreamEstimatesUsageWhenUpstreamSilent(t *testing.T) {
	rec := httptest.NewRecorder()
	req := ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "帮我写个函数"}}}
	ok, errMsg := handleStream(rec, context.Background(), nil, "m", req, noUsageStreamer{})
	if !ok {
		t.Fatalf("handleStream 失败: %s", errMsg)
	}
	u := LastStreamUsage()
	if u.PromptTokens == 0 {
		t.Errorf("prompt 估算为 0（应为 5 个汉字 ≈ 5）: %+v", u)
	}
	if u.CompletionTokens == 0 {
		t.Errorf("completion 估算为 0（应为 6 个汉字 ≈ 6）: %+v", u)
	}
}
