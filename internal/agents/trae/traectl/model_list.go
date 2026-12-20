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

// 动态拉官方模型目录（照 ah5 internal/providers/trae/api.go 的 Models）。
//
// 为什么必须动态：gw7 原来只用 DefaultCatalog（硬编码兜底表），2026-12-20 对
// docs.trae.cn 内置模型页核实发现两者已经大幅偏离（官方有 GLM-5.4、
// DeepSeek-V4.1-Flash-1214、MiniMax-M4/M4-Highspeed、Kimi-K3.1-Pro、Step-5-Preview、
// Qwen4-Max 等，硬编码表里都没有，反而留着官方已下线的 Doubao-Seed-2.1-Pro、
// glm-5.2、kimi-k2.8-preview 等）。
//
// 端点（ah5 实测）：POST {core}/api/ide/v1/model_list  body {}
// core = https://trae-api-cn.mchost.guru（CN） / https://core-normal.traeapi.us（INTL）
//
// 响应形如 {data:[{name,id}], models:[{name}]}（ah5 就按这个解）。
func (s *Store) FetchModelList(ctx context.Context) ([]string, error) {
	cred, machineID, deviceID := s.Snapshot()
	if cred.Token == "" {
		return nil, fmt.Errorf("traectl: 无 access token，无法拉模型列表")
	}
	host := s.modelListBase()
	body := []byte("{}")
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
		Data []struct {
			Name string `json:"name"`
			ID   string `json:"id"`
		} `json:"data"`
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("traectl: 解析 model_list: %w", err)
	}
	var ids []string
	seen := map[string]bool{}
	add := func(s string) {
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		ids = append(ids, s)
	}
	for _, d := range out.Data {
		if d.Name != "" {
			add(d.Name)
		} else {
			add(d.ID)
		}
	}
	for _, m := range out.Models {
		add(m.Name)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("traectl: model_list 返回空（响应：%s）", truncate(string(raw), 200))
	}
	return ids, nil
}

// modelListBase 按产品选 core host（CN: trae-api-cn.mchost.guru / INTL: core-normal.traeapi.us）。
func (s *Store) modelListBase() string {
	if s.Product.Edition == EditionIntl {
		return "https://core-normal.traeapi.us"
	}
	return DefaultChatBase
}

// CachedModelIDs 带缓存的模型列表（30 分钟），失败回退 nil。
var (
	modelListCacheAt time.Time
	modelListCache   []string
	// modelListLastErr 最近一次拉取失败原因（供上层记面板日志）。
	modelListLastErr error
)

// ModelListLastErr 返回最近一次 model_list 拉取的错误（成功或未尝试时为 nil）。
func ModelListLastErr() error { return modelListLastErr }

// CachedModelList 拉模型列表并缓存（30 分钟）。失败返回 nil（调用方回退 DefaultCatalog）。
func (s *Store) CachedModelList(ctx context.Context) []string {
	if len(modelListCache) > 0 && time.Since(modelListCacheAt) < 30*time.Minute {
		return modelListCache
	}
	ids, err := s.FetchModelList(ctx)
	if err != nil || len(ids) == 0 {
		modelListLastErr = err
		return nil
	}
	modelListCache = ids
	modelListCacheAt = time.Now()
	return ids
}
