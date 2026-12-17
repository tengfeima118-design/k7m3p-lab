package trae

import (
	"context"
	"time"

	"k7m3p/internal/core"
)

// Accounts 实现 core.AccountLister：列出 accounts 目录里的凭据快照。
func (m *Module) Accounts(ctx context.Context) []core.AccountInfo {
	accs := m.accounts("")
	out := make([]core.AccountInfo, 0, len(accs))
	for _, a := range accs {
		info := core.AccountInfo{UID: a.uid, Label: a.label, Region: regionOf(a.product), Enabled: true}
		if cred, _, _ := a.store.Snapshot(); cred.UserID != "" || cred.ExpiredAt != "" {
			if cred.UserID != "" {
				info.UID = cred.UserID
			}
			if cred.ExpiredAt != "" {
				if t, ok := parseISO(cred.ExpiredAt); ok {
					info.ExpiresAt = &t
				}
			}
		}
		out = append(out, info)
	}
	return out
}

func parseISO(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000Z"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
