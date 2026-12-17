package core

import (
	"fmt"
	"strings"
	"sync"
)

// 四个功能分区（用户定的架构）：登录 / 签到 / 反代 / 查询模型余额。
// 一个 agent = 一个槽位容器，四个槽各自可空（未接入模块）或装一个实现。

const (
	ZoneLogin   = "login"
	ZoneCheckin = "checkin"
	ZoneRelay   = "relay"
	ZoneQuota   = "quota"
)

// Zones 固定顺序（面板/接口按这个顺序展示）。
var Zones = []string{ZoneLogin, ZoneCheckin, ZoneRelay, ZoneQuota}

// Agent 一个渠道的四个功能槽位。
type Agent struct {
	ID          string // 短名：workbuddy / trae / minimax / deveco
	Name        string
	ModelPrefix string // 模型名前缀，如 "trae:"
	Regions     []string

	mu    sync.RWMutex
	login Loginner
	check Checkiner
	relay Relayer
	quota Quotaer
}

func NewAgent(id, name, modelPrefix string) *Agent {
	return &Agent{ID: id, Name: name, ModelPrefix: modelPrefix}
}

func (a *Agent) SetLogin(x Loginner)    { a.mu.Lock(); a.login = x; a.mu.Unlock() }
func (a *Agent) SetCheckin(x Checkiner) { a.mu.Lock(); a.check = x; a.mu.Unlock() }
func (a *Agent) SetRelay(x Relayer)     { a.mu.Lock(); a.relay = x; a.mu.Unlock() }
func (a *Agent) SetQuota(x Quotaer)     { a.mu.Lock(); a.quota = x; a.mu.Unlock() }

func (a *Agent) Login() Loginner    { a.mu.RLock(); defer a.mu.RUnlock(); return a.login }
func (a *Agent) Checkin() Checkiner { a.mu.RLock(); defer a.mu.RUnlock(); return a.check }
func (a *Agent) Relay() Relayer     { a.mu.RLock(); defer a.mu.RUnlock(); return a.relay }
func (a *Agent) Quota() Quotaer     { a.mu.RLock(); defer a.mu.RUnlock(); return a.quota }

// ZoneFilled 某功能分区是否已接入模块。
func (a *Agent) ZoneFilled(zone string) bool {
	switch zone {
	case ZoneLogin:
		return a.Login() != nil
	case ZoneCheckin:
		return a.Checkin() != nil
	case ZoneRelay:
		return a.Relay() != nil
	case ZoneQuota:
		return a.Quota() != nil
	}
	return false
}

// ZoneCaps 四个分区的接入情况（给面板/接口用）。
type ZoneCap struct {
	Zone   string `json:"zone"`
	Filled bool   `json:"filled"`
	Label  string `json:"label"`
}

var zoneLabels = map[string]string{
	ZoneLogin:   "登录",
	ZoneCheckin: "签到",
	ZoneRelay:   "反代",
	ZoneQuota:   "查询模型余额",
}

func (a *Agent) Zones() []ZoneCap {
	out := make([]ZoneCap, 0, len(Zones))
	for _, z := range Zones {
		out = append(out, ZoneCap{Zone: z, Filled: a.ZoneFilled(z), Label: zoneLabels[z]})
	}
	return out
}

// Registry agent 注册表（按注册顺序）。
type Registry struct {
	mu    sync.RWMutex
	byID  map[string]*Agent
	order []string
}

func NewRegistry() *Registry { return &Registry{byID: map[string]*Agent{}} }

func (r *Registry) Register(a *Agent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[a.ID]; !ok {
		r.order = append(r.order, a.ID)
	}
	r.byID[a.ID] = a
}

func (r *Registry) Get(id string) (*Agent, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.byID[id]
	return a, ok
}

func (r *Registry) All() []*Agent {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*Agent, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.byID[id])
	}
	return out
}

// FindByModel 按模型名前缀找 agent（"trae:xxx" → trae）。
func (r *Registry) FindByModel(model string) (*Agent, string, error) {
	for _, a := range r.All() {
		p := a.ModelPrefix
		if p == "" {
			p = a.ID + ":"
		}
		if strings.HasPrefix(model, p) {
			return a, strings.TrimPrefix(model, p), nil
		}
	}
	return nil, "", fmt.Errorf("unknown model prefix: %s", model)
}
