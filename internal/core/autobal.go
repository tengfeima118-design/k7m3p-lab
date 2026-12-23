package core

import (
	"context"
	"fmt"
	"os"
	"sort"
	"time"
)

// 余额自动刷新 + 每天净获得积分。
//
// 口径照 workbuddy2api 的「日粒度流量」（app.js renderDailyTable）：
//   - 把相邻两次余额采样做差：delta = 后 - 前；
//   - gained = max(0, delta)、consumed = max(0, -delta)、change = delta；
//   - 按本地日（YYYY-MM-DD）汇总；今日标 full=false（采样中）。
// 净获得 > 0 = 当天确实进账（可用来判签到是否成功）。

type DailyFlow struct {
	Day      string  `json:"day"`
	Agent    string  `json:"agent"`
	Gained   float64 `json:"gained"`
	Consumed float64 `json:"consumed"`
	Change   float64 `json:"change"`
	N        int     `json:"n"`
	Full     bool    `json:"full"`
}

// RefreshBalances 四家各查一次余额，落快照（面板定时调）。
func RefreshBalances(reg *Registry) map[string]any {
	return RefreshBalancesWithContext(context.Background(), reg)
}

// RefreshBalancesWithContext 同 RefreshBalances，但由调用方控制超时。
// 签到成功后用它立刻把到账值写成新的采样基线（见 RunCheckinNow）。
func RefreshBalancesWithContext(ctx context.Context, reg *Registry) map[string]any {
	out := map[string]any{}
	for _, a := range reg.All() {
		q := a.Quota()
		if q == nil {
			continue
		}
		sub, cancel := context.WithTimeout(ctx, 45*time.Second)
		b, err := q.Balance(sub)
		cancel()
		if err != nil {
			out[a.ID] = map[string]any{"ok": false, "error": err.Error()}
			continue
		}
		latestMu.Lock()
		bc := b
		latestQuota[a.ID] = &bc
		latestMu.Unlock()
		AppendBalance(a.ID, b)
		out[a.ID] = map[string]any{"ok": true, "available": b.Available, "unit": b.Unit}
	}
	okN := 0
	for _, v := range out {
		if m, ok := v.(map[string]any); ok {
			if okv, _ := m["ok"].(bool); okv {
				okN++
			}
		}
	}
	Logf("info", "", fmt.Sprintf("余额刷新：%d/4 家成功", okN))
	return out
}

// StartBalanceAutoRefresh 后台定时余额刷新（间隔 interval）。
func StartBalanceAutoRefresh(reg *Registry, interval time.Duration) {
	if interval <= 0 {
		interval = 30 * time.Minute
	}
	go func() {
		for {
			time.Sleep(interval)
			RefreshBalances(reg)
		}
	}()
}

// DailyFlows 把 balance.jsonl 快照折成每日流量（按 agent 分开，按日期倒序）。
func DailyFlows(days int) []DailyFlow {
	pts := BalanceHistory(days)
	// agent → 时间升序
	byAgent := map[string][]BalancePoint{}
	for _, p := range pts {
		byAgent[p.Agent] = append(byAgent[p.Agent], p)
	}
	for k := range byAgent {
		sort.Slice(byAgent[k], func(i, j int) bool { return byAgent[k][i].At.Before(byAgent[k][j].At) })
	}
	today := time.Now().In(AppLoc()).Format("2006-01-02")
	var out []DailyFlow
	for agent, list := range byAgent {
		dayMap := map[string]*DailyFlow{}
		for i := 1; i < len(list); i++ {
			d := list[i].Available - list[i-1].Available
			if list[i-1].Agent != list[i].Agent {
				continue
			}
			day := list[i].At.In(AppLoc()).Format("2006-01-02")
			f := dayMap[day]
			if f == nil {
				f = &DailyFlow{Day: day, Agent: agent, Full: day != today}
				dayMap[day] = f
			}
			if d > 0 {
				f.Gained += d
			} else {
				f.Consumed += -d
			}
			f.Change += d
			f.N++
		}
		for _, f := range dayMap {
			out = append(out, *f)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Day != out[j].Day {
			return out[i].Day > out[j].Day
		}
		return out[i].Agent < out[j].Agent
	})
	return out
}

// 每日快照数（给终端/面板看采样是否正常）。
func BalancePointCount() int {
	b, err := os.ReadFile(balanceHistFile())
	if err != nil {
		return 0
	}
	return len(splitLines(b))
}
