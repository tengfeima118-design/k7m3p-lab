package trae

import (
	"context"
	"errors"
	"fmt"
)

// RefreshAllTokens 实现 core.Refresher：对目录里每个 trae 凭据快照主动刷一次 token。
//
// 为什么需要（wb6 keepalive 的做法）：各模块平时是**懒刷新**——只有临期才刷，
// 而且要有请求进来才会触发。上游对长期不用的 session 会作废，号池里的闲置号
// 就这么「等着过期」。wb6 每天 22 点把所有号的 token 刷一遍，就是防这个。
//
// 这里强制刷新（不看是否临期）：调 store.Refresh，它内部自己写回快照文件。
func (m *Module) RefreshAllTokens(ctx context.Context) (int, int, []string) {
	accs := m.accounts("")
	ok, bad := 0, 0
	var errs []string
	for _, a := range accs {
		if a == nil || a.store == nil {
			continue
		}
		cred, _, _ := a.store.Snapshot()
		if cred.RefreshToken == "" {
			bad++
			errs = append(errs, fmt.Sprintf("%s: 无 refreshToken，需重新登录", a.uid))
			continue
		}
		if err := a.store.Refresh(ctx); err != nil {
			bad++
			msg := err.Error()
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				msg = "超时"
			}
			errs = append(errs, fmt.Sprintf("%s: %s", a.uid, msg))
			continue
		}
		ok++
	}
	return ok, bad, errs
}
