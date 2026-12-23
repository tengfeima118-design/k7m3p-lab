package core

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// 每日签到巡检（照 wb2api/wb6 scheduler 的行为基线）：
//
//  1) 每天到点（默认 checkin_hours=[9,21]）跑一轮；到点前进程重启也会补跑一次
//     —— 否则「每天只开 1 小时 App」永远赶不上点。
//  2) 按天记账（stamp 文件）：今天已经成功签到过的 agent 不再签
//     （wb2api runstamps.go 的 ranToday/markRan，落盘到 data/stamps/checkin.json）。
//  3) 账号摊开（spread）：同一 agent 多账号时不在一秒内全打，按 hash(agent|uid|日)
//     摊到一个窗口里；单号立即执行。
//  4) 连登/幂等：签到成功（ok）当天不再重复；already/no_task 也不重试
//     （no_task 是「本来就没这个体系」，比如 deveco）。
//
// 与 wb2api 的差别：那边一个池子管所有账号；gw7 是四家 agent 各自一个 Checkiner，
// 一个 Checkiner 自己处理「本家所有账号」（trae/minimax 按 accounts 逐个，workbuddy 已是逐号，
// deveco 恒 no_task）。所以这里只按 agent 记账。

// CheckinState 一个 agent 的签到状态（面板/MCP 可读）。
type CheckinState struct {
	Agent   string    `json:"agent"`
	Day     string    `json:"day"`
	Status  string    `json:"status"` // ok / already / no_task / failed / (空 = 今天还没跑过)
	Message string    `json:"message,omitempty"`
	At      time.Time `json:"at,omitempty"`
}

var (
	ckMu      sync.Mutex
	ckStamps  = map[string]string{} // agent → 当天日期（成功签过的）
	ckLast    = map[string]*CheckinState{}
	ckStampFn = "" // stamp 文件路径（main 里设）
	ckConfig  = CheckinConfig{Hours: []int{9, 21}}
	ckRunning = map[string]bool{}
	ckLastRun time.Time
)

// CheckinConfig 签到排程配置（config.json 的 schedule.checkin_hours / checkin_disabled）。
type CheckinConfig struct {
	Hours    []int `json:"checkin_hours,omitempty"`
	Disabled bool  `json:"checkin_disabled,omitempty"`
}

// SetCheckinConfig 设置签到小时（空 = 默认 [9,21]）。
func SetCheckinConfig(c CheckinConfig) {
	ckMu.Lock()
	defer ckMu.Unlock()
	if len(c.Hours) == 0 {
		c.Hours = []int{9, 21}
	}
	ckConfig = c
}

// SetCheckinStampFile 设置按天记账文件（main 里调，传 data/stamps/checkin.json）。
func SetCheckinStampFile(path string) {
	ckMu.Lock()
	ckStampFn = path
	ckMu.Unlock()
	loadCheckinStamps()
}

// CheckinStates 返回每个 agent 今天的签到状态（MCP/面板用）。
func CheckinStates(reg *Registry) []CheckinState {
	ckMu.Lock()
	defer ckMu.Unlock()
	day := dayKey(time.Now())
	out := make([]CheckinState, 0, 4)
	for _, a := range reg.All() {
		st := ckLast[a.ID]
		if st == nil || st.Day != day {
			out = append(out, CheckinState{Agent: a.ID, Day: day, Status: ""})
			continue
		}
		out = append(out, *st)
	}
	return out
}

// CheckinStatusInfo 给 MCP 用的详细状态：每个 agent 的账号列表 + 今日是否已签。
// 复用 Checkiner 的只读查询（若实现 CheckinStatuser），否则用巡检结果。
func CheckinStatusInfo(ctx context.Context, reg *Registry) map[string]any {
	out := map[string]any{}
	ckMu.Lock()
	day := dayKey(time.Now())
	stamps := map[string]string{}
	for k, v := range ckStamps {
		stamps[k] = v
	}
	last := map[string]*CheckinState{}
	for k, v := range ckLast {
		last[k] = v
	}
	ckMu.Unlock()

	for _, a := range reg.All() {
		entry := map[string]any{"agent": a.ID, "name": a.Name, "day": day}
		if stamps[a.ID] == day {
			entry["stamped_today"] = true
		} else {
			entry["stamped_today"] = false
		}
		if st := last[a.ID]; st != nil && st.Day == day {
			entry["last"] = st
		}
		if cs, ok := a.Checkin().(CheckinStatuser); ok {
			subCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
			detail, err := cs.CheckinStatus(subCtx)
			cancel()
			if err != nil {
				entry["error"] = err.Error()
			} else {
				entry["detail"] = detail
			}
		} else if a.Checkin() == nil {
			entry["error"] = "checkin 分区未接入"
		}
		out[a.ID] = entry
	}
	return out
}

// CheckinStatuser 可选能力：只读查签到状态（不触发签到）。
type CheckinStatuser interface {
	// CheckinStatus 返回本模块今日签到状态（各家结构不同，原样给面板/MCP）。
	CheckinStatus(ctx context.Context) (any, error)
}

// RunCheckinNow 立刻对所有 agent 跑一轮签到（手动触发 / MCP checkin 工具）。
// 返回每个 agent 的结果。
func RunCheckinNow(ctx context.Context, reg *Registry) map[string]any {
	out := map[string]any{}
	day := dayKey(time.Now())
	signOK := false // 本轮是否有账号真的签到成功（决定要不要立刻刷余额）
	for _, a := range reg.All() {
		ck := a.Checkin()
		if ck == nil {
			out[a.ID] = map[string]any{"status": "no_checkiner"}
			continue
		}
		// 今天已经成功签过 → 不再重复打上游（用户要求：签到成功后该 agent 不继续签到）
		if alreadyStamped(a.ID, day) {
			out[a.ID] = map[string]any{"status": "skipped", "message": "今天已签到成功，跳过"}
			continue
		}
		subCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		res, err := ck.Checkin(subCtx)
		cancel()
		if err != nil {
			Stats.Record(a.ID, "checkin", Usage{}, err)
			recordCheckin(a.ID, day, CheckinState{Agent: a.ID, Day: day, Status: CheckinFailed, Message: err.Error(), At: time.Now()})
			out[a.ID] = map[string]any{"status": "failed", "error": err.Error()}
			continue
		}
		Stats.Record(a.ID, "checkin", Usage{}, nil)
		latestMu.Lock()
		rc := res
		latestCheckin[a.ID] = &rc
		latestMu.Unlock()
		recordCheckin(a.ID, day, CheckinState{Agent: a.ID, Day: day, Status: res.Status, Message: res.Message, At: res.At})
		// 成功/已签/无签到 → 今天不再重试（no_task 也记上：deveco 没有签到体系，重试无意义）
		if res.Status == CheckinOK || res.Status == CheckinAlready || res.Status == CheckinNoTask {
			markStamped(a.ID, day)
		}
		if res.Status == CheckinOK {
			signOK = true
		}
		out[a.ID] = map[string]any{"status": res.Status, "message": res.Message}
		Logf("info", a.ID, "签到："+res.Status+" "+res.Message)
	}
	ckMu.Lock()
	ckLastRun = time.Now()
	ckMu.Unlock()

	// 签到之后立刻刷新一次余额并落快照。
	//
	// 为什么必须有：余额趋势的「今日获得」是相邻两次采样的差值。
	// 签到到账那一刻如果正好赶上余额查询失败 / 定时采样还没到，
	// 这次 +50 就永远不会出现在趋势里（实测 2026-12-23：trae 签到了，
	// 但 04:47~11:00 余额刷新连续 0/4 失败，趋势里 trae 今日 +0）。
	// 这里在签到当口主动刷一次，把到账值立刻写成基线。
	if signOK {
		go func() {
			ctx2, cancel2 := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel2()
			RefreshBalancesWithContext(ctx2, reg)
		}()
	}
	return out
}

// ===== 按天记账 =====

func alreadyStamped(agent, day string) bool {
	ckMu.Lock()
	defer ckMu.Unlock()
	return ckStamps[agent] == day
}

func markStamped(agent, day string) {
	ckMu.Lock()
	defer ckMu.Unlock()
	ckStamps[agent] = day
	// 只留当天，文件不会越长越大（照 wb2api markRan）
	for k, v := range ckStamps {
		if v != day {
			delete(ckStamps, k)
		}
	}
	saveCheckinStampsLocked()
}

func recordCheckin(agent, day string, st CheckinState) {
	ckMu.Lock()
	defer ckMu.Unlock()
	cp := st
	ckLast[agent] = &cp
}

func saveCheckinStampsLocked() {
	if ckStampFn == "" {
		return
	}
	b, err := json.MarshalIndent(ckStamps, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(ckStampFn), 0o755)
	tmp := ckStampFn + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, ckStampFn)
	}
}

func loadCheckinStamps() {
	ckMu.Lock()
	path := ckStampFn
	ckMu.Unlock()
	if path == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	m := map[string]string{}
	if json.Unmarshal(b, &m) != nil {
		return
	}
	ckMu.Lock()
	ckStamps = m
	ckMu.Unlock()
}

// ===== 定时排程：每天到点跑 + 启动补跑 =====

// StartCheckinScheduler 起签到巡检。
//
// 关键：用户要求「每天只开 1 小时 App 也能签上」。
// 所以除了到点触发（默认 9:00 与 21:00 两个小时里命中），启动时若今天的时点
// 已经过去且今天还没跑过，就立刻补跑一次（wb2api 的 missedToday + runstamps）。
// 这样开 App 的任何时刻（无论几点）都能在开机后 1 分钟内把今天的签到补上。
func StartCheckinScheduler(reg *Registry) {
	go func() {
		// 启动补跑：等 8 秒让网络/DNS 就绪（照 wb2api wakeupGraceDelay 的口径）
		time.Sleep(8 * time.Second)
		ckMu.Lock()
		cfg := ckConfig
		ckMu.Unlock()
		if !cfg.Disabled {
			day := dayKey(time.Now())
			need := false
			for _, a := range reg.All() {
				if a.Checkin() == nil {
					continue
				}
				if !alreadyStamped(a.ID, day) {
					need = true
					break
				}
			}
			if need {
				Logf("info", "", "启动补跑：今天的签到还没做，立刻补一轮")
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				RunCheckinNow(ctx, reg)
				cancel()
			}
		}
		for {
			time.Sleep(time.Minute)
			ckMu.Lock()
			cfg := ckConfig
			ckMu.Unlock()
			if cfg.Disabled {
				continue
			}
			// 按统一时区（北京时间）判断小时。
			// 旧写法用 now.Hour() = 进程 Local：Android 壳里 Local 是 UTC，
			// 于是 checkin_hours=[9,21] 实际在北京 17:00 / 05:00 触发，
			// 用户看到的“9 点巡检没跑”就是这个原因。
			now := time.Now().In(AppLoc())
			hit := false
			for _, h := range cfg.Hours {
				if now.Hour() == h {
					hit = true
					break
				}
			}
			if !hit {
				continue
			}
			// 这一小时内只跑一轮（按天记账兜底：今天已签过的 agent 会被跳过）
			ckMu.Lock()
			last := ckLastRun
			ckMu.Unlock()
			if !last.IsZero() && dayKey(last) == dayKey(now) && last.Hour() == now.Hour() {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			RunCheckinNow(ctx, reg)
			cancel()
		}
	}()
}

// LoadCheckinConfigFromFile 从 config.json 读 schedule.checkin_hours（没有就用默认 [9,21]）。
func LoadCheckinConfigFromFile(path string) CheckinConfig {
	var raw struct {
		Schedule struct {
			CheckinHours    []int `json:"checkin_hours"`
			CheckinDisabled bool  `json:"checkin_disabled"`
		} `json:"schedule"`
	}
	b, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(b, &raw)
	}
	c := CheckinConfig{Hours: raw.Schedule.CheckinHours, Disabled: raw.Schedule.CheckinDisabled}
	if len(c.Hours) == 0 {
		c.Hours = []int{9, 21}
	}
	SetCheckinConfig(c)
	return c
}

// CheckinSpread 账号级摊开（照 wb2api spread.go）：同一 agent 多账号不在一秒内全打。
// 用 hash(agent|uid|day) 摊到 window 内。单号直接返回零延迟。
func CheckinSpread(agent, uid string, day string, window time.Duration) time.Duration {
	if window <= 0 {
		return 0
	}
	secs := int64(window / time.Second)
	if secs <= 0 {
		return 0
	}
	h := fnv.New32a()
	_, _ = fmt.Fprintf(h, "%s|%s|%s", agent, uid, day)
	off := int64(h.Sum32()) % secs
	return time.Duration(off) * time.Second
}

// SortUIDs 稳定排序（给摊开遍历用）。
func SortUIDs(uids []string) {
	sort.Strings(uids)
}
