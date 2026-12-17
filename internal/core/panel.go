package core

import (
	"encoding/json"
	"net/http"
	"time"
)

// 空网关自带的面板与状态接口：只展示四个功能分区（登录/签到/反代/查询模型余额）
// 的接入情况，不含任何渠道实现。

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func agentView(a *Agent) map[string]any {
	return map[string]any{
		"id": a.ID, "name": a.Name, "model_prefix": a.ModelPrefix,
		"regions": a.Regions, "zones": a.Zones(),
	}
}

// RegisterGatewayRoutes 注册网关自身路由（健康、模块/分区总览、面板）。
func RegisterGatewayRoutes(mux *http.ServeMux, reg *Registry, started time.Time) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "k7m3p-gateway"})
	})

	// 四个功能分区的总览：每个 agent 的每个分区是否已接入模块。
	mux.HandleFunc("GET /panel/api/overview", func(w http.ResponseWriter, r *http.Request) {
		agents := []map[string]any{}
		for _, a := range reg.All() {
			agents = append(agents, agentView(a))
		}
		filled := 0
		total := 0
		for _, a := range reg.All() {
			for _, z := range a.Zones() {
				total++
				if z.Filled {
					filled++
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "uptime_sec": int(time.Since(started).Seconds()),
			"zones": Zones, "zone_labels": zoneLabels,
			"agents": agents, "filled": filled, "total": total,
		})
	})

	// 单 agent 的四分区详情
	mux.HandleFunc("GET /panel/api/agents/{id}/zones", func(w http.ResponseWriter, r *http.Request) {
		a, ok := reg.Get(r.PathValue("id"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown agent"})
			return
		}
		writeJSON(w, http.StatusOK, agentView(a))
	})

	mux.HandleFunc("GET /panel/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(panelHTML))
	})
}

const panelHTML = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Gateway</title>
<style>
body{font-family:system-ui,sans-serif;margin:0;background:#0f1115;color:#e6e6e6}
header{padding:14px 16px;background:#181b22;border-bottom:1px solid #2a2e39}
h1{font-size:17px;margin:0}
.dim{color:#9aa4b2;font-size:12px}
.card{margin:12px 16px;padding:12px;border:1px solid #2a2e39;border-radius:10px;background:#161a21}
table{border-collapse:collapse;width:100%;font-size:13px}
td,th{padding:8px 8px;border-bottom:1px solid #2a2e39;text-align:left}
th{color:#9aa4b2;font-weight:500;font-size:12px}
.on{color:#4ade80}.off{color:#f87171}
.badge{display:inline-block;padding:2px 8px;border-radius:10px;font-size:12px}
.badge.on{background:#12341f;border:1px solid #2e7d32}
.badge.off{background:#2a1515;border:1px solid #5c2b2b}
</style></head><body>
<header><h1>Gateway · 四个功能分区</h1><div class="dim" id="ver">加载中…</div></header>
<div class="card"><div id="sum" class="dim"></div><div id="grid">加载中…</div></div>
<script>
const ZL = {login:'登录', checkin:'签到', relay:'反代', quota:'查询模型余额'};
async function load(){
  const d = await (await fetch('/panel/api/overview')).json();
  document.getElementById('ver').textContent = 'uptime ' + d.uptime_sec + 's';
  document.getElementById('sum').textContent = '已接入分区 ' + d.filled + ' / ' + d.total;
  const agents = d.agents || [];
  if(!agents.length){ document.getElementById('grid').innerHTML = '<span class="dim">尚未注册 agent</span>'; return; }
  let h = '<table><tr><th>Agent</th><th>模型前缀</th>' + d.zones.map(z => '<th>'+ZL[z]+'</th>').join('') + '</tr>';
  for(const a of agents){
    h += '<tr><td>'+a.name+'<div class="dim">'+a.id+'</div></td><td class="dim">'+a.model_prefix+'</td>';
    for(const z of a.zones){
      h += '<td><span class="badge '+(z.filled?'on':'off')+'">'+(z.filled?'已接入':'未接入')+'</span></td>';
    }
    h += '</tr>';
  }
  h += '</table>';
  document.getElementById('grid').innerHTML = h;
}
load(); setInterval(load, 5000);
</script></body></html>`
