package minimax

import (
	"context"
	"errors"
)

// DiagAuth 实现 core.AuthProvider：给出当前账号的鉴权头（仅本机 MCP http_probe 用）。
func (m *Module) DiagAuth(ctx context.Context) (map[string]string, error) {
	acc := m.pick("")
	if acc == nil {
		return nil, errors.New("minimax 没有账号（请先登录）")
	}
	_ = m.ensureFresh(ctx, acc)
	c := m.clientFor(acc)
	cred, err := c.credentials()
	if err != nil {
		return nil, err
	}
	base := c.BaseURL
	if base == "" {
		base = DefaultBase
	}
	return map[string]string{
		"base":              base,
		"Authorization":     "Bearer " + cred.AccessToken,
		"anthropic-version": "2023-06-01",
		"Content-Type":      "application/json",
		"Accept":            "application/json",
		"User-Agent":        minimaxUA,
	}, nil
}
