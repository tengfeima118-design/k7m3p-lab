package core

import (
	"encoding/json"
	"net/http"
	"time"
)

// 空网关自带的最小面板：只显示网关状态与已注册模块，不含任何渠道逻辑。
// 后续模块可自行往 /panel/api/<id>/ 挂接口；面板 HTML 也由模块追加内容。

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// RegisterGatewayRoutes 注册网关自身路由（面板、健康、模块列表）。
func RegisterGatewayRoutes(mux *http.ServeMux, reg *Registry, started time.Time) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "k7m3p-gateway"})
	})
	mux.HandleFunc("GET /panel/api/overview", func(w http.ResponseWriter, r *http.Request) {
		mods := []map[string]any{}
		for _, m := range reg.All() {
			mods = append(mods, map[string]any{
				"id": m.ID(), "name": m.Name(), "caps": m.Caps(), "status": m.Status(),
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "uptime_sec": int(time.Since(started).Seconds()), "modules": mods,
		})
	})
	mux.HandleFunc("GET /panel/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(emptyPanelHTML))
	})
}

const emptyPanelHTML = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Gateway</title>
<style>
body{font-family:system-ui,sans-serif;margin:0;background:#0f1115;color:#e6e6e6}
header{padding:14px 16px;background:#181b22;border-bottom:1px solid #2a2e39}
h1{font-size:17px;margin:0}
.card{margin:12px 16px;padding:12px;border:1px solid #2a2e39;border-radius:10px;background:#161a21}
table{border-collapse:collapse;width:100%;font-size:13px}
td,th{padding:7px 8px;border-bottom:1px solid #2a2e39;text-align:left}
.dim{color:#9aa4b2;font-size:12px}
</style></head><body>
<header><h1>Gateway · 空网关</h1><div class="dim" id="ver">加载中…</div></header>
<div class="card"><h3>已注册模块</h3><div id="mods">加载中…</div></div>
<script>
async function load(){
  const r = await fetch('/panel/api/overview');
  const d = await r.json();
  document.getElementById('ver').textContent = 'uptime ' + d.uptime_sec + 's';
  const ms = d.modules || [];
  if(!ms.length){ document.getElementById('mods').innerHTML = '<span class="dim">还没有安装任何模块</span>'; return; }
  document.getElementById('mods').innerHTML = '<table><tr><th>ID</th><th>名称</th><th>能力</th></tr>' +
    ms.map(m => '<tr><td>'+m.id+'</td><td>'+m.name+'</td><td>'+(m.caps||[]).join('/')+'</td></tr>').join('') + '</table>';
}
load(); setInterval(load, 5000);
</script></body></html>`
