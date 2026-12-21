package workbuddy

import (
	"context"
	"errors"
)

// DiagAuth 实现 core.AuthProvider：给出当前账号的鉴权头（仅本机 MCP http_probe 用）。
func (m *Module) DiagAuth(ctx context.Context) (map[string]string, error) {
	acc := m.pick("")
	if acc == nil {
		return nil, errors.New("workbuddy 没有账号（请先登录）")
	}
	if acc.tok == nil {
		return nil, errors.New("workbuddy 账号没有 token")
	}
	dom := acc.tok.Domain
	if dom == "" {
		dom = "www.workbuddy.cn"
	}
	return map[string]string{
		"base":             m.chatBase(acc.Region),
		"Authorization":    "Bearer " + acc.tok.AccessToken,
		"Accept":           "application/json, text/plain, */*",
		"Content-Type":     "application/json",
		"X-Domain":         dom,
		"X-Product":        "SaaS",
		"X-Requested-With": "XMLHttpRequest",
		"User-Agent":       "CLI/2.63.2 CodeBuddy/2.63.2",
	}, nil
}
