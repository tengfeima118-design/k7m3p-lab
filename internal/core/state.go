package core

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ===== 目标配置（config.json） =====

// Config 网关配置。api_key 为空 = 不鉴权（与 wb2api 同语义）。
type Config struct {
	Listen string `json:"listen,omitempty"`
	APIKey string `json:"api_key,omitempty"`
}

var (
	cfgMu   sync.RWMutex
	cfgPath string
	cfgData Config
)

// LoadConfig 读取配置（文件不存在时返回零值）。
func LoadConfig(path string) Config {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	cfgPath = path
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &cfgData)
	}
	return cfgData
}

func Cfg() Config {
	cfgMu.RLock()
	defer cfgMu.RUnlock()
	return cfgData
}

// SetAPIKey 改 api_key 并写回 config.json（面板里改，下一个请求就生效）。
func SetAPIKey(k string) error {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	cfgData.APIKey = strings.TrimSpace(k)
	if cfgPath == "" {
		return nil
	}
	b, _ := json.MarshalIndent(cfgData, "", "  ")
	b = append(b, '\n')
	return os.WriteFile(cfgPath, b, 0o600)
}

// ===== 账号清单（各模块可选实现） =====

// AccountInfo 统一账号摘要（面板展示用）。
type AccountInfo struct {
	UID       string     `json:"uid"`
	Label     string     `json:"label,omitempty"`
	Region    string     `json:"region,omitempty"`
	Enabled   bool       `json:"enabled"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// AccountLister 可选接口：模块实现它面板就能列账号。
type AccountLister interface {
	Accounts(ctx context.Context) []AccountInfo
}

// ===== 用量统计 =====

type AgentStats struct {
	Requests     int64     `json:"requests"`
	OK           int64     `json:"ok"`
	Errors       int64     `json:"errors"`
	PromptTokens int64     `json:"prompt_tokens"`
	CompTokens   int64     `json:"completion_tokens"`
	LastKind     string    `json:"last_kind,omitempty"`
	LastError    string    `json:"last_error,omitempty"`
	LastErrorAt  time.Time `json:"last_error_at,omitempty"`
	LastAt       time.Time `json:"last_at,omitempty"`
}

type statsStore struct {
	mu sync.Mutex
	m  map[string]*AgentStats
}

var Stats = &statsStore{m: map[string]*AgentStats{}}

func (s *statsStore) Record(agent, kind string, u Usage, err error) {
	s.RecordModel(agent, "", kind, u, err)
}

// RecordModel 同 Record，但额外记到按模型维度（model 空 = 不记模型维度）。
func (s *statsStore) RecordModel(agent, model, kind string, u Usage, err error) {
	// 同步落盘（按天），重启后统计不丢。
	recordUsageToDiskModel(agent, model, kind, u, err, time.Now())
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.m[agent]
	if st == nil {
		st = &AgentStats{}
		s.m[agent] = st
	}
	st.Requests++
	st.LastKind = kind
	st.LastAt = time.Now()
	if err != nil {
		st.Errors++
		st.LastError = err.Error()
		st.LastErrorAt = time.Now()
		return
	}
	st.OK++
	st.PromptTokens += int64(u.PromptTokens)
	st.CompTokens += int64(u.CompletionTokens)
}

func (s *statsStore) Get(agent string) AgentStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.m[agent]; st != nil {
		return *st
	}
	return AgentStats{}
}

// ===== 429 冷却 =====

// Cooldown 一条限流/耗尽记录。ResetAt=上游给的重置时间；Until=网关最快重试时间。
type Cooldown struct {
	Agent   string    `json:"agent"`
	Model   string    `json:"model"`
	Kind    string    `json:"kind"`
	Message string    `json:"message,omitempty"`
	ResetAt time.Time `json:"reset_at,omitempty"`
	Until   time.Time `json:"until"`
}

type cooldownStore struct {
	mu sync.Mutex
	m  map[string]map[string]*Cooldown // agent → model → entry
}

var Limits = &cooldownStore{m: map[string]map[string]*Cooldown{}}

var resetTimeRE = regexp.MustCompile(`\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}`)

// softRateResetLoc 上游文案里的时间恒为 UTC+8（wb2api 实测结论）。
var softRateResetLoc = time.FixedZone("UTC+8", 8*60*60)

// NoteError 从错误文本里识别限流/额度耗尽并记一条冷却。
//
// 分类口径按官方错误码表（docs.trae.cn/ide_error-codes.md，2026-12-21 拉取）：
//
//	4011  AI 问答今日用量已达上限  → 日额度耗尽（quota_daily），不是限流
//	4021  今日会话次数已达上限     → 日额度耗尽
//	4007 / 3004 / 429  → 真限流（rate_limit），退避可重试
//	4015 / 4010  → 风控（risk），禁止立即重试、要换号
//	4050-4052  → 排队超时（queue_timeout），短退避
//	402 / 14018 / 余额不足 → quota_exhausted
//	6004 / 11102 → 沿用旧识别（workbuddy 的池冷却码）
//
// 为什么要改：此前把 trae 的 4011 当成了「限流」，但它其实是「当日额度已用完」——
// 处理方式完全不同（限流=短冷却后重试；日额度=今天别再打了，直接换号或等次日）。
func (c *cooldownStore) NoteError(agent, model string, err error) {
	if err == nil {
		return
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	kind := ""
	switch {
	// 日额度耗尽（用到头了，当天不再重试）
	case hasCode(msg, "4011") || hasCode(msg, "4021") ||
		strings.Contains(low, "今日用量已达上限") || strings.Contains(low, "每日额度") ||
		strings.Contains(low, "today's limit"):
		kind = "quota_daily"
	// 风控：禁止立即重试，要换号
	case hasCode(msg, "4015") || hasCode(msg, "4010") ||
		strings.Contains(low, "risk") || strings.Contains(msg, "风险"):
		kind = "risk"
	// 已有识别（余额/额度）
	case strings.Contains(msg, "14018") || strings.Contains(msg, "402") ||
		strings.Contains(low, "quota") || strings.Contains(msg, "额度") || strings.Contains(msg, "余额不足"):
		kind = "quota_exhausted"
	// 排队超时（官方 4050-4052）：短退避
	case hasCode(msg, "4050") || hasCode(msg, "4051") || hasCode(msg, "4052"):
		kind = "queue_timeout"
	// 真限流（官方 4007/3004，以及 HTTP 429 / 模型级 6004 与老文案）
	case hasCode(msg, "4007") || hasCode(msg, "3004") || hasCode(msg, "429") ||
		strings.Contains(msg, "6004") || strings.Contains(low, "rate limit") ||
		strings.Contains(msg, "限流") || strings.Contains(msg, "太频繁") ||
		hasCode(msg, "11102"):
		kind = "rate_limit"
	}
	if kind == "" {
		return
	}
	// 按 kind 定冷却时长：
	//  - quota_daily：到当天 24:00（次日 00:00）为止（上游就是次日重置）
	//  - risk：长冷却 10 分钟
	//  - queue_timeout：30 秒
	//  - 其它 / 限流：默认 2 分钟（若文案带「将在 yyyy-mm-dd hh:mm:ss 重置」则以它为准）
	now := time.Now()
	until := now.Add(2 * time.Minute)
	switch kind {
	case "quota_daily":
		until = nextLocalMidnight(now)
	case "risk":
		until = now.Add(10 * time.Minute)
	case "queue_timeout":
		until = now.Add(30 * time.Second)
	}
	e := &Cooldown{Agent: agent, Model: model, Kind: kind, Message: trunc(msg, 200), Until: until}
	if m := resetTimeRE.FindString(msg); m != "" {
		if t, e2 := time.ParseInLocation("2006-01-02 15:04:05", m, softRateResetLoc); e2 == nil {
			e.ResetAt = t
			if t.After(now) {
				e.Until = t
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	byAgent := c.m[agent]
	if byAgent == nil {
		byAgent = map[string]*Cooldown{}
		c.m[agent] = byAgent
	}
	byAgent[model] = e
}

// hasCode 判断错误文本里是否含独立错误码 code（前后不是数字）。
// 例：hasCode(`{"code":4011,"message":"..."}`, "4011") = true；
// hasCode("model 40110", "4011") = false。
func hasCode(msg, code string) bool {
	i := 0
	for {
		j := strings.Index(msg[i:], code)
		if j < 0 {
			return false
		}
		j += i
		beforeOK := j == 0 || !isDigit(msg[j-1])
		after := j + len(code)
		afterOK := after >= len(msg) || !isDigit(msg[after])
		if beforeOK && afterOK {
			return true
		}
		i = after
		if i >= len(msg) {
			return false
		}
	}
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// nextLocalMidnight 返回本地时区下一日的 00:00。
func nextLocalMidnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, t.Location())
}

// Find 返回该 agent+model 当前生效的冷却记录（没有返回 nil）。
//
// model 为空表示只看账号级（""）的记录。
func (c *cooldownStore) Find(agent, model string) *Cooldown {
	c.mu.Lock()
	defer c.mu.Unlock()
	byAgent := c.m[agent]
	if byAgent == nil {
		return nil
	}
	now := time.Now()
	e := byAgent[model]
	if e == nil {
		return nil
	}
	if now.After(e.Until) && (e.ResetAt.IsZero() || now.After(e.ResetAt)) {
		delete(byAgent, model)
		return nil
	}
	cc := *e
	return &cc
}

// List 返回该 agent 当前未过期的冷却记录。
func (c *cooldownStore) List(agent string) []Cooldown {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	var out []Cooldown
	for m, e := range c.m[agent] {
		if e == nil {
			continue
		}
		if now.After(e.Until) && (e.ResetAt.IsZero() || now.After(e.ResetAt)) {
			delete(c.m[agent], m)
			continue
		}
		out = append(out, *e)
	}
	return out
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ===== 最近一次结果缓存（面板直接展示用） =====

var (
	latestMu      sync.Mutex
	latestQuota   = map[string]*Balance{}
	latestCheckin = map[string]*CheckinResult{}
)

// LatestQuota 最近一次查到的余额（没查过返回 nil）。
func LatestQuota(agent string) *Balance {
	latestMu.Lock()
	defer latestMu.Unlock()
	return latestQuota[agent]
}

// LatestCheckin 最近一次签到结果。
func LatestCheckin(agent string) *CheckinResult {
	latestMu.Lock()
	defer latestMu.Unlock()
	return latestCheckin[agent]
}
