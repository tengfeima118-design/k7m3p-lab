package minimax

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
			label = a.UserName
		}
		if label == "" {
			label = a.UserID
		}
		uid := a.UserID
		if uid == "" {
			uid = a.ID
		}
		info := core.AccountInfo{UID: uid, Label: label, Region: NormalizeRegion(a.Region), Enabled: a.AccessToken != ""}
		if a.ExpiresAtMs > 0 {
			t := time.UnixMilli(a.ExpiresAtMs)
			info.ExpiresAt = &t
		}
		out = append(out, info)
	}
	return out
}
