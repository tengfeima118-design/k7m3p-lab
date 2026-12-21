package traectl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// 动态拉官方模型目录。
//
// 为什么必须动态：w7 之前只用 DefaultCatalog（硬编码兜底表），对 docs.trae.cn
// 内置模型页核实发现两者已经大幅偏离（官方有 GLM-5.4、DeepSeek-V4.1-Flash-1214、
// MiniMax-M4/M4-Highspeed、Kimi-K3.1-Pro、Step-5-Preview、Qwen4-Max 等，
// 硬编码表里都没有，反而留着官方已下线的 Doubao-Seed-2.1-Pro、glm-5.2 等）。
//
// 两条端点，按权威度排序（对照 shuishuipingan/trae2api-hub trae_client.py）：
//
//  1. 主：GET {core}/api/remote/v1/models?functions=chat_v3,builder_v3,builder
//     官方 UI 真正用的目录，带 display_name / context_window_size /
//     context_window_tokens / features.consumption_rate.data.rate / status /
//     selectable。响应：
//       {"code":0,"data":{"list":[{"function":"chat_v3","models":[{...}]}]}}
//  2. 兜底：POST {core}/api/ide/v1/model_list，体 {"type":"chat"}
//     实测（v7.11 装机）只回 5 个老模型（seed_m8 / deepseek-R1 / deepseek-V3
//     ...）且无窗口/倍率，不能当唯一来源。
//     （空对象 {} 会被拒：HTTP 400 {"code":4001,"message":"...the param is invalid..."}）
//
// INTL：model_list 返回 403 "no schema found"（trae2api-hub 注释），
// 所以国际版只走主接口（域名 core-normal.traeapi.us / core-normal.trae.ai）。
//
// core = https://trae-api-cn.mchost.guru（CN） / https://core-normal.traeapi.us（INTL）

// ModelListEntry 是目录返回的一个模型条目（官方字段的子集）。
type ModelListEntry struct {
	ID            string
	Display       string
	ContextWindow int64
	Rate          float64
	Enabled       bool
	// Thinking 是否支持思考；Efforts 可选档位；DefaultEffort 默认档位。
	// 来源：官方目录的 reasoning_effort_config（support_thinking/options/default_level）。
	Thinking      bool
	Efforts       []string
	DefaultEffort string
}

// modelListFns 是远端目录请求的分组（与官方 UI 的 chat 面一致，
// 见 trae2api-hub trae_client.py 的 REMOTE_MODEL_FUNCTIONS）。
var modelListFns = []string{"chat_v3", "builder_v3", "builder"}

// FetchModelList 拉官方模型目录：先主接口（remote models），失败再用 model_list 兜底。
func (s *Store) FetchModelList(ctx context.Context) ([]ModelListEntry, error) {
	cred, _, _ := s.Snapshot()
	if cred.Token == "" {
		return nil, fmt.Errorf("traectl: 无 access token，无法拉模型列表")
	}
	entries, err := s.fetchRemoteModels(ctx)
	if err == nil && len(entries) > 0 {
		modelListSource = "remote/v1/models"
		modelListLegacyNote = ""
		return entries, nil
	}
	remoteErr := err
	if s.Product.Edition == EditionIntl {
		// 国际版 model_list 403 no schema found，不再打它。
		if remoteErr != nil {
			return nil, fmt.Errorf("traectl: remote models 拉取失败（国际版无 model_list 兜底）: %w", remoteErr)
		}
		return nil, nil
	}
	entries2, err2 := s.fetchModelListLegacy(ctx)
	if err2 == nil && len(entries2) > 0 {
		modelListSource = "ide/v1/model_list"
		modelListLegacyNote = fmt.Sprintf("remote models 不可用(%v)，回退 ide/v1/model_list（%d 个，通常只有几个老模型）", remoteErr, len(entries2))
		return entries2, nil
	}
	if remoteErr != nil && err2 != nil {
		return nil, fmt.Errorf("traectl: remote models 失败(%v)；model_list 也失败(%v)", remoteErr, err2)
	}
	if remoteErr != nil {
		return nil, fmt.Errorf("traectl: remote models 失败: %w", remoteErr)
	}
	return nil, err2
}

// modelListHeaders 构造 IDE 数据面请求头（remote models 与 model_list 共用）。
func (s *Store) modelListHeaders(cred Credentials, machineID, deviceID string) map[string]string {
	ua := "Trae CN/3.4.3"
	if s.Product.Edition == EditionIntl {
		ua = "Trae/3.6.2"
	}
	return map[string]string{
		"X-App-Id":           chatAppID,
		"x-plugin-channel":   "icube-ai",
		"x-ide-version-code": "20260212",
		"x-ide-token":        cred.Token,
		"Authorization":      "Cloud-IDE-JWT " + cred.Token,
		"Content-Type":       "application/json",
		"Accept":             "application/json",
		"User-Agent":         ua,
		"X-Device-Id":        deviceID,
		"X-Machine-Id":       machineID,
		"X-Request-Id":       newUUID(),
	}
}

// remoteOrigins 返回主接口可选 host（INTL 多核心域名兜底，CN 单域名）。
func (s *Store) remoteOrigins() []string {
	if s.baseOverride != "" {
		return []string{s.baseOverride}
	}
	if s.Product.Edition == EditionIntl {
		return []string{"https://core-normal.traeapi.us", "https://core-normal.trae.ai"}
	}
	return []string{DefaultChatBase}
}

// fetchRemoteModels 走官方 UI 目录接口 GET {core}/api/remote/v1/models。
func (s *Store) fetchRemoteModels(ctx context.Context) ([]ModelListEntry, error) {
	cred, machineID, deviceID := s.Snapshot()
	q := url.Values{}
	q.Set("functions", joinComma(modelListFns))
	cl := s.httpClient()
	var lastErr error
	for _, origin := range s.remoteOrigins() {
		u := origin + "/api/remote/v1/models?" + q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			lastErr = err
			continue
		}
		for k, v := range s.modelListHeaders(cred, machineID, deviceID) {
			req.Header.Set(k, v)
		}
		resp, err := cl.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
			lastErr = fmt.Errorf("remote models HTTP %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("remote models HTTP %d: %s", resp.StatusCode, truncate(string(raw), 600))
			continue
		}
		entries, perr := parseRemoteModels(raw)
		if perr != nil {
			lastErr = perr
			continue
		}
		return entries, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("remote models 无可用 host")
	}
	return nil, lastErr
}

// parseRemoteModels 解析 {"code":0,"data":{"list":[{"function":..,"models":[...]}]}}。
//
// 口径照 trae_client.py _parse_remote_models / trae_catalog.py normalize_model：
// 按 modelListFns 顺序合并分组，同名模型先出现的分组优先。
func parseRemoteModels(raw []byte) ([]ModelListEntry, error) {
	var doc struct {
		Code *int `json:"code"`
		Data *struct {
			List []struct {
				Function string           `json:"function"`
				Models   []map[string]any `json:"models"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("解析 remote models: %w（响应：%s）", err, truncate(string(raw), 600))
	}
	if doc.Code != nil && *doc.Code != 0 {
		return nil, fmt.Errorf("remote models code=%d（响应：%s）", *doc.Code, truncate(string(raw), 600))
	}
	if doc.Data == nil || len(doc.Data.List) == 0 {
		return nil, fmt.Errorf("remote models 返回空（响应：%s）", truncate(string(raw), 600))
	}
	byFn := map[string][]map[string]any{}
	for _, g := range doc.Data.List {
		if _, dup := byFn[g.Function]; dup {
			continue
		}
		byFn[g.Function] = g.Models
	}
	var entries []ModelListEntry
	seen := map[string]bool{}
	for _, fn := range modelListFns {
		for _, m := range byFn[fn] {
			e, ok := parseModelListEntry(m)
			if !ok || seen[e.ID] {
				continue
			}
			seen[e.ID] = true
			entries = append(entries, e)
		}
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("remote models 没有可解析条目（响应：%s）", truncate(string(raw), 600))
	}
	return entries, nil
}

func joinComma(xs []string) string {
	out := ""
	for i, x := range xs {
		if i > 0 {
			out += ","
		}
		out += x
	}
	return out
}

// fetchModelListLegacy 兜底：POST {core}/api/ide/v1/model_list 体 {"type":"chat"}。
func (s *Store) fetchModelListLegacy(ctx context.Context) ([]ModelListEntry, error) {
	cred, machineID, deviceID := s.Snapshot()
	host := DefaultChatBase
	body := []byte(`{"type":"chat"}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+"/api/ide/v1/model_list", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range s.modelListHeaders(cred, machineID, deviceID) {
		req.Header.Set(k, v)
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model_list HTTP %d: %s", resp.StatusCode, truncate(string(raw), 600))
	}
	var out struct {
		ModelConfigs []map[string]any `json:"model_configs"`
		Models       []map[string]any `json:"models"`
		Data         []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析 model_list: %w", err)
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
		return nil, fmt.Errorf("model_list 返回空（响应：%s）", truncate(string(raw), 600))
	}
	// 只过滤明确不可用的（status=false / selectable=false）；全被滤掉就不过滤。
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

// parseModelListEntry 把一个模型对象整成 ModelListEntry。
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
	// 思考档位（官方目录 reasoning_effort_config）：
	//   {"support_thinking":true,"options":["light","high","extra_high"],"default_level":"extra_high"}
	// 实测（2026-12-21）remote 目录里 kimi-k3 / Doubao-Seed-Code 等有此字段，部分模型为 null。
	if rec, ok := m["reasoning_effort_config"].(map[string]any); ok && rec != nil {
		if v, ok := rec["support_thinking"].(bool); ok {
			e.Thinking = v
		}
		if opts, ok := rec["options"].([]any); ok {
			for _, o := range opts {
				if s, ok := o.(string); ok && s != "" {
					e.Efforts = append(e.Efforts, s)
				}
			}
		}
		e.DefaultEffort = asStr(rec["default_level"])
	}
	// 有的模型只在顶层 thinking_enable 里表达（布尔）。
	if !e.Thinking {
		if v, ok := m["thinking_enable"].(bool); ok && v {
			e.Thinking = true
		}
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

// 带缓存的模型列表（30 分钟），失败回退 nil。
var (
	modelListCacheAt time.Time
	modelListCache   []ModelListEntry
	// modelListLastErr 最近一次拉取失败原因（供上层记面板日志）。
	modelListLastErr error
	// modelListSource 最近一次成功来源（remote/v1/models 或 ide/v1/model_list）。
	modelListSource string
	// modelListLegacyNote 走了 legacy 兜底时的说明（供上层记 warn 日志）。
	modelListLegacyNote string
)

// ModelListLegacyNote 返回走了 legacy 兜底时的说明（否则空串）。
func ModelListLegacyNote() string { return modelListLegacyNote }

// ModelListLastErr 返回最近一次模型目录拉取的错误（成功或未尝试时为 nil）。
func ModelListLastErr() error { return modelListLastErr }

// ModelListSource 返回最近一次成功拉取的来源（诊断用）。
func ModelListSource() string { return modelListSource }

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
