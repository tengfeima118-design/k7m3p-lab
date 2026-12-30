package deveco

import (
	"context"
	"strings"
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
		label := strings.TrimSpace(a.Label)
		if label == "false" {
			label = "" // 上游对未实名返 false，不能当账号名
		}
		if label == "" {
			label = a.RealName
			if label == "false" {
				label = ""
			}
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
