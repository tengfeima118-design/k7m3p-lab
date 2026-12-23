package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// 持久化：用量按天落盘（data/stats/usage-YYYYMMDD.json）+ 余额快照（data/balance.jsonl）。
// 目的：重启/覆盖安装后统计不丢（用户明确要求「重启后仍然在」）。

var persistMu sync.Mutex
var statsDir = "data/stats"

// SetStatsDir 设置统计落盘目录（main 里调）。
func SetStatsDir(dir string) {
	persistMu.Lock()
	statsDir = dir
	persistMu.Unlock()
	// 换目录后旧的按天内存缓存不再属于新目录 —— 必须清掉，
	// 否则下一次 recordUsage 会把旧缓存写进新目录（测试之间会互相污染）。
	statsFilesMu.Lock()
	statsDirty = map[string]*usageDay{}
	statsFilesMu.Unlock()
}

func usageFilePath(day string) string {
	persistMu.Lock()
	d := statsDir
	persistMu.Unlock()
	return filepath.Join(d, "usage-"+day+".json")
}

func balanceHistFile() string {
	persistMu.Lock()
	d := statsDir
	persistMu.Unlock()
	return filepath.Join(d, "balance.jsonl")
}

// 盘上格式：{"day":"2026-12-18","agents":{"trae":{...AgentStats}},"models":{"trae|kimi-k3":{...}}}
type usageDay struct {
	Day    string                 `json:"day"`
	Agents map[string]*AgentStats `json:"agents"`
	// Models 按「agent|model」统计的请求/token（字段名 Model 则是模型 id）。
	Models map[string]*AgentStats `json:"models,omitempty"`
}

// ModelKey 按模型统计的 key。
func ModelKey(agent, model string) string { return agent + "|" + model }

func dayKey(t time.Time) string { return t.In(AppLoc()).Format("2006-01-02") }

var (
	statsFilesMu sync.Mutex
	statsDirty   = map[string]*usageDay{} // 待落盘（按天缓存）
)

// recordUsageToDisk 把一次记录累加到当天文件内存表，并立即落盘（量小，直写）。
func recordUsageToDisk(agent, kind string, u Usage, err error, now time.Time) {
	recordUsageToDiskModel(agent, "", kind, u, err, now)
}

// recordUsageToDiskModel 同 recordUsageToDisk，但额外按 model 维度记一份（用于「用量按模型」视图）。
func recordUsageToDiskModel(agent, model, kind string, u Usage, err error, now time.Time) {
	day := dayKey(now)
	statsFilesMu.Lock()
	ud := statsDirty[day]
	if ud == nil {
		ud = &usageDay{Day: day, Agents: map[string]*AgentStats{}}
		if b, e := os.ReadFile(usageFilePath(day)); e == nil {
			_ = json.Unmarshal(b, ud)
			if ud.Agents == nil {
				ud.Agents = map[string]*AgentStats{}
			}
		}
		statsDirty[day] = ud
	}
	if ud.Models == nil {
		ud.Models = map[string]*AgentStats{}
	}
	inc := func(st *AgentStats) {
		st.Requests++
		st.LastKind = kind
		st.LastAt = now
		if err != nil {
			st.Errors++
			st.LastError = err.Error()
			st.LastErrorAt = now
		} else {
			st.OK++
			st.PromptTokens += int64(u.PromptTokens)
			st.CompTokens += int64(u.CompletionTokens)
		}
	}
	st := ud.Agents[agent]
	if st == nil {
		st = &AgentStats{}
		ud.Agents[agent] = st
	}
	inc(st)
	if model != "" {
		mk := ModelKey(agent, model)
		mst := ud.Models[mk]
		if mst == nil {
			mst = &AgentStats{}
			ud.Models[mk] = mst
		}
		inc(mst)
	}
	buf, _ := json.MarshalIndent(ud, "", "  ")
	path := usageFilePath(day)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	tmp := path + ".tmp"
	if os.WriteFile(tmp, buf, 0o644) == nil {
		_ = os.Rename(tmp, path)
	}
	statsFilesMu.Unlock()
}

// UsageDayModels 返回某天的按模型用量（key 是 "agent|model"）。day 为空 = 今天。
func UsageDayModels(day string) map[string]*AgentStats {
	if day == "" {
		day = dayKey(time.Now())
	}
	if b, err := os.ReadFile(usageFilePath(day)); err == nil {
		var ud usageDay
		if json.Unmarshal(b, &ud) == nil && ud.Models != nil {
			return ud.Models
		}
	}
	return map[string]*AgentStats{}
}

// UsageDay 返回某天的用量（按 agent）。day 为空 = 今天。
func UsageDay(day string) map[string]*AgentStats {
	if day == "" {
		day = dayKey(time.Now())
	}
	if b, err := os.ReadFile(usageFilePath(day)); err == nil {
		var ud usageDay
		if json.Unmarshal(b, &ud) == nil && ud.Agents != nil {
			return ud.Agents
		}
	}
	return map[string]*AgentStats{}
}

// UsageDays 列出有数据的日期（倒序）。
func UsageDays() []string {
	persistMu.Lock()
	d := statsDir
	persistMu.Unlock()
	ents, err := os.ReadDir(d)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		n := e.Name()
		if strings.HasPrefix(n, "usage-") && strings.HasSuffix(n, ".json") {
			d := strings.TrimSuffix(strings.TrimPrefix(n, "usage-"), ".json")
			if len(d) == 10 {
				out = append(out, d)
			}
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

// ===== 余额快照 =====

type BalancePoint struct {
	At        time.Time `json:"at"`
	Agent     string    `json:"agent"`
	Available float64   `json:"available"`
	Used      float64   `json:"used,omitempty"`
	Unit      string    `json:"unit,omitempty"`
	ResetAt   time.Time `json:"reset_at,omitempty"`
}

var balHistMu sync.Mutex

// AppendBalance 把一个余额快照追写到 data/stats/balance.jsonl。
func AppendBalance(agent string, b Balance) {
	AppendBalanceAt(BalancePoint{At: time.Now(), Agent: agent, Available: b.Available, Used: b.Used, Unit: b.Unit, ResetAt: b.ResetAt})
}

// AppendBalanceAt 写入指定时间点的余额快照（测试/回填用）。
func AppendBalanceAt(p BalancePoint) {
	buf, _ := json.Marshal(p)
	balHistMu.Lock()
	defer balHistMu.Unlock()
	path := balanceHistFile()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(buf, '\n'))
	_ = f.Close()
}

// BalanceHistory 返回最近 days 天的快照（按时间升序）。
func BalanceHistory(days int) []BalancePoint {
	if days <= 0 {
		days = 30
	}
	path := balanceHistFile()
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	var out []BalancePoint
	for _, line := range splitLines(b) {
		if len(line) == 0 {
			continue
		}
		var p BalancePoint
		if json.Unmarshal(line, &p) != nil {
			continue
		}
		if p.At.Before(cutoff) {
			continue
		}
		out = append(out, p)
	}
	return out
}

func splitLines(b []byte) [][]byte {
	var out [][]byte
	start := 0
	for i := 0; i < len(b); i++ {
		if b[i] == '\n' {
			out = append(out, b[start:i])
			start = i + 1
		}
	}
	if start < len(b) {
		out = append(out, b[start:])
	}
	return out
}
