package deveco

import (
	"context"
	"time"
)

// CheckinStatus 实现 core.CheckinStatuser：deveco 没有签到体系（额度每日 00:00 自动重置）。
// 不打上游，直接返回 no_task —— 与 Checkin() 的语义一致。
func (m *Module) CheckinStatus(ctx context.Context) (any, error) {
	return map[string]any{
		"no_checkin": true,
		"message":    "DevEco 无签到（额度每日 00:00 自动重置）",
		"at":         time.Now(),
	}, nil
}
