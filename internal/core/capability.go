// Package core: 空网关核心 —— 四个功能分区（登录 / 签到 / 反代 / 查询模型余额）
// 的接口与数据类型。每个 agent 的四个功能都是可插拔模块，由各自反代项目拆出来装进来。
package core

import (
	"context"
	"encoding/json"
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
	// Thinking 该模型是否支持思考档位（reasoning effort）。
	// Efforts 可选档位（如 light/high/extra_high），DefaultEffort 默认档位。
	// 来源：trae 官方 remote 目录的 reasoning_effort_config；没有该配置的上游留空。
	Thinking      bool     `json:"thinking,omitempty"`
	Efforts       []string `json:"efforts,omitempty"`
	DefaultEffort string   `json:"default_effort,omitempty"`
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
	// 以下字段用于 tools 场景的原样透传（OpenAI 客户端会带 tool_calls / tool_call_id）。
	ToolCalls  json.RawMessage `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	Name       string          `json:"name,omitempty"`
}

// ChatRequest 反代请求（OpenAI 兼容）。
type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`

	// 以下为 OpenAI 请求里会带、且各家上游能用的参数（原样透传，不丢）。
	Tools       json.RawMessage `json:"tools,omitempty"`
	ToolChoice  json.RawMessage `json:"tool_choice,omitempty"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature *float64        `json:"temperature,omitempty"`
	TopP        *float64        `json:"top_p,omitempty"`
	Stop        json.RawMessage `json:"stop,omitempty"`

	// Raw 原始请求体（给需要自己解析的模块用，如 minimax 的 Anthropic 转换）。
	Raw json.RawMessage `json:"-"`
}

// Chunk 一次流式增量（OpenAI delta 语义）。
type Chunk struct {
	Content      string
	Reasoning    string
	ToolCalls    []ToolCallChunk
	FinishReason string
	Usage        *Usage
}

// ToolCallChunk 流式里的工具调用增量。
type ToolCallChunk struct {
	Index int    `json:"index"`
	ID    string `json:"id,omitempty"`
	Type  string `json:"type,omitempty"`
	Name  string `json:"name,omitempty"`
	Args  string `json:"args,omitempty"`
}

// Streamer 可选能力：逐 token 流式对话（挂 Relayer 之外，不改现有 4 个接口）。
type Streamer interface {
	ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) error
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

// ===== 可选能力（不占四个功能槽，谁实现谁就有，供面板/MCP 诊断） =====

// AuthProvider 可选能力：给出该 agent 当前账号的鉴权头（仅本机 MCP http_probe
// 诊断用 —— 拿真 token 打任意上游端点，看返回，用于「找出正确的反代方法」）。
//
// 不暴露给面板、不写日志：MCP 只在 127.0.0.1 上、且工具说明明确写了用途。
type AuthProvider interface {
	DiagAuth(ctx context.Context) (map[string]string, error)
}

// ModelDiagProvider 可选能力：暴露模型目录的拉取诊断（数据来源、失败原因）。
//
// 为什么需要：MCP 要能「不猜」地告诉排查者模型目录到底走通没——是官方动态
// 目录、还是回退了硬编码表、还是哪个端点报错。各家实现自己的诊断内容（any）。
type ModelDiagProvider interface {
	ModelDiag(ctx context.Context) (any, error)
}
