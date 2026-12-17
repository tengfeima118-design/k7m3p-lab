package deveco

import (
	"context"
	"time"

	"k7m3p/internal/core"
)

// Accounts 实现 core.AccountLister：列出 accounts.json 里的账号。
func (m *Module) Accounts(ctx context.Context) []core.AccountInfo {
	f, err := m.load()
	if err != nil {
		return nil
	}
	out := make([]core.AccountInfo, 0, len(f.Accounts))
	for _, a := range f.Accounts {
		if a == nil {
			continue
		}
		label := a.Label
		if label == "" {
			label = a.RealName
		}
		if label == "" {
			label = a.ID
		}
		info := core.AccountInfo{UID: a.ID, Label: label, Region: "cn", Enabled: a.JWTToken != ""}
		if a.AccessExpMs > 0 {
			t := time.UnixMilli(a.AccessExpMs)
			info.ExpiresAt = &t
		}
		out = append(out, info)
	}
	return out
}
