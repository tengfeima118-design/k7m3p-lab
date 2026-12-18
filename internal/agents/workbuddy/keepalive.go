package workbuddy

import (
	"context"
	"fmt"
)

// RefreshAllTokens 实现 core.Refresher：对 accounts 目录里每个 token.json 主动刷一次。
//
// 照 wb6 keepalive 的思路（每天主动刷一遍防闲置过期）。这里走模块自己的
// clientFor(acc).RefreshNow()（b2a upstream 的 RefreshFn + TokenStore.ForceRefresh，
// 单飞刷新并写回该号 token.json）。
func (m *Module) RefreshAllTokens(ctx context.Context) (int, int, []string) {
	accs := m.loadAccounts()
	ok, bad := 0, 0
	var errs []string
	for _, a := range accs {
		if a == nil || a.store == nil {
			continue
		}
		if ctx.Err() != nil {
			bad++
			errs = append(errs, fmt.Sprintf("%s: 超时", a.UID))
			continue
		}
		tok := a.store.Get()
		if tok == nil || tok.RefreshToken == "" {
			bad++
			errs = append(errs, fmt.Sprintf("%s: 无 refresh_token，需重新登录", a.UID))
			continue
		}
		if err := m.clientFor(a).RefreshNow(); err != nil {
			bad++
			errs = append(errs, fmt.Sprintf("%s: %s", a.UID, err.Error()))
			continue
		}
		ok++
	}
	return ok, bad, errs
}
