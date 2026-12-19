package workbuddy

import (
	"context"
	"encoding/json"
	"strings"
)

// CheckinStatus 实现 core.CheckinStatuser：只读查 workbuddy 签到活动状态。
// 走 cl.CheckinStatus()（POST {billing}/v2/billing/meter/checkin-activity-status，只读）。
func (m *Module) CheckinStatus(ctx context.Context) (any, error) {
	accs := m.loadAccounts()
	if len(accs) == 0 {
		return map[string]any{"accounts": 0, "note": "没有 workbuddy 账号（请先登录）"}, nil
	}
	out := make([]map[string]any, 0, len(accs))
	for _, a := range accs {
		if a == nil {
			continue
		}
		item := map[string]any{"uid": a.UID, "region": a.Region}
		if a.Region == "global" {
			item["status"] = "no_task"
			item["message"] = "国际版无签到"
			out = append(out, item)
			continue
		}
		stRes, err := m.clientFor(a).CheckinStatus()
		if err != nil {
			item["error"] = err.Error()
			out = append(out, item)
			continue
		}
		var st struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
			Data struct {
				Active         bool    `json:"active"`
				TodayCheckedIn bool    `json:"today_checked_in"`
				StreakDays     int     `json:"streak_days"`
				TodayCredit    float64 `json:"today_credit"`
			} `json:"data"`
		}
		_ = json.Unmarshal(stRes.Raw, &st)
		if st.Code != 0 {
			item["error"] = strings.TrimSpace(st.Msg)
			out = append(out, item)
			continue
		}
		item["active"] = st.Data.Active
		item["checked_in"] = st.Data.TodayCheckedIn
		item["streak_days"] = st.Data.StreakDays
		item["today_credit"] = st.Data.TodayCredit
		out = append(out, item)
	}
	return map[string]any{"accounts": out}, nil
}
