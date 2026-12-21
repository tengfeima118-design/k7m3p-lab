package core

import (
	"strings"
	"testing"
)

// TestPanelMobileNoHorizontalScroll 断言「本机不用左右滑」的关键改动在位。
//
// 依据 2026-12-21 用户反馈：面板一打开看不到重要信息、必须左右滑才看得全。
// 修法：≤640px 表格改成卡片（td 用 data-label 做标签）+ 去掉 min-width 强制。
func TestPanelMobileNoHorizontalScroll(t *testing.T) {
	h := panelHTML
	for _, want := range []string{
		`data-label="账号"`,
		`data-label="状态"`,
		`data-label="积分"`,
		`data-label="用量"`,
		`data-label="操作"`,
		"table.acc:has(td[data-label]) > thead { display: none; }",
		"grid-template-columns: 1fr 1fr",
		"@media (max-width: 640px)",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("面板缺卡片化必需片段: %s", want)
		}
	}
}

// TestPanelPackagesCardsAndExpiry 断言积分构成改成了「卡片 + 到期分布」。
func TestPanelPackagesCardsAndExpiry(t *testing.T) {
	h := panelHTML
	for _, want := range []string{
		`id="pkCards"`, `class="pk-grid"`,
		`id="pkExpiry"`, `class="pk-expiry-chart"`,
		"function renderPackages(",
		"function expiryColor(",
		"function daysLeft(",
		"剩余天数",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("积分构成改版缺: %s", want)
		}
	}
}

// TestPanelPackagesSortedByExpiry 明细默认到期近的在前（renderPackages 内排序）。
func TestPanelPackagesSortedByExpiry(t *testing.T) {
	if !strings.Contains(panelHTML, "(daysLeft(x.expire_at)||9999)-(daysLeft(y.expire_at)||9999)") {
		t.Error("逐包明细应按到期时间升序（到期近的在前）")
	}
}

// TestPanelNoStalePackageTable 旧的 7 列表体不应残留（新表头 8 列）。
func TestPanelPackageHeaderColumns(t *testing.T) {
	if !strings.Contains(panelHTML, `<th>剩余天数</th>`) {
		t.Error("逐包明细表头应有 剩余天数 列")
	}
	if strings.Contains(panelHTML, `<th>到期</th><th>备注</th>`) {
		t.Error("旧表头（到期|备注）应已被新表头（到期|剩余天数|备注）取代")
	}
}
