package minimax

import "strings"

// 官方模型描述 / 上下文（取自 platform.minimaxi.com 官方文档，2026-12-21 现场拉取）。
//
// 来源：
//   - 模型列表：platform.minimaxi.com/docs/faq/models.md（每个模型的中文描述）
//   - 模型对比：platform.minimaxi.com/docs/guides/text-models-matrix.md
//     （上下文 1M；输出默认 128K / 最大 256K 或 512K）
//   - 定价：platform.minimaxi.com 定价页（见 officialPrice）
//
// 为什么静态：上游 /models 只给 id/name/context/output，**不给描述**。
// 这里补的是官方原文（不编造），并在 Description 末尾标注来源为“官方”。
var officialDesc = map[string]string{
	"MiniMax-M4":             "2.74T 总参数原生多模态开源旗舰模型，支持 1M 上下文，长程编码能力全面进阶",
	"MiniMax-M4-Highspeed":   "MiniMax-M4 高速版，同等效果，输出速度约 2~3 倍，仅对按量付费开放",
	"MiniMax-Internal-Model": "保留了部分领域最前沿能力的内部模型",
	"MiniMax-M3.1-Flash":     "原生多模态、1M 上下文的 Frontier Coding 模型，思考深度可调",
	"MiniMax-M3":             "原生多模态、1M 上下文的 Frontier Coding 模型",
	"DeepSeek-Flash":         "DeepSeek V4.1 Flash（1214）三方模型，支持 1M 上下文与图文输入、可开关思考",
}

// officialCtx 官方「上下文 / 输出」：上下文 1M 是官方标称值。
// 注意：上游 /models 返回的 context 是 400000 或 512000（不是 1M），以哪个显示需要选。
// 这里返回官方标称，仅用于备注（Note），不覆盖上游 context_window。
var officialCtx = map[string]struct {
	Context int64 // 官方标称上下文
	DefOut  int64 // 默认输出
	MaxOut  int64 // 最大输出
}{
	"MiniMax-M4":             {1_000_000, 128_000, 256_000},
	"MiniMax-M4-Highspeed":   {1_000_000, 128_000, 256_000},
	"MiniMax-Internal-Model": {1_000_000, 128_000, 256_000},
	"MiniMax-M3.1-Flash":     {1_000_000, 128_000, 512_000},
	"MiniMax-M3":             {1_000_000, 128_000, 512_000},
	"DeepSeek-Flash":         {1_000_000, 128_000, 384_000},
}

// officialRetired 官方已下线的模型（来自 models.md 的「已下线与停开模型」）。
//
// 官方注明：MiniMax-M2.5、M2.7 系列自 2026-11-18 起正式下线；
// M Plan / Token Plan 用户会被路由到 M3.1-Flash，原模型名保留作兼容入口。
// 这些名字上游目录可能还返回（实测 remote 里有 minimax-m2.7），但已不可用。
var officialRetired = map[string]bool{
	"minimax-m2.7":           true,
	"MiniMax-M2.7":           true,
	"minimax-m2.7-highspeed": true,
	"MiniMax-M2.7-highspeed": true,
	"minimax-m2.5":           true,
	"MiniMax-M2.5":           true,
	"minimax-m2.5-highspeed": true,
	"MiniMax-M2.5-highspeed": true,
}

// OfficialDesc 返回官方中文描述（没有则空串）。
func OfficialDesc(id string) string { return officialDesc[id] }

// IsOfficialRetired 该模型是否已被官方下线。
func IsOfficialRetired(id string) bool {
	if officialRetired[id] {
		return true
	}
	// 大小写不敏感兜底
	for k := range officialRetired {
		if strings.EqualFold(k, id) {
			return true
		}
	}
	return false
}

// officialCtxNote 返回官方上下文/输出的备注文本（没有则空串）。
func officialCtxNote(id string, upstreamCtx int64) string {
	c, ok := officialCtx[id]
	if !ok {
		return ""
	}
	note := "官方标称上下文 1M"
	if upstreamCtx > 0 && upstreamCtx != c.Context {
		note = "官方标称上下文 1M（上游 /models 返回 " + itoa64(upstreamCtx) + "）"
	}
	return note
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [24]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
