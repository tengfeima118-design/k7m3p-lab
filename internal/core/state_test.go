package core

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLimitsNoteErrorRateLimit(t *testing.T) {
	Limits.NoteError("trae", "m1", errors.New("upstream 429 rate limit"))
	ls := Limits.List("trae")
	if len(ls) != 1 {
		t.Fatalf("want 1 cooldown, got %d", len(ls))
	}
	if ls[0].Kind != "rate_limit" {
		t.Fatalf("kind=%s", ls[0].Kind)
	}
}

func TestLimitsNoteErrorResetTime(t *testing.T) {
	// 重置时间取「明天 03:00」——写死日期会在过期后让 List 把条目当过期清掉（静态日期不可靠）。
	future := time.Now().In(softRateResetLoc).AddDate(0, 0, 1)
	msg := "workbuddy 6004 将在 " + future.Format("2006-01-02") + " 03:00:00 重置"
	Limits.NoteError("workbuddy", "m2", errors.New(msg))
	var found bool
	for _, c := range Limits.List("workbuddy") {
		if c.Model == "m2" {
			found = true
			if c.ResetAt.IsZero() || c.ResetAt.Hour() != 3 {
				t.Fatalf("reset_at 解析错: %v", c.ResetAt)
			}
		}
	}
	if !found {
		t.Fatalf("没记录到 m2")
	}
}

func TestLimitsNotRateError(t *testing.T) {
	before := len(Limits.List("minimax"))
	Limits.NoteError("minimax", "m3", errors.New("没有账号（请先登录）"))
	if len(Limits.List("minimax")) != before {
		t.Fatalf("普通错误不应该记冷却")
	}
}

func TestStatsRecord(t *testing.T) {
	Stats.Record("trae", "relay", Usage{PromptTokens: 10, CompletionTokens: 5}, nil)
	Stats.Record("trae", "relay", Usage{}, errors.New("boom"))
	st := Stats.Get("trae")
	if st.Requests != 2 || st.OK != 1 || st.Errors != 1 || st.PromptTokens != 10 {
		t.Fatalf("stats=%+v", st)
	}
	if !strings.Contains(st.LastError, "boom") {
		t.Fatalf("last_error=%q", st.LastError)
	}
}

func TestBearerOK(t *testing.T) {
	cfgMu.Lock()
	cfgData.APIKey = ""
	cfgMu.Unlock()
	r := httptest.NewRequest("GET", "/v1/models", nil)
	if !bearerOK(r) {
		t.Fatalf("空 api_key 应该放行")
	}
	SetAPIKey("secret")
	t.Cleanup(func() { SetAPIKey("") })
	if bearerOK(httptest.NewRequest("GET", "/v1/models", nil)) {
		t.Fatalf("带 api_key 时无头应该拒绝")
	}
	r2 := httptest.NewRequest("GET", "/v1/models", nil)
	r2.Header.Set("Authorization", "Bearer secret")
	if !bearerOK(r2) {
		t.Fatalf("正确 Bearer 应该放行")
	}
}
