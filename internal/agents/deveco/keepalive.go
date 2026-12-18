package deveco

import (
	"context"
	"fmt"
	"time"
)

// RefreshAllTokens 实现 core.Refresher：对 accounts.json 里每个号主动刷一次 accessToken。
//
// deveco 的 token 结构特殊：jwtToken 是长期凭据（浏览器登录拿到），
// 用它去 /authrouter/auth/api/jwToken/check 换 accessToken（28 分钟有效）。
// ensureToken 只在临期才换 —— 闲置号就一账号都不会被触达。
// wb6 keepalive 的做法是每天主动打一遍，这里照做（refresh=true）。
func (m *Module) RefreshAllTokens(ctx context.Context) (int, int, []string) {
	f, err := m.load()
	if err != nil {
		return 0, 0, []string{"读取账号文件失败: " + err.Error()}
	}
	ok, bad := 0, 0
	var errs []string
	for _, a := range f.Accounts {
		if a == nil {
			continue
		}
		if a.JWTToken == "" {
			bad++
			errs = append(errs, fmt.Sprintf("%s: 无 jwtToken，需重新登录", a.ID))
			continue
		}
		access, refresh, expAt, realName, err := m.refreshWith(ctx, a.JWTToken, true)
		if err != nil {
			bad++
			errs = append(errs, fmt.Sprintf("%s: %s", a.ID, err.Error()))
			continue
		}
		a.AccessToken = access
		if refresh != "" {
			a.RefreshToken = refresh
		}
		a.AccessExpMs = expAt.UnixMilli()
		// 顺带修掉老 bug：RealName 被 fmt.Sprintf("%v") 成 "false" 时不要盖掉原值。
		if realName != "" && realName != "false" {
			a.RealName = realName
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

// Touch 让编译器不抱怨 time 未使用（RefreshAllTokens 里 expAt 已用到）。
var _ = time.Now
