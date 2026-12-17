package workbuddy

import (
	"context"
	"time"

	"k7m3p/internal/core"
)

// Accounts 实现 core.AccountLister：列出账号目录里的账号（不联网，只读本地文件）。
func (m *Module) Accounts(ctx context.Context) []core.AccountInfo {
	accs := m.loadAccounts()
	out := make([]core.AccountInfo, 0, len(accs))
	for _, a := range accs {
		info := core.AccountInfo{UID: a.UID, Label: a.UID, Region: a.Region, Enabled: true}
		if a.tok != nil {
			if a.tok.Nickname != "" {
				info.Label = a.tok.Nickname
			}
			if a.tok.ExpiresAt > 0 {
				t := time.Unix(a.tok.ExpiresAt, 0)
				info.ExpiresAt = &t
			}
		}
		out = append(out, info)
	}
	return out
}
