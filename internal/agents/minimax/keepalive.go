package minimax

import (
	"context"
	"fmt"
)

// RefreshAllTokens 实现 core.Refresher：对 accounts.json 里每个号主动刷一次 token。
//
// 照 wb6 keepalive 的思路：平时各模块只在临期（<5min）才懒续期，号池闲置号
// 不到期就永远不刷 —— 上游会把久不活动的 session 作废。每天主动刷一次。
func (m *Module) RefreshAllTokens(ctx context.Context) (int, int, []string) {
	f, err := m.load()
	if err != nil {
		return 0, 0, []string{"读取账号文件失败: " + err.Error()}
	}
	ok, bad := 0, 0
	var errs []string
	for _, a := range f.Accounts {
		if a == nil || a.AccessToken == "" {
			continue
		}
		if a.RefreshToken == "" {
			bad++
			errs = append(errs, fmt.Sprintf("%s: 无 refresh_token，需重新登录", a.UserID))
			continue
		}
		cl := New().ForRegion(NormalizeRegion(a.Region))
		nw, err := cl.Refresh(ctx, a.RefreshToken)
		if err != nil {
			bad++
			errs = append(errs, fmt.Sprintf("%s: %s", a.UserID, err.Error()))
			continue
		}
		a.AccessToken = nw.AccessToken
		if nw.RefreshToken != "" {
			a.RefreshToken = nw.RefreshToken
		}
		if !nw.ExpiresAt.IsZero() {
			a.ExpiresAtMs = nw.ExpiresAt.UnixMilli()
		}
		ok++
	}
	if ok > 0 {
		if err := m.save(f); err != nil {
			return ok, bad, append(errs, "写回账号文件失败: "+err.Error())
		}
	}
	return ok, bad, errs
}
