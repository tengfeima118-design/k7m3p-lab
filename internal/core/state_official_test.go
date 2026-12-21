package core

import (
	"errors"
	"testing"
	"time"
)

// TestNoteError4011IsQuotaDaily 4011 是官方「AI 问答今日用量已达上限」，
// 不是限流 → 必须归为 quota_daily，冷却到次日 00:00，而不是 rate_limit 的 2 分钟。
func TestNoteError4011IsQuotaDaily(t *testing.T) {
	err := errors.New(`traectl: 上游 sse:error HTTP 200: {"code":4011,"message":"We're sorry, your requests have exceeded the rate limit..."}`)
	Limits.NoteError("trae-4011", "m", err)
	var got *Cooldown
	for _, c := range Limits.List("trae-4011") {
		if c.Model == "m" {
			cc := c
			got = &cc
		}
	}
	if got == nil {
		t.Fatal("4011 应记一条冷却")
	}
	if got.Kind != "quota_daily" {
		t.Fatalf("4011 kind = %q，期望 quota_daily（官方：今日用量已达上限）", got.Kind)
	}
	// 冷却必须到次日 00:00 附近（至少 > 1 小时）
	if d := time.Until(got.Until); d < time.Hour {
		t.Fatalf("quota_daily 冷却过短: %v", d)
	}
}

// TestNoteError4007IsRateLimit 4007 是官方真限流。
func TestNoteError4007IsRateLimit(t *testing.T) {
	Limits.NoteError("trae-4007", "m", errors.New(`upstream {"code":4007,"message":"请求限流，请稍后重试"}`))
	ls := Limits.List("trae-4007")
	if len(ls) == 0 || ls[0].Kind != "rate_limit" {
		t.Fatalf("4007 应判 rate_limit，得到 %+v", ls)
	}
}

// TestNoteError4015IsRisk 4015 风险号 → risk（长冷却、不立即重试）。
func TestNoteError4015IsRisk(t *testing.T) {
	Limits.NoteError("trae-4015", "m", errors.New(`{"code":4015,"message":"risk account"}`))
	ls := Limits.List("trae-4015")
	if len(ls) == 0 || ls[0].Kind != "risk" {
		t.Fatalf("4015 应判 risk，得到 %+v", ls)
	}
	if d := time.Until(ls[0].Until); d < 5*time.Minute {
		t.Fatalf("risk 冷却应至少 5 分钟，得到 %v", d)
	}
}

// TestNoteError4050QueueTimeout 4050-4052 排队超时 → 短退避。
func TestNoteError4050QueueTimeout(t *testing.T) {
	Limits.NoteError("trae-4050", "m", errors.New(`{"code":4051,"message":"请求超时，请稍后重试"}`))
	ls := Limits.List("trae-4050")
	if len(ls) == 0 || ls[0].Kind != "queue_timeout" {
		t.Fatalf("4051 应判 queue_timeout，得到 %+v", ls)
	}
}

// TestHasCodeBoundaries hasCode 防止“40110”被当 4011。
func TestHasCodeBoundaries(t *testing.T) {
	if !hasCode(`{"code":4011,"message":"x"}`, "4011") {
		t.Error(`4011 应命中`)
	}
	if hasCode("code 40110", "4011") {
		t.Error("40110 不应命中 4011")
	}
	if hasCode("x4011", "4011") != true {
		t.Error("x4011 前置非数字 → 按定义应命中")
	}
}
