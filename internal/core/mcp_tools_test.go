package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// fakeRelay 实现 Relayer / Streamer / ModelDiagProvider 三个接口，
// 用来验证 MCP 的新工具（models / model_diag / relay_test）。
type fakeRelay struct {
	models    []ModelInfo
	modelsErr error
	diag      any
	diagErr   error
	chatErr   error
	streamErr error
	lastReq   ChatRequest
}

func (f *fakeRelay) Models(ctx context.Context) ([]ModelInfo, error) {
	if f.modelsErr != nil {
		return nil, f.modelsErr
	}
	return f.models, nil
}

func (f *fakeRelay) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	f.lastReq = req
	if f.chatErr != nil {
		return ChatResponse{}, f.chatErr
	}
	return ChatResponse{ID: "x", Model: req.Model, Content: "hello from fake",
		Usage: Usage{PromptTokens: 3, CompletionTokens: 4}}, nil
}

func (f *fakeRelay) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) error {
	f.lastReq = req
	if f.streamErr != nil {
		return f.streamErr
	}
	for _, c := range []Chunk{{Content: "Hel"}, {Content: "lo"},
		{FinishReason: "stop", Usage: &Usage{PromptTokens: 1, CompletionTokens: 2}}} {
		if err := emit(c); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeRelay) ModelDiag(ctx context.Context) (any, error) {
	if f.diagErr != nil {
		return nil, f.diagErr
	}
	return f.diag, nil
}

func newMCPWithFake(fr *fakeRelay) (*MCP, *Registry) {
	ag := NewAgent("traetest", "TraeTest", "traetest:")
	ag.SetRelay(fr)
	reg := NewRegistry()
	reg.Register(ag)
	return &MCP{reg: reg}, reg
}

func TestMCPModelsTool(t *testing.T) {
	fr := &fakeRelay{models: []ModelInfo{
		{ID: "kimi-k3", Name: "Kimi-K3", ContextWindow: 200000, Rate: 1.83},
		{ID: "glm-5.3", Name: "GLM-5.3", ContextWindow: 116000, Rate: 0.78,
			InputPrice: 1.5, OutputPrice: 3},
	}}
	m, _ := newMCPWithFake(fr)
	txt, isErr := m.callTool("models", json.RawMessage(`{}`))
	if isErr {
		t.Fatalf("models 不应报错: %s", txt)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(txt), &got); err != nil {
		t.Fatalf("解析返回失败: %v", err)
	}
	if got["count"].(float64) != 2 {
		t.Fatalf("count = %v，期望 2", got["count"])
	}
	ms := got["models"].([]any)
	first := ms[0].(map[string]any)
	if first["id"] != "kimi-k3" || first["rate"].(float64) != 1.83 {
		t.Errorf("第一个模型不对: %v", first)
	}
	if first["context_window"].(float64) != 200000 {
		t.Errorf("窗口 = %v", first["context_window"])
	}
	second := ms[1].(map[string]any)
	if second["input_price"].(float64) != 1.5 || second["output_price"].(float64) != 3 {
		t.Errorf("价格字段未带出: %v", second)
	}
}

func TestMCPModelsToolFilterAndError(t *testing.T) {
	fr := &fakeRelay{}
	m, _ := newMCPWithFake(fr)
	// 没给模型列表（空）→ count=0 不算错
	txt, _ := m.callTool("models", json.RawMessage(`{"agent":"traetest"}`))
	if !strings.Contains(txt, `"count":0`) {
		t.Errorf("空模型列表应 count=0: %s", txt)
	}
	// 未知 agent → count=0
	txt2, _ := m.callTool("models", json.RawMessage(`{"agent":"nope"}`))
	if !strings.Contains(txt2, `"count":0`) {
		t.Errorf("未知 agent 应 count=0: %s", txt2)
	}
}

func TestMCPModelDiagTool(t *testing.T) {
	fr := &fakeRelay{diag: map[string]any{
		"agent": "trae", "source": "remote/v1/models", "count": 31,
		"legacy_note": "", "last_error": "",
	}}
	m, _ := newMCPWithFake(fr)
	txt, isErr := m.callTool("model_diag", json.RawMessage(`{}`))
	if isErr {
		t.Fatalf("model_diag 不应报错: %s", txt)
	}
	if !strings.Contains(txt, "remote/v1/models") {
		t.Errorf("应带出 source: %s", txt)
	}
}

func TestMCPModelDiagUnsupported(t *testing.T) {
	// 没有 ModelDiag 的 agent → 记 note 不报错
	ag := NewAgent("minimax", "MiniMax", "minimax:")
	ag.SetRelay(&plainRelay{})
	reg := NewRegistry()
	reg.Register(ag)
	m := &MCP{reg: reg}
	txt, isErr := m.callTool("model_diag", json.RawMessage(`{}`))
	if isErr {
		t.Fatalf("不应报错: %s", txt)
	}
	if !strings.Contains(txt, "ModelDiagProvider") {
		t.Errorf("应说明未实现: %s", txt)
	}
}

type plainRelay struct{}

func (p *plainRelay) Models(ctx context.Context) ([]ModelInfo, error) { return nil, nil }
func (p *plainRelay) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	return ChatResponse{}, nil
}

func TestMCPRelayTestStream(t *testing.T) {
	fr := &fakeRelay{models: []ModelInfo{{ID: "kimi-k3"}}}
	m, _ := newMCPWithFake(fr)
	txt, isErr := m.callTool("relay_test", json.RawMessage(`{"agent":"traetest"}`))
	if isErr {
		t.Fatalf("relay_test 不应报错: %s", txt)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(txt), &got); err != nil {
		t.Fatal(err)
	}
	if got["ok"] != true {
		t.Fatalf("relay_test 应 ok: %s", txt)
	}
	if got["chunks"].(float64) != 3 {
		t.Errorf("chunks = %v，期望 3（含 finish 块）", got["chunks"])
	}
	if got["content_chars"].(float64) != 5 {
		t.Errorf("content_chars = %v，期望 5（Hel+lo）", got["content_chars"])
	}
	// 自动选的 model 应该是第一个模型
	if got["model"] != "kimi-k3" {
		t.Errorf("model = %v，期望 kimi-k3", got["model"])
	}
	if fr.lastReq.Stream != true {
		t.Errorf("stream 默认应为 true")
	}
	if len(fr.lastReq.Messages) != 1 || fr.lastReq.Messages[0].Content != "Hi" {
		t.Errorf("默认 prompt 应为 Hi，得到 %+v", fr.lastReq.Messages)
	}
}

func TestMCPRelayTestNonStream(t *testing.T) {
	fr := &fakeRelay{models: []ModelInfo{{ID: "kimi-k3"}}}
	m, _ := newMCPWithFake(fr)
	txt, _ := m.callTool("relay_test", json.RawMessage(`{"agent":"traetest","stream":false,"prompt":"ping"}`))
	var got map[string]any
	if err := json.Unmarshal([]byte(txt), &got); err != nil {
		t.Fatal(err)
	}
	if got["ok"] != true {
		t.Fatalf("非流式应 ok: %s", txt)
	}
	if got["content_chars"].(float64) != float64(len("hello from fake")) {
		t.Errorf("content_chars = %v", got["content_chars"])
	}
	if got["prompt_tokens"].(float64) != 3 || got["completion_tokens"].(float64) != 4 {
		t.Errorf("usage 未带出: %v / %v", got["prompt_tokens"], got["completion_tokens"])
	}
}

func TestMCPRelayTestErrors(t *testing.T) {
	// 未知 agent
	fr := &fakeRelay{models: []ModelInfo{{ID: "m"}}}
	m, _ := newMCPWithFake(fr)
	txt, _ := m.callTool("relay_test", json.RawMessage(`{"agent":"zzz"}`))
	if !strings.Contains(txt, "unknown agent") {
		t.Errorf("应有 unknown agent: %s", txt)
	}
	// 流内报错 → ok=false 且带 error
	fr2 := &fakeRelay{models: []ModelInfo{{ID: "m"}}, streamErr: errString("boom")}
	m2, _ := newMCPWithFake(fr2)
	txt2, _ := m2.callTool("relay_test", json.RawMessage(`{"agent":"traetest"}`))
	var got map[string]any
	_ = json.Unmarshal([]byte(txt2), &got)
	if got["ok"] != false {
		t.Errorf("流内报错应 ok=false: %s", txt2)
	}
	if !strings.Contains(txt2, "boom") {
		t.Errorf("应带出错误信息: %s", txt2)
	}
}

// TestMCPRelayTestRecordsCooldown relay_test 失败要记冷却（与 /v1 同口径）。
func TestMCPRelayTestRecordsCooldown(t *testing.T) {
	fr := &fakeRelay{models: []ModelInfo{{ID: "m4011"}},
		streamErr: errString(`{"code":4011,"message":"今日用量已达上限"}`)}
	ag := NewAgent("traecool", "TC", "traecool:")
	ag.SetRelay(fr)
	reg := NewRegistry()
	reg.Register(ag)
	m := &MCP{reg: reg}
	txt, _ := m.callTool("relay_test", json.RawMessage(`{"agent":"traecool"}`))
	if !strings.Contains(txt, "4011") {
		t.Fatalf("应带出真实错误: %s", txt)
	}
	if cd := Limits.Find("traecool", "m4011"); cd == nil {
		t.Fatal("relay_test 失败后应记冷却（与 /v1 同口径）")
	} else if cd.Kind != "quota_daily" {
		t.Errorf("4011 冷却 kind = %q，期望 quota_daily", cd.Kind)
	}
	// 第二次调用应被冷却闸门直接拦住（不再打上游）
	txt2, _ := m.callTool("relay_test", json.RawMessage(`{"agent":"traecool","model":"m4011"}`))
	if !strings.Contains(txt2, "冷却中") {
		t.Errorf("第二次应被冷却拦下: %s", txt2)
	}
}

// TestMCPRelayTestRespectsInFlight relay_test 也要受本地并发上限约束。
func TestMCPRelayTestRespectsInFlight(t *testing.T) {
	old := inflightMaxWait
	inflightMaxWait = 100 * time.Millisecond
	defer func() { inflightMaxWait = old }()

	InFlight.SetLimit("tin", 1)
	defer InFlight.SetLimit("tin", 0)
	if !InFlight.Acquire("tin") {
		t.Fatal("预占并发应成功")
	}
	defer InFlight.Release("tin")
	ag := NewAgent("tin", "T", "tin:")
	ag.SetRelay(&fakeRelay{models: []ModelInfo{{ID: "m"}}})
	reg := NewRegistry()
	reg.Register(ag)
	m := &MCP{reg: reg}
	txt, _ := m.callTool("relay_test", json.RawMessage(`{"agent":"tin","model":"m"}`))
	if !strings.Contains(txt, "并发已满") {
		t.Errorf("并发满时 relay_test 应提示并发已满: %s", txt)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// TestMCPRelayTestRecordsUsage relay_test 要把用量记进统计（按模型维度）。
func TestMCPRelayTestRecordsUsage(t *testing.T) {
	dir := t.TempDir()
	oldDir := statsDir
	SetStatsDir(dir)
	defer SetStatsDir(oldDir)

	fr := &fakeRelay{models: []ModelInfo{{ID: "muse"}}}
	m, _ := newMCPWithFake(fr)
	_, _ = m.callTool("relay_test", json.RawMessage(`{"agent":"traetest"}`))
	if st := UsageDayModels("")[ModelKey("traetest", "muse")]; st == nil || st.Requests < 1 {
		t.Fatalf("relay_test 应记按模型用量，得到 %+v", UsageDayModels(""))
	}
}
