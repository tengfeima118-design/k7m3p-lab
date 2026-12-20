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
		item := core.Package{Agent: "trae", Name: p.DisplayDesc, Note: acc.label}
		if item.Name == "" {
			item.Name = "权益包"
		}
		// 逐包额度（2026-12-20 补）：credits_limit / credits_amount，
		// 以前只填 charge_amount（面额），导致明细里 total/remain 全空。
		if l, ok := p.PackLimit(); ok {
			item.Total = l
			if r, ok2 := p.PackRemaining(); ok2 {
				item.Remain = r
			}
			if us, ok3 := p.PackUsed(); ok3 {
				item.Used = us
			}
		} else {
			// 不计入（免费/无限量包）：用面额展示但不算余额
			item.Total = p.BaseInfo.ChargeAmount
			item.Note = acc.label + "（免费/不限量包，不计入余额）"
		}
		if p.BaseInfo.EndTime > 0 {
			t := time.Unix(p.BaseInfo.EndTime, 0)
			item.ExpireAt = &t
		}
		out = append(out, item)
	}
	// 汇总行：逐包求和（与 Balance 同口径）
	if rem, limit, used := u.SumPacks(); limit > 0 {
		out = append(out, core.Package{
			Agent: "trae", Name: "额度汇总",
			Total: limit, Used: used, Remain: rem, Note: acc.label,
		})
	} else if u.UsageSummary.TotalAmount > 0 || u.UsageSummary.ConsumedAmount > 0 {
		// 回退（逐包拿不到时）
		out = append(out, core.Package{
			Agent: "trae", Name: "额度汇总",
			Total: u.UsageSummary.TotalAmount, Used: u.UsageSummary.ConsumedAmount,
			Remain: u.UsageSummary.Remaining(), Note: acc.label + "（汇总口径）",
		})
	}
	return out, nil
}
