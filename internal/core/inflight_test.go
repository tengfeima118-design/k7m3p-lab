package core

import (
	"fmt"
	"testing"
	"time"
)

// TestInFlightLimit 按官方 RPM 设的并发上限生效。
func TestInFlightLimit(t *testing.T) {
	InFlight.SetLimit("testagent", 1)
	defer InFlight.SetLimit("testagent", 0)

	if !InFlight.Acquire("testagent") {
		t.Fatal("首次 acquire 应成功")
	}
	if InFlight.Acquire("testagent") {
		t.Fatal("已达上限 1 时第二次 acquire 应失败")
	}
	InFlight.Release("testagent")
	if !InFlight.Acquire("testagent") {
		t.Fatal("释放后应可再 acquire")
	}
	InFlight.Release("testagent")
}

// TestInFlightDefaultsMatchOfficialRPM 默认并发值来自官方 RPM 口径。
func TestInFlightDefaultsMatchOfficialRPM(t *testing.T) {
	if got := InFlight.Limit("minimax"); got != 1 {
		t.Errorf("minimax 默认并发 = %d，期望 1（免费 20 RPM → 保守 1）", got)
	}
	if got := InFlight.Limit("deveco"); got != 2 {
		t.Errorf("deveco 默认并发 = %d，期望 2（50 RPM → 保守 2）", got)
	}
	// trae/workbuddy 官方没给 RPM → 不设硬限（靠错误码冷却）
	if got := InFlight.Limit("trae"); got != 0 {
		t.Errorf("trae 官方未公开 RPM，不应设并发上限，得到 %d", got)
	}
}

// TestInFlightSnapshot 诊断快照。
func TestInFlightSnapshot(t *testing.T) {
	s := InFlight.Snapshot()
	if _, ok := s["minimax"]; !ok {
		t.Errorf("snapshot 应含 minimax：%v", s)
	}
}

// TestLimitsFind 前置冷却检查依赖 Find。
func TestLimitsFind(t *testing.T) {
	Limits.NoteError("findtest", "m1", fmt.Errorf(`{"code":4007,"message":"请求限流，请稍后重试"}`))
	if cd := Limits.Find("findtest", "m1"); cd == nil {
		t.Fatal("Find 应返回冷却记录")
	} else if cd.Kind != "rate_limit" {
		t.Errorf("kind = %q", cd.Kind)
	}
	if cd := Limits.Find("findtest", "other-model"); cd != nil {
		t.Error("别的模型不应命中同一条冷却")
	}
}

// TestLimitsFindAfterExpire 冷却过期后 Find 返回 nil。
func TestLimitsFindAfterExpire(t *testing.T) {
	Limits.mu.Lock()
	if _, ok := Limits.m["expiretest"]; !ok {
		Limits.m["expiretest"] = map[string]*Cooldown{}
	}
	Limits.m["expiretest"]["m"] = &Cooldown{
		Agent: "expiretest", Model: "m", Kind: "rate_limit",
		Until: time.Now().Add(-time.Second),
	}
	Limits.mu.Unlock()
	if cd := Limits.Find("expiretest", "m"); cd != nil {
		t.Errorf("过期后 Find 应为 nil，得到 %+v", cd)
	}
}
