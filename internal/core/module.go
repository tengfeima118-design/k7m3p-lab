// Package core: 空网关核心 —— 只做「模块注册表 + HTTP 服务器 + 最小面板」。
//
// 设计约束：
//   - 网关本体不带任何渠道（agent）逻辑；每个 agent 的反代/签到/登录/余额/模型
//     都做成 Module 从外部挂进来。
//   - 新增/替换一个功能 = 加一个 Module 实现并在 main 里 Register；核心不改。
package core

import (
	"net/http"
	"sort"
	"sync"
)

// Module 是一个可插拔的渠道/功能模块。
//
// 一个 agent 可以只实现其中一部分能力（例如 DevEco 无签到），由模块自己声明
// Caps() 并在 Routes 里只注册自己有的接口。
type Module interface {
	// ID 模块短名，用于路由前缀与面板显示（如 workbuddy / trae / minimax / deveco）。
	ID() string
	// Name 展示名。
	Name() string
	// Caps 能力声明，例如 []string{"login","checkin","balance","models","relay"}。
	Caps() []string
	// Routes 注册模块自己的路由。
	// 约定：数据面挂在 /v1/ 下（由模块按模型前缀自行分流），管理面挂在 /panel/api/<id>/ 下。
	Routes(mux *http.ServeMux)
	// Status 给面板/状态接口用的模块摘要（不得含凭证明文）。
	Status() map[string]any
}

// Registry 模块注册表（按注册顺序保存）。
type Registry struct {
	mu   sync.RWMutex
	byID map[string]Module
	ids  []string
}

func NewRegistry() *Registry { return &Registry{byID: map[string]Module{}} }

func (r *Registry) Register(m Module) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[m.ID()]; !ok {
		r.ids = append(r.ids, m.ID())
	}
	r.byID[m.ID()] = m
}

func (r *Registry) Get(id string) (Module, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.byID[id]
	return m, ok
}

// All 按注册顺序返回全部模块。
func (r *Registry) All() []Module {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Module, 0, len(r.ids))
	for _, id := range r.ids {
		out = append(out, r.byID[id])
	}
	return out
}

func (r *Registry) IDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := append([]string(nil), r.ids...)
	sort.Strings(out)
	return out
}
