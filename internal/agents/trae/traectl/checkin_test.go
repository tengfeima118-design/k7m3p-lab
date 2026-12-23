package traectl

import "testing"

// TestSignedTodayUsesDIDCheckedIn 锁住「今天签到」的判据。
//
// 实测原样（api.trae.cn /trae/api/v2/ug/checkin_credits/status，2026-12-23）：
//
//	{"checked_in":true,"did_checked_in":false,"credits":50,"extra_credits":100}
//
// 旧代码只看 CheckedIn，于是每天都判 already、从不 claim，
// trae 余额连续两天停在 1750，余额趋势里“今日获得”恒为 0。
func TestSignedTodayUsesDIDCheckedIn(t *testing.T) {
	cases := []struct {
		name string
		st   *CheckinStatus
		want bool
	}{
		{"nil", nil, false},
		{"只在历史上签过（今天没签）", &CheckinStatus{CheckedIn: true, DIDCheckedIn: false}, false},
		{"今天签了", &CheckinStatus{CheckedIn: true, DIDCheckedIn: true}, true},
		{"两个都没签", &CheckinStatus{CheckedIn: false, DIDCheckedIn: false}, false},
		{"只有 did 标记", &CheckinStatus{CheckedIn: false, DIDCheckedIn: true}, false},
	}
	for _, c := range cases {
		if got := SignedToday(c.st); got != c.want {
			t.Errorf("%s: SignedToday = %v，期望 %v", c.name, got, c.want)
		}
	}
}
