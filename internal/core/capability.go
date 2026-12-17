// Package core: 空网关核心 —— 四个功能分区（登录 / 签到 / 反代 / 查询模型余额）的
// 接口定义与数据类型。每个 agent 的这四个功能都是可插拔模块，由各自反代项目拆出来装进来。
package core

import (
	"context"
	"time"
)

// ===== 四个功能分区的数据类型 =====

// LoginSession 一次登录会话。
type LoginSession struct {
	SessionID string `json:"session_id"`
	Agent     string `json:"agent"`
	AuthURL   string `json:"auth_url"`
	AuthURL2  string `json:"auth_url2,omitempty"`
	UserCode  string `json:"user_code,omitempty"`
	Message   string `json:"message,omitempty"`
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
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"`
	ContextWindow int64  `json:"context_window,omitempty"`
	MaxOutput     int64  `json:"max_output,omitempty"`
	Description   string `json:"description,omitempty"`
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

// Loginner 登录能力：发起授权 + 轮询结果。
type Loginner interface {
	StartLogin(ctx context.Context, region string) (LoginSession, error)
	PollLogin(ctx context.Context, sessionID string) (LoginResult, error)
}

// Checkiner 签到能力：幂等，已签返回 already。
type Checkiner interface {
	Checkin(ctx context.Context) (CheckinResult, error)
}

// Relayer 反代能力：模型目录 + 对话转发。
type Relayer interface {
	Models(ctx context.Context) ([]ModelInfo, error)
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
}

// Quotaer 查询模型余额能力：余额快照（模型目录由 Relayer.Models 提供）。
type Quotaer interface {
	Balance(ctx context.Context) (Balance, error)
}
