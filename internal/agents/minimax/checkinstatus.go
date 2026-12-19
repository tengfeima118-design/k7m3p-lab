package minimax

import (
	"context"
	"fmt"
	"time"
)

// CheckinStatus 实现 core.CheckinStatuser：只读查 minimax 签到面板（不触发签到）。
// 走 Client.QuerySignin（GET /minimax-cloud/api/v1/signin/status）。
func (m *Module) CheckinStatus(ctx context.Context) (any, error) {
	f, err := m.load()
	if err != nil {
		return nil, err
	}
	if len(f.Accounts) == 0 {
		return map[string]any{"accounts": 0, "note": "没有 minimax 账号（请先登录）"}, nil
	}
	out := make([]map[string]any, 0, len(f.Accounts))
	for _, a := range f.Accounts {
		if a == nil || a.AccessToken == "" {
			continue
		}
		item := map[string]any{"uid": a.UserID, "label": a.Label, "region": NormalizeRegion(a.Region)}
		_ = m.ensureFresh(ctx, a)
		st, err := m.clientFor(a).QuerySignin(ctx, credsOfAcc(a))
		if err != nil {
			item["error"] = err.Error()
			out = append(out, item)
			continue
		}
		item["claimed_today"] = st.Claimed
		if st.Today != nil {
			item["today_day_no"] = st.Today.DayNo
			item["today_points"] = st.Today.Points
			item["today_status"] = st.Today.Status // 3=已领 1=未领
		}
		out = append(out, item)
	}
	return map[string]any{"accounts": out}, nil
}

// CheckinAll 遍历 minimax 所有账号各签一次（原 Checkin 只签第一个账号）。
func (m *Module) CheckinAll(ctx context.Context) ([]map[string]any, error) {
	f, err := m.load()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	i := 0
	for _, a := range f.Accounts {
		if a == nil || a.AccessToken == "" {
			continue
		}
		item := map[string]any{"uid": a.UserID, "label": a.Label, "region": NormalizeRegion(a.Region)}
		if i > 0 {
			select {
			case <-ctx.Done():
				item["status"] = "canceled"
				out = append(out, item)
				return out, nil
			case <-time.After(800 * time.Millisecond):
			}
		}
		i++
		_ = m.ensureFresh(ctx, a)
		cl := m.clientFor(a)
		cred := credsOfAcc(a)
		st, err := cl.QuerySignin(ctx, cred)
		if err != nil {
			item["status"] = "failed"
			item["error"] = err.Error()
			out = append(out, item)
			continue
		}
		if st.Claimed {
			item["status"] = "already"
			item["message"] = "今日已签到"
			out = append(out, item)
			continue
		}
		res, err := cl.ClaimSignin(ctx, cred)
		if err != nil {
			item["status"] = "failed"
			item["error"] = err.Error()
			out = append(out, item)
			continue
		}
		switch res.Phase {
		case "claimed":
			item["status"] = "ok"
			item["message"] = res.Msg
		case "already":
			item["status"] = "already"
			item["message"] = res.Msg
		default:
			item["status"] = "failed"
			item["message"] = res.Msg
		}
		out = append(out, item)
	}
	return out, nil
}

var _ = fmt.Sprintf
