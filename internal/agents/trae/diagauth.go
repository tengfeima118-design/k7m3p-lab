package trae

import (
	"context"
	"errors"
)

// DiagAuth 实现 core.AuthProvider：给出当前账号的 chat 鉴权头（仅本机 MCP
// http_probe 用，拿真 token 打任意上游端点看返回）。
//
// 返回的头与 traectl.Client 发出的完全一致（同一套常量），不是另写一份。
func (m *Module) DiagAuth(ctx context.Context) (map[string]string, error) {
	acc := m.pick("")
	if acc == nil {
		return nil, errors.New("trae 没有账号（请先登录）")
	}
	cred, machineID, deviceID := acc.store.Snapshot()
	if cred.Token == "" {
		return nil, errors.New("trae 账号没有 token")
	}
	base := chatBaseOf(acc.product)
	out := map[string]string{
		"base":                 base,
		"Authorization":        "Cloud-IDE-JWT " + cred.Token,
		"X-Cloudide-Token":     cred.Token,
		"x-uid":                cred.UserID,
		"x-app-id":             "6eefa01c-1036-4c7e-9ca5-d891f63bfcd8",
		"x-device-id":          deviceID,
		"x-machine-id":         machineID,
		"x-ide-version":        "3.4.3",
		"x-ide-version-code":   "20260901",
		"x-device-type":        "windows",
		"x-os-version":         "Windows 10",
		"request-traffic-type": "prod",
		"User-Agent":           "node-fetch/1.0 (+https://github.com/bitinn/node-fetch)",
		"Content-Type":         "application/json",
		"Accept":               "text/event-stream",
		// 模型目录那条链路用的头（同一个 token，另一组头）：
		"x-plugin-channel":      "icube-ai",
		"x-ide-token":           cred.Token,
		"X-App-Id":              "6eefa01c-1036-4c7e-9ca5-d891f63bfcd8",
		"X-Device-Id":           deviceID,
		"X-Machine-Id":          machineID,
		"model_list_User-Agent": "Trae CN/3.4.3",
	}
	return out, nil
}
