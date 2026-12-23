package trae

import (
	"context"
	"fmt"
	"time"
)

// CheckinStatus 实现 core.CheckinStatuser：只读查 trae 的签到状态（不触发签到）。
// 走 traectl.Store.CheckinStatus（GET checkin_credits/status）。
func (m *Module) CheckinStatus(ctx context.Context) (any, error) {
	accs := m.accounts("")
	if len(accs) == 0 {
		return map[string]any{"accounts": 0, "note": "没有 trae 账号（请先登录）"}, nil
	}
	out := make([]map[string]any, 0, len(accs))
	for _, a := range accs {
		if a == nil || a.store == nil {
			continue
		}
		item := map[string]any{"uid": a.uid, "label": a.label}
		st, err := a.store.CheckinStatus(ctx)
		if err != nil {
			item["error"] = err.Error()
			out = append(out, item)
			continue
		}
		item["enable"] = st.Enable
		// checked_in 是「历史上签过」的残留标记，did_checked_in 才是「今天签了没」。
		// 对外统一成今天口径，避免面板显示“今日已签”其实没签（2026-12-23 实测问题）。
		item["checked_in"] = st.CheckedIn && st.DIDCheckedIn
		item["checked_in_history"] = st.CheckedIn
		item["did_checked_in"] = st.DIDCheckedIn
		item["credits"] = st.Credits
		item["extra_credits"] = st.ExtraCredits
		item["message"] = st.Message
		out = append(out, item)
	}
	return map[string]any{"accounts": out}, nil
}

// CheckinAll 遍历 trae 的所有账号各签一次（现在的 Checkin 只签第一个账号）。
// 返回每家账号的结果列表，供巡检/手动触发使用。
func (m *Module) CheckinAll(ctx context.Context) ([]map[string]any, error) {
	accs := m.accounts("")
	out := make([]map[string]any, 0, len(accs))
	for i, a := range accs {
		if a == nil || a.store == nil {
			continue
		}
		item := map[string]any{"uid": a.uid, "label": a.label}
		if i > 0 {
			// 账号间节流（wb2api checkinAccountDelay 口径）
			select {
			case <-ctx.Done():
				item["status"] = "canceled"
				out = append(out, item)
				return out, nil
			case <-time.After(800 * time.Millisecond):
			}
		}
		claimed, st, err := a.store.CheckinAndReport(ctx)
		if err != nil {
			item["status"] = "failed"
			item["error"] = err.Error()
			out = append(out, item)
			continue
		}
		switch {
		case st == nil:
			item["status"] = "failed"
			item["message"] = "无签到状态"
		case !st.Enable:
			item["status"] = "no_task"
			item["message"] = "该账号/区域未开放签到"
		case claimed:
			item["status"] = "ok"
			item["message"] = fmt.Sprintf("签到成功 +%d 积分", st.Credits)
		default:
			item["status"] = "already"
			item["message"] = "今日已签到"
		}
		out = append(out, item)
	}
	return out, nil
}
