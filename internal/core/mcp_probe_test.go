package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeAuthRelay 实现 Relayer + Streamer + AuthProvider，用来测 http_probe。
type fakeAuthRelay struct {
	fakeRelay
	auth map[string]string
}

func (f *fakeAuthRelay) DiagAuth(ctx context.Context) (map[string]string, error) {
	return f.auth, nil
}

// TestMCPHttpProbe 用某家的鉴权头打一个假上游，能看到状态码/响应体。
func TestMCPHttpProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok123" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"code":1001}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"path":"` + r.URL.Path + `"}`))
	}))
	defer srv.Close()

	fr := &fakeAuthRelay{auth: map[string]string{
		"base": srv.URL, "Authorization": "Bearer tok123",
	}}
	ag := NewAgent("probetest", "ProbeTest", "probetest:")
	ag.SetRelay(fr)
	reg := NewRegistry()
	reg.Register(ag)
	m := &MCP{reg: reg}

	txt, isErr := m.callTool("http_probe", json.RawMessage(`{"agent":"probetest","path":"/api/remote/v1/models","method":"GET"}`))
	if isErr {
		t.Fatalf("http_probe 不应报错: %s", txt)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(txt), &got); err != nil {
		t.Fatalf("解析失败: %v (%s)", err, txt)
	}
	if got["status"].(float64) != 200 {
		t.Fatalf("status = %v，期望 200；%s", got["status"], txt)
	}
	if !strings.Contains(got["body"].(string), "/api/remote/v1/models") {
		t.Errorf("响应体未带出路径: %v", got["body"])
	}
	// 覆盖鉴权头 → 401 也能看到
	txt2, _ := m.callTool("http_probe", json.RawMessage(`{"agent":"probetest","path":"/x","headers":{"Authorization":"Bearer bad"}}`))
	if !strings.Contains(txt2, `"status":401`) {
		t.Errorf("覆盖鉴权头后应能看到 401: %s", txt2)
	}
}

// toolCallStreamer 发一个标准 tool_calls 流（模拟 minimax 那样能跑长任务的上游）。
type toolCallStreamer struct{ fakeRelay }

func (f *toolCallStreamer) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) error {
	if err := emit(Chunk{ToolCalls: []ToolCallChunk{{Index: 0, ID: "call_1", Type: "function", Name: "run_shell", Args: `{"cmd":"echo hello"}`}}}); err != nil {
		return err
	}
	return emit(Chunk{FinishReason: "tool_calls"})
}

// TestMCPRelayToolTestDetectsToolCalls 能识别「上游返回了 tool_calls」。
func TestMCPRelayToolTestDetectsToolCalls(t *testing.T) {
	ag := NewAgent("tooltest", "ToolTest", "tooltest:")
	ag.SetRelay(&toolCallStreamer{fakeRelay: fakeRelay{models: []ModelInfo{{ID: "m1"}}}})
	reg := NewRegistry()
	reg.Register(ag)
	m := &MCP{reg: reg}

	txt, isErr := m.callTool("relay_tooltest", json.RawMessage(`{"agent":"tooltest","rounds":2}`))
	if isErr {
		t.Fatalf("relay_tooltest 不应报错: %s", txt)
	}
	if !strings.Contains(txt, `"tool_call_chunks":1`) {
		t.Errorf("应识别出 tool_calls: %s", txt)
	}
	if !strings.Contains(txt, `"tool_names":["run_shell"]`) {
		t.Errorf("应带出工具名: %s", txt)
	}
	if !strings.Contains(txt, `"finish_reason":"tool_calls"`) {
		t.Errorf("应带出 finish_reason: %s", txt)
	}
}

// TestMCPRelayToolTestDetectsTextToolCall 上游把 tool_call 写成文本时要标出来。
type textToolStreamer struct{ fakeRelay }

func (f *textToolStreamer) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) error {
	_ = emit(Chunk{Content: "```json\n{\"name\": \"list_files\"}\n```"})
	return emit(Chunk{FinishReason: "stop"})
}

func TestMCPRelayToolTestDetectsTextToolCall(t *testing.T) {
	ag := NewAgent("texttest", "TextTest", "texttest:")
	ag.SetRelay(&textToolStreamer{fakeRelay: fakeRelay{models: []ModelInfo{{ID: "m1"}}}})
	reg := NewRegistry()
	reg.Register(ag)
	m := &MCP{reg: reg}
	txt, _ := m.callTool("relay_tooltest", json.RawMessage(`{"agent":"texttest"}`))
	if !strings.Contains(txt, `"text_tool_call":true`) {
		t.Errorf("应标出 text_tool_call: %s", txt)
	}
}

// TestMCPPanelProbe 能返回模型思考档位统计（用假 relay）。
func TestMCPPanelProbe(t *testing.T) {
	ag := NewAgent("probetest2", "ProbeTest2", "probetest2:")
	ag.SetRelay(&fakeRelay{models: []ModelInfo{
		{ID: "kimi-k3", Thinking: true, Efforts: []string{"light", "high"}, DefaultEffort: "high"},
		{ID: "other"},
	}})
	reg := NewRegistry()
	reg.Register(ag)
	m := &MCP{reg: reg}
	txt, isErr := m.callTool("panel_probe", json.RawMessage(`{}`))
	if isErr {
		t.Fatalf("panel_probe 不应报错: %s", txt)
	}
	if !strings.Contains(txt, `"thinking_models":1`) {
		t.Errorf("应统计出 1 个带思考档位的模型: %s", txt)
	}
}

// TestMCPCheckAll 一次检查全部（至少不报错，且带出各家模型数）。
func TestMCPCheckAll(t *testing.T) {
	ag := NewAgent("checkalltest", "CheckAllTest", "checkalltest:")
	ag.SetRelay(&fakeRelay{models: []ModelInfo{{ID: "m1"}}})
	reg := NewRegistry()
	reg.Register(ag)
	m := &MCP{reg: reg}
	txt, isErr := m.callTool("checkall", json.RawMessage(`{}`))
	if isErr {
		t.Fatalf("checkall 不应报错: %s", txt)
	}
	for _, w := range []string{"\"status\"", "\"panel_probe\"", "\"model_diag\"", "\"logs\""} {
		if !strings.Contains(txt, w) {
			t.Errorf("checkall 缺 %s", w)
		}
	}
}
