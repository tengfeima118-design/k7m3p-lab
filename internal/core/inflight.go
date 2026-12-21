package core

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// in-flight 并发限制（按各家官方 RPM 口径设的保守值）。
//
// 为什么需要：官方对每个账号有速率限制（RPM），超过会被 429/限流。此前 gw7 完全
// 没有并发控制 —— 一个下游客户端并发打过来，同一账号会同时发出 N 个上游请求。
//
// 取值依据（2026-12-21 现场核官方文档）：
//   - minimax：语言模型 免费 20 RPM / 1,000,000 TPM；充值 200 RPM / 10,000,000 TPM
//     （platform.minimaxi.com/docs/guides/rate-limits.md）
//   - deveco：官方文档「单账号默认每分钟 50 次请求」（未公布 token）
//   - trae / workbuddy：官方未公开 RPM（错误码 3004/4007 是限流、4011 是日额度）
//     → 不设 RPM 硬限，靠错误码冷却
//
// 并发上限按「RPM / 60 * 保守系数」取整数，再给 1 的保底：
//
//	minimax 免费 20 RPM → 20/60≈0.33 → 1（算 1 并发；充值 200 RPM → 3）
//	deveco 50 RPM → 50/60≈0.83 → 1（给 2 更实际，避免串行慢）
//
// 「保守系数」= 0.5：宁可少打也不要撞限流。
type inflightTable struct {
	mu     sync.Mutex
	limits map[string]int // agent → 并发上限（0 = 不限）
	cur    map[string]int // agent → 当前在途
}

var InFlight = &inflightTable{limits: map[string]int{}, cur: map[string]int{}}

func init() {
	// 默认值（可由 config 覆盖）：
	// minimax 免费 20 RPM → 1 并发；deveco 50 RPM → 2 并发；trae/workbuddy 不设
	InFlight.limits = map[string]int{
		"minimax": 1,
		"deveco":  2,
	}
}

// SetLimit 设置某 agent 的并发上限（0 = 不限）。
func (t *inflightTable) SetLimit(agent string, n int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if n <= 0 {
		delete(t.limits, agent)
		return
	}
	t.limits[agent] = n
}

// Limit 返回某 agent 的并发上限（0 = 不限）。
func (t *inflightTable) Limit(agent string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.limits[agent]
}

// Acquire 尝试占一个并发名额。失败（已达上限）返回 false。
func (t *inflightTable) Acquire(agent string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	lim := t.limits[agent]
	if lim <= 0 {
		t.cur[agent]++
		return true
	}
	if t.cur[agent] >= lim {
		return false
	}
	t.cur[agent]++
	return true
}

// Release 释放一个并发名额。
func (t *inflightTable) Release(agent string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cur[agent] > 0 {
		t.cur[agent]--
	}
}

// InFlightNow 当前在途数（诊断用）。
func (t *inflightTable) InFlightNow(agent string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cur[agent]
}

// Snapshot 回来给诊断用的一次性快照。
func (t *inflightTable) Snapshot() map[string]map[string]int {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[string]map[string]int{}
	for a, lim := range t.limits {
		out[a] = map[string]int{"limit": lim, "now": t.cur[a]}
	}
	for a, n := range t.cur {
		if _, ok := out[a]; !ok && n > 0 {
			out[a] = map[string]int{"limit": 0, "now": n}
		}
	}
	return out
}

// inflightMaxWait 是 AcquireWait 默认等待上限（测试可改小）。
var inflightMaxWait = 20 * time.Second

// inflightWait 排队等待并发名额（最多等 maxWait，间隔 50ms）。返回是否拿到。
func (t *inflightTable) AcquireWait(agent string, maxWait time.Duration) bool {
	if t.Acquire(agent) {
		return true
	}
	deadline := time.Now().Add(maxWait)
	for time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		if t.Acquire(agent) {
			return true
		}
	}
	return false
}

// writeBusy 返回 429 给客户端（本地并发上限，不是上游限流）。
func writeBusy(w http.ResponseWriter, agent string) {
	writeOpenAIError(w, http.StatusTooManyRequests,
		agent+" 本地并发已满（按官方 RPM 设的保守上限 "+
			strings.TrimSpace(itoa(InFlight.Limit(agent)))+"），请稍后重试")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
