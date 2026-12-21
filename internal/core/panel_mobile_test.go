package core

import (
	"strings"
	"testing"
)

// TestPanelMobileNoHorizontalScroll 断言 <640px 的卡片化 CSS 仍在（真窄屏时可用）。
//
// 2026-12-21 晚：用户反馈「账号池卡片信息看不全，改回原来的表格」→ 账号表已去掉
// data-label（回到表格样式）；CSS 保留（其它带 data-label 的表仍能卡片化）。
func TestPanelMobileNoHorizontalScroll(t *testing.T) {
	h := panelHTML
	for _, want := range []string{
		"table.acc:has(td[data-label]) > thead { display: none; }",
		"grid-template-columns: 1fr 1fr",
		"@media (max-width: 640px)",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("面板缺卡片化 CSS: %s", want)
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

// TestPanelHomeShowsAgentBalances 首页第一屏要能看到各 agent 余额。
func TestPanelHomeShowsAgentBalances(t *testing.T) {
	for _, w := range []string{`id="agentBal"`, "各 agent 余额", "ab-card"} {
		if !strings.Contains(panelHTML, w) {
			t.Errorf("首页缺 agent 余额卡: %s", w)
		}
	}
}

// TestPanelUsageByModel 用量页要能看每个模型用了多少 token（照 wb2api：总览 +
// 时间范围切换 + 模型下拉）。
func TestPanelUsageByModel(t *testing.T) {
	for _, w := range []string{`id="usageModelBody"`, `data-dim="model"`, "by_model", "fmtTok(", "usDimHead"} {
		if !strings.Contains(panelHTML, w) {
			t.Errorf("用量页缺按模型: %s", w)
		}
	}
}

// TestPanelUsageTimeRange 时间范围控件（照 wb2api trange）与模型下拉必须在。
func TestPanelUsageTimeRange(t *testing.T) {
	for _, w := range []string{
		`id="usRange"`, "TRANGE_PRESETS", "function trangeQuery", "function trangeLabel",
		`id="usModel"`, "全部模型", "usModelSel",
		"window_days", "by_account",
	} {
		if !strings.Contains(panelHTML, w) {
			t.Errorf("用量总览缺 wb2api 口径: %s", w)
		}
	}
}

// TestPanelBalHistTodayGain 余额趋势页要能直接看到今日各 agent 获得。
func TestPanelBalHistTodayGain(t *testing.T) {
	for _, w := range []string{`id="bhToday"`, "今天各 agent 获得"} {
		if !strings.Contains(panelHTML, w) {
			t.Errorf("余额趋势页缺今日获得: %s", w)
		}
	}
}

// TestPanelModelsPriceAndCard 模型与档位要显示价格/上下文/描述，本机 360px 不横滑。
func TestPanelModelsPriceAndCard(t *testing.T) {
	for _, w := range []string{`id="mdlHead"`, "mdl-desc-col", "price_asc", "mdl-r1", "mdl-r2"} {
		if !strings.Contains(panelHTML, w) {
			t.Errorf("模型表缺: %s", w)
		}
	}
	// 模型表合并列：不再有 9 列宽表头
	if strings.Contains(panelHTML, `<th>输入价</th>`) {
		t.Error("模型表应已合并为「价格 / 倍率」，不应再有独立输入价列")
	}
}

// TestPanelModelsDynamicCols 思考档位列只在该列有数据时出现（全空列不占地方）。
func TestPanelModelsDynamicCols(t *testing.T) {
	for _, w := range []string{"anyThink", "m.thinking", "m.efforts", "default_effort"} {
		if !strings.Contains(panelHTML, w) {
			t.Errorf("模型表缺思考档位: %s", w)
		}
	}
}

// TestPanelPackagesNearExpiry 积分构成卡片要显示「最近到期」的积分与剩余时间。
func TestPanelPackagesNearExpiry(t *testing.T) {
	for _, w := range []string{"pk-near", "最近到期", "天后过期"} {
		if !strings.Contains(panelHTML, w) {
			t.Errorf("积分构成卡片缺最近到期: %s", w)
		}
	}
}

// TestPanelAccountsTableRestored 账号池表格改回原样（非 data-label 卡片）。
func TestPanelAccountsTableRestored(t *testing.T) {
	if strings.Contains(panelHTML, `data-label="账号"`) {
		t.Error("账号池表格应改回原表格样式（不应再用 data-label 卡片）")
	}
	if !strings.Contains(panelHTML, `id="sAgents"`) || !strings.Contains(panelHTML, `id="sGain"`) {
		t.Error("账号池 KPI 应保留 已登录家数 / 今日净获得")
	}
	if !strings.Contains(panelHTML, `id="agentBal"`) {
		t.Error("各 agent 余额卡应保留")
	}
}
