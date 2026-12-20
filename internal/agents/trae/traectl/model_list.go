package traectl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// 动态拉官方模型目录。
//
// 为什么必须动态：w7 之前只用 DefaultCatalog（硬编码兜底表），对 docs.trae.cn
// 内置模型页核实发现两者已经大幅偏离（官方有 GLM-5.4、DeepSeek-V4.1-Flash-1214、
// MiniMax-M4/M4-Highspeed、Kimi-K3.1-Pro、Step-5-Preview、Qwen4-Max 等，
// 硬编码表里都没有，反而留着官方已下线的 Doubao-Seed-2.1-Pro、glm-5.2 等）。
//
// 协议事实（对照第三方独立实现 shuishuipingan/trae2api-hub 的 trae_client.py）：
//   - 端点：POST {core}/api/ide/v1/model_list
//   - **请求体必须是 {"type":"chat"}**。空对象 {} 会被上游拒绝：
//     HTTP 400 {"code":4001,"message":"...the param is invalid..."}（实测日志）
//   - 响应：{"model_configs":[{name, display_name, context_window_size,
//     consumption_rate 在 features 里, status, selectable, ...}]}
//   - INTL：该接口返回 403 "no schema found"，官方国际版没有再分派这个端点，
//     此时直接跳过（返回 nil），由调用方回退本地目录。
//
// core = https://trae-api-cn.mchost.guru（CN） / https://core-normal.traeapi.us（INTL）

// ModelListEntry 是 model_list 返回的一个模型条目（官方字段的子集）。
type ModelListEntry struct {
	ID            string
	Display       string
	ContextWindow int64
	Rate          float64
	Enabled       bool
}

// FetchModelList 拉官方模型目录。
//
// 返回值：成功返回条目列表；国际版（该端点不可用）返回 (nil, nil)；
// 其它失败返回 error。
func (s *Store) FetchModelList(ctx context.Context) ([]ModelListEntry, error) {
	cred, machineID, deviceID := s.Snapshot()
	if cred.Token == "" {
		return nil, fmt.Errorf("traectl: 无 access token，无法拉模型列表")
	}
	// 国际版：/api/ide/v1/model_list 返回 403 "no schema found"（trae2api-hub 实测）。
	// 直接跳过，不记错误，由调用方回退本地目录。
	if s.Product.Edition == EditionIntl {
		return nil, nil
	}
	host := s.modelListBase()
	body := []byte(`{"type":"chat"}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+"/api/ide/v1/model_list", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	h := map[string]string{
		"X-App-Id":           chatAppID,
		"x-plugin-channel":   "icube-ai",
		"x-ide-version-code": "20260212",
		"x-ide-token":        cred.Token,
		"Authorization":      "Cloud-IDE-JWT " + cred.Token,
		"Content-Type":       "application/json",
		"Accept":             "application/json",
		"User-Agent":         "Trae CN/3.4.3",
		"X-Device-Id":        deviceID,
		"X-Machine-Id":       machineID,
		"X-Request-Id":       newUUID(),
	}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	cl := s.httpClient()
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("traectl: model_list HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	var out struct {
		ModelConfigs []map[string]any `json:"model_configs"`
		Models       []map[string]any `json:"models"`
		Data         []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("traectl: 解析 model_list: %w", err)
	}
	raws := out.ModelConfigs
	if len(raws) == 0 {
		raws = out.Models
	}
	if len(raws) == 0 {
		raws = out.Data
	}
	var entries []ModelListEntry
	seen := map[string]bool{}
	for _, m := range raws {
		e, ok := parseModelListEntry(m)
		if !ok || seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("traectl: model_list 返回空（响应：%s）", truncate(string(raw), 200))
	}
	// 过滤掉官方标为不可用的模型（status=false 或 selectable=false）。
	// 如果全被过滤掉就不过滤（宁可留着也不要空列表）。
	filtered := make([]ModelListEntry, 0, len(entries))
	for _, e := range entries {
		if e.Enabled {
			filtered = append(filtered, e)
		}
	}
	if len(filtered) > 0 {
		entries = filtered
	}
	return entries, nil
}

// parseModelListEntry 把一个 model_configs 里的对象整成 ModelListEntry。
//
// 字段口径对照 trae2api-hub trae_catalog.py normalize_model：
//   - name 是上游 chat 请求用的 id；display_name 是 UI 显示名
//   - 上下文窗口：context_window_size.{default,max} 或 context_window_tokens.{dev,max}
//   - 倍率：features.consumption_rate.data.rate
//   - enabled：status 为真且 selectable 不为 false
func parseModelListEntry(m map[string]any) (ModelListEntry, bool) {
	name := asStr(m["name"])
	if name == "" {
		name = asStr(m["id"])
	}
	if name == "" {
		return ModelListEntry{}, false
	}
	e := ModelListEntry{ID: name, Display: asStr(m["display_name"]), Enabled: true}

	if cws, ok := m["context_window_size"].(map[string]any); ok {
		e.ContextWindow = asInt64(firstAny(cws["default"], cws["max"]))
	}
	if e.ContextWindow == 0 {
		if cwt, ok := m["context_window_tokens"].(map[string]any); ok {
			e.ContextWindow = asInt64(firstAny(cwt["dev"], cwt["max"]))
		}
	}
	if e.ContextWindow == 0 {
		e.ContextWindow = asInt64(m["context_window"])
	}
	if feats, ok := m["features"].(map[string]any); ok {
		if cr, ok := feats["consumption_rate"].(map[string]any); ok {
			if data, ok := cr["data"].(map[string]any); ok {
				e.Rate = asFloat(data["rate"])
			}
		}
	}
	if e.Rate == 0 {
		e.Rate = asFloat(m["consumption_rate"])
	}
	// status / selectable：任一明确为 false 就视为不可用。
	if v, ok := m["status"].(bool); ok && !v {
		e.Enabled = false
	}
	if v, ok := m["selectable"].(bool); ok && !v {
		e.Enabled = false
	}
	return e, true
}

func asStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func asFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	}
	return 0
}

func asInt64(v any) int64 {
	return int64(asFloat(v))
}

func firstAny(vals ...any) any {
	for _, v := range vals {
		if v != nil {
			return v
		}
	}
	return nil
}

// modelListBase 按产品选 core host（CN: trae-api-cn.mchost.guru / INTL: core-normal.traeapi.us）。
func (s *Store) modelListBase() string {
	if s.Product.Edition == EditionIntl {
		return "https://core-normal.traeapi.us"
	}
	return DefaultChatBase
}

// 带缓存的模型列表（30 分钟），失败回退 nil。
var (
	modelListCacheAt time.Time
	modelListCache   []ModelListEntry
	// modelListLastErr 最近一次拉取失败原因（供上层记面板日志）。
	modelListLastErr error
)

// ModelListLastErr 返回最近一次 model_list 拉取的错误（成功或未尝试时为 nil）。
func ModelListLastErr() error { return modelListLastErr }

// CachedModelList 拉模型列表并缓存（30 分钟）。失败返回 nil（调用方回退 DefaultCatalog）。
func (s *Store) CachedModelList(ctx context.Context) []ModelListEntry {
	if len(modelListCache) > 0 && time.Since(modelListCacheAt) < 30*time.Minute {
		return modelListCache
	}
	entries, err := s.FetchModelList(ctx)
	if err != nil || len(entries) == 0 {
		modelListLastErr = err
		return nil
	}
	modelListLastErr = nil
	modelListCache = entries
	modelListCacheAt = time.Now()
	return entries
}
