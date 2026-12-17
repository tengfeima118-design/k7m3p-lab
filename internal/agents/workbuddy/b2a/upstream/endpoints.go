package upstream

import "strings"

// Endpoint 一套上游端点（中国/国际）。
// 取自 EchoPing07/Buddy-2API-Go 的 internal/config.Endpoint，只保留端点表
// （config 包其余部分依赖 x/crypto/bcrypt 与管理员配置，不需要）。
type Endpoint struct {
	Region   string // "cn" | "global"
	Name     string // "中国" | "国际"
	Upstream string // API 端点（也是 OAuth host）
	Domain   string // 默认 X-Domain
}

var endpoints = map[string]Endpoint{
	"cn": {
		Region:   "cn",
		Name:     "中国",
		Upstream: "https://copilot.tencent.com",
		Domain:   "www.codebuddy.cn",
	},
	"global": {
		Region:   "global",
		Name:     "国际",
		Upstream: "https://www.workbuddy.ai",
		Domain:   "www.workbuddy.ai",
	},
}

// EndpointOf 返回 region 对应端点，未知 region 回退中国。
func EndpointOf(region string) Endpoint {
	if ep, ok := endpoints[strings.TrimSpace(region)]; ok {
		return ep
	}
	return endpoints["cn"]
}

// Regions 返回合法 region 列表。
func Regions() []string { return []string{"cn", "global"} }
