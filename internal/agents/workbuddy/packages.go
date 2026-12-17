package workbuddy

import (
	"context"

	"k7m3p/internal/agents/workbuddy/b2a/billing"
	"k7m3p/internal/core"
)

// Packages 实现 core.PackageLister：把 get-user-resource 的额度包拆成逐包明细。
func (m *Module) Packages(ctx context.Context) ([]core.Package, error) {
	accs := m.loadAccounts()
	if len(accs) == 0 {
		return nil, errNoAccount
	}
	var out []core.Package
	for _, acc := range accs {
		res, err := m.clientFor(acc).Resources()
		if err != nil {
			continue
		}
		list, ok := billing.Accounts(res.Data)
		if !ok {
			continue
		}
		for _, ent := range list {
			name := "(未命名包)"
			if v, ok := ent["PackageName"].(string); ok && v != "" {
				name = v
			}
			remain := billing.NumField(ent, "CycleCapacityRemainPrecise", "CycleCapacityRemain")
			used := billing.NumField(ent, "CycleCapacityUsedPrecise", "CycleCapacityUsed")
			if remain == 0 && used == 0 {
				remain = billing.NumField(ent, "CapacityRemainPrecise", "CapacityRemain")
				used = billing.NumField(ent, "CapacityUsedPrecise", "CapacityUsed")
			}
			size := billing.NumField(ent, "CycleCapacitySizePrecise", "CycleCapacitySize")
			if size == 0 {
				size = billing.NumField(ent, "CapacitySizePrecise", "CapacitySize")
			}
			p := core.Package{Agent: "workbuddy", Name: name, Remain: remain, Used: used, Total: size,
				Note: acc.Region + "/" + shortUID(acc.UID)}
			if _, et, ok := billing.ResolveExpireTime(ent); ok {
				t := et
				p.ExpireAt = &t
			}
			out = append(out, p)
		}
	}
	return out, nil
}
