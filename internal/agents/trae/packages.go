package trae

import (
	"context"
	"time"

	"k7m3p/internal/core"
)

// Packages 实现 core.PackageLister：从 EntUsage 的权益包列表与总额度拆出明细。
func (m *Module) Packages(ctx context.Context) ([]core.Package, error) {
	acc := m.pick("")
	if acc == nil {
		return nil, errNoAccount
	}
	u, err := acc.store.EntUsage(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]core.Package, 0, len(u.Packs)+1)
	for _, p := range u.Packs {
		item := core.Package{Agent: "trae", Name: p.DisplayDesc, Total: p.BaseInfo.ChargeAmount, Note: acc.label}
		if item.Name == "" {
			item.Name = "权益包"
		}
		if p.BaseInfo.EndTime > 0 {
			t := time.Unix(p.BaseInfo.EndTime, 0)
			item.ExpireAt = &t
		}
		out = append(out, item)
	}
	// 汇总行：总额 / 已用 / 剩余
	if u.UsageSummary.TotalAmount > 0 || u.UsageSummary.ConsumedAmount > 0 {
		out = append(out, core.Package{
			Agent: "trae", Name: "额度汇总",
			Total: u.UsageSummary.TotalAmount, Used: u.UsageSummary.ConsumedAmount,
			Remain: u.UsageSummary.Remaining(), Note: acc.label,
		})
	}
	return out, nil
}
