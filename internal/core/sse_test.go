package core

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeStreamer struct{ chunks []Chunk }

func (f *fakeStreamer) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) error {
	for _, c := range f.chunks {
		if err := emit(c); err != nil {
			return err
		}
	}
	return nil
}

// SSE 输出格式：Content-Type、data: chunk 行、role 首块、finish_reason、[DONE]。
func TestHandleStreamFormat(t *testing.T) {
	rec := httptest.NewRecorder()
	fs := &fakeStreamer{chunks: []Chunk{
		{Content: "Hel"},
		{Content: "lo"},
		{FinishReason: "stop", Usage: &Usage{PromptTokens: 5, CompletionTokens: 2}},
	}}
	ok, errMsg := handleStream(rec, context.Background(), nil, "m", ChatRequest{Model: "deveco:x"}, fs)
	if !ok {
		t.Fatalf("handleStream failed: %s", errMsg)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Errorf("Content-Type = %q, want text/event-stream", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "data: [DONE]") {
		t.Errorf("missing [DONE]: %q", body)
	}
	// 第一块应该是 role=assistant
	if !strings.Contains(body, `"role":"assistant"`) {
		t.Errorf("missing role chunk: %q", body[:min(len(body), 200)])
	}
	// 解析所有 data 行，确认 content 增量拼出 Hello
	var content strings.Builder
	sawFinish := false
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		d := strings.TrimPrefix(line, "data: ")
		if d == "[DONE]" {
			continue
		}
		var chunk struct {
			Object  string `json:"object"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(d), &chunk); err != nil {
			t.Fatalf("bad chunk json: %v (%q)", err, d)
		}
		if chunk.Object != "chat.completion.chunk" {
			t.Errorf("object = %q", chunk.Object)
		}
		for _, c := range chunk.Choices {
			content.WriteString(c.Delta.Content)
			if c.FinishReason != nil && *c.FinishReason != "" {
				sawFinish = true
			}
		}
	}
	if content.String() != "Hello" {
		t.Errorf("content = %q, want Hello", content.String())
	}
	if !sawFinish {
		t.Errorf("no finish_reason in stream")
	}
}

// 流式请求在 start 之前出错也要有响应（不能空 200）。
func TestHandleStreamErrorBeforeStart(t *testing.T) {
	rec := httptest.NewRecorder()
	errStreamer := errStreamer{}
	ok, _ := handleStream(rec, context.Background(), nil, "m", ChatRequest{Model: "deveco:x"}, errStreamer)
	if ok {
		t.Fatal("want failure")
	}
	if rec.Code != 200 { // start() 已经写了 200；错误走 SSE error 事件
		t.Logf("code=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"error"`) {
		t.Errorf("want error event in stream: %q", body)
	}
}

type errStreamer struct{}

func (errStreamer) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) error {
	return errTest
}

var errTest = &testErr{}

type testErr struct{}

func (e *testErr) Error() string { return "test stream error" }

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
