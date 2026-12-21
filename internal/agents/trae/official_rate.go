package trae

// officialRate 官方「积分消耗速度（倍率）」表。
//
// 来源：docs.trae.cn/ide_limited-time-discount-for-builtin-models.md
// （2026-12-21 现场拉取）。官方只公开了有折扣的这 6 个模型；
// 其余模型的倍率官方未公开 → 不编造，保持上游 remote 目录给的 consumption_rate。
//
// 值取「折扣前」的积分消耗速度（免费用户口径）：
//
//	Seed-2.2-Turbo            0.22（全时段 5 折后 0.11）
//	Seed-2.1-Turbo            0.4 （5 折后 0.2）
//	Seed-Code                 0.12（5 折后 0.06）
//	DeepSeek-V4.1-Flash-1214  0.12（闲时 0.06）
//	DeepSeek-V4.1-Flash       0.12（闲时 0.06）
//	DeepSeek-V4-Pro           0.72（闲时 0.36）
//
// 用 key = 上游 model id（traectl 的 ID，即 remote 目录里的 name）。
var officialRate = map[string]float64{
	"doubao-seed-2.2-turbo":    0.22,
	"Doubao-Seed-2.1-Turbo":    0.4,
	"Doubao-Seed-Code":         0.12,
	"deepseek-v4.1-flash-1214": 0.12,
	"deepseek-v4.1-flash":      0.12,
	"DeepSeek-V4-Pro-Official": 0.72,
}

// displayNameFix 官方显示名与上游 display_name 不一致时的修正。
//
// 实测 v7.12：上游 remote 目录给 step-5-preview 的 display_name 是 "Step-5"，
// 而官方 docs.trae.cn 内置模型页写的是 "Step-5-Preview"（同 id）。
var displayNameFix = map[string]string{
	"step-5-preview": "Step-5-Preview",
}

// OfficialRate 返回官方倍率（没有则 ok=false）。
func OfficialRate(id string) (float64, bool) {
	r, ok := officialRate[id]
	return r, ok
}

// FixDisplayName 修正显示名（没有则原样返回）。
func FixDisplayName(id, name string) string {
	if n, ok := displayNameFix[id]; ok {
		return n
	}
	return name
}
