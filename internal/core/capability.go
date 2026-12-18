// Package core: 空网关核心 —— 四个功能分区（登录 / 签到 / 反代 / 查询模型余额）
// 的接口与数据类型。每个 agent 的四个功能都是可插拔模块，由各自反代项目拆出来装进来。
package core

import (
	"context"
	"time"
)

// ===== 账号（模块自己持久化，核心只提供通用结构） =====

type Account struct {
	UID      string            `json:"uid"`
	Label    string            `json:"label,omitempty"`
	Region   string            `json:"region,omitempty"` // cn / global
	Enabled  bool              `json:"enabled"`
	Creds    map[string]string `json:"creds,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

// ===== 四分区数据类型 =====

type LoginSession struct {
	SessionID      string `json:"session_id"`
	AuthURL        string `json:"auth_url"`
	AuthURL2       string `json:"auth_url2,omitempty"`
	UserCode       string `json:"user_code,omitempty"`
	NeedLoginFirst bool   `json:"need_login_first,omitempty"`
	Message        string `json:"message,omitempty"`
}

// LoginResult 登录轮询结果。
type LoginResult struct {
	Done    bool   `json:"done"`
	Error   string `json:"error,omitempty"`
	UID     string `json:"uid,omitempty"`
	Label   string `json:"label,omitempty"`
	Message string `json:"message,omitempty"`
}

// CheckinResult 一次签到结果。
type CheckinResult struct {
	Status  string    `json:"status"` // ok / already / no_task / failed
	Message string    `json:"message"`
	At      time.Time `json:"at"`
}

const (
	CheckinOK      = "ok"
	CheckinAlready = "already"
	CheckinNoTask  = "no_task"
	CheckinFailed  = "failed"
)

// ModelInfo 模型目录条目。
type ModelInfo struct {
	ID            string  `json:"id"`
	Name          string  `json:"name,omitempty"`
	ContextWindow int64   `json:"context_window,omitempty"`
	MaxOutput     int64   `json:"max_output,omitempty"`
	Description   string  `json:"description,omitempty"`
	InputPrice    float64 `json:"input_price,omitempty"`
	OutputPrice   float64 `json:"output_price,omitempty"`
	// Rate 统一倍率（0 = 未知）。从 Description 里的「倍率 x0.79 / 倍率 0.78」解析而来，
	// 供面板按价格排序（越小越便宜）。没有倍率的上游（minimax/deveco）留 0。
	Rate float64 `json:"rate,omitempty"`
}

// Balance 余额快照。
type Balance struct {
	Available float64   `json:"available"`
	Used      float64   `json:"used,omitempty"`
	Unit      string    `json:"unit,omitempty"`
	ResetAt   time.Time `json:"reset_at,omitempty"`
	Note      string    `json:"note,omitempty"`
	FetchedAt time.Time `json:"fetched_at,omitempty"`
}

// Message 对话消息。
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest 反代请求（OpenAI 兼容）。
type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
}

// Usage token 用量。
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

// ChatResponse 反代响应。
type ChatResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Content string `json:"content"`
	Usage   Usage  `json:"usage"`
}

// ===== 四个功能接口（每个功能一个接口，可独立替换） =====

type Loginner interface {
	StartLogin(ctx context.Context, region string) (LoginSession, error)
	PollLogin(ctx context.Context, sessionID string) (LoginResult, error)
}

type Checkiner interface {
	Checkin(ctx context.Context) (CheckinResult, error)
}

type Relayer interface {
	Models(ctx context.Context) ([]ModelInfo, error)
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
}

type Quotaer interface {
	Balance(ctx context.Context) (Balance, error)
}
