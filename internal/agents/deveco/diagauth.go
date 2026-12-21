package deveco

import (
	"context"
	"errors"
)

// DiagAuth 实现 core.AuthProvider：给出当前账号的鉴权头（仅本机 MCP http_probe 用）。
//
// 与 apiHeaders 同口径（同一套 Chat-Id/Session-Id 与 UA 常量），但**不写回**
// accounts.json，也不消耗会话（纯诊断）。
func (m *Module) DiagAuth(ctx context.Context) (map[string]string, error) {
	acc := m.pick()
	if acc == nil {
		return nil, errors.New("deveco 没有账号（请先登录）")
	}
	tok, err := m.ensureToken(ctx, acc)
	if err != nil {
		return nil, err
	}
	h := m.apiHeaders(acc, tok)
	out := map[string]string{"base": studioBase}
	for k, v := range h {
		if len(v) > 0 {
			out[k] = v[0]
		}
	}
	return out, nil
}
