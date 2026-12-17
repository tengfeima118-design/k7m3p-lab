package minimax

import (
	"context"
	"time"

	"k7m3p/internal/core"
)

// Packages 实现 core.PackageLister：从 credit/details 的逐包明细拆出额度构成。
func (m *Module) Packages(ctx context.Context) ([]core.Package, error) {
	acc := m.pick("")
	if acc == nil {
		return nil, errNoAccount
	}
	_ = m.ensureFresh(ctx, acc)
	cs, err := m.clientFor(acc).QueryCredits(ctx, credsOfAcc(acc))
	if err != nil {
		return nil, err
	}
	out := make([]core.Package, 0, len(cs.Details))
	for _, d := range cs.Details {
		item := core.Package{
			Agent: "minimax", Name: creditTypeName(d.CreditType),
			Total: d.Granted, Used: d.Consumed, Remain: d.Remaining,
		}
		if d.ExpireAt > 0 {
			t := time.UnixMilli(d.ExpireAt)
			item.ExpireAt = &t
		}
		out = append(out, item)
	}
	return out, nil
}

func creditTypeName(t int) string {
	switch t {
	case 0:
		return "通用积分"
	case 1:
		return "赠送积分"
	case 2:
		return "订阅积分"
	}
	return "积分包"
}
