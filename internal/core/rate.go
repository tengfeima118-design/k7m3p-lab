package core

import (
	"regexp"
	"strconv"
	"strings"
)

// ParseRate 从 Description / credits 串里解析倍率：
//
//	"x0.79" / "倍率 x1.5" / "倍率 0.78" / "0.20x" → 对应数值
//
// 找不到返回 0（= 未知，排序时排最后）。
var rateRE = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)`)

func ParseRate(desc string) float64 {
	s := strings.ToLower(strings.TrimSpace(desc))
	if s == "" {
		return 0
	}
	// x 在数字前的写法：x0.79 / 倍率 x1.5 → 取 x 之后
	if i := strings.Index(s, "x"); i >= 0 {
		if after := s[i+1:]; rateRE.MatchString(strings.TrimSpace(after)) {
			s = after
		}
	}
	m := rateRE.FindString(s)
	if m == "" {
		return 0
	}
	f, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return 0
	}
	// 纯整数（无小数点）且看起来像「倍率 1」也接受；0 表示未知。
	if f <= 0 {
		return 0
	}
	return f
}
