package deveco

import (
	"context"

	"k7m3p/internal/core"
)

// Packages 实现 core.PackageLister：DevEco 没有多包概念，把总/已用/剩余展开成一行。
func (m *Module) Packages(ctx context.Context) ([]core.Package, error) {
	b, err := m.Balance(ctx)
	if err != nil {
		return nil, err
	}
	p := core.Package{Agent: "deveco", Name: "每日额度", Remain: b.Available, Used: b.Used, Note: b.Note}
	if !b.ResetAt.IsZero() {
		t := b.ResetAt
		p.ExpireAt = &t
	}
	if b.Note == "" {
		p.Note = "官方未公布总量，仅显示已查询到的值"
	}
	return []core.Package{p}, nil
}
