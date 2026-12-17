package core

import (
	"encoding/json"
	"net/http"
	"time"
)

// 网关自带的面板与状态接口：四个功能分区（登录/签到/反代/查询模型余额）的接入情况
// + 每个分区的实际操作入口（调用 /api/{agent}/... 统一接口）。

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
body{font-family:system-ui,sans-serif;margin:0;background:#0f1115;color:#e6e6e6;padding-bottom:24px}
header{padding:14px 16px;background:#181b22;border-bottom:1px solid #2a2e39;position:sticky;top:0;z-index:5}
h1{font-size:17px;margin:0}
.dim{color:#9aa4b2;font-size:12px}
.card{margin:12px 16px;padding:12px;border:1px solid #2a2e39;border-radius:10px;background:#161a21}
.agent-title{display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-bottom:8px}
.agent-title b{font-size:15px}
.badge{display:inline-block;padding:2px 8px;border-radius:10px;font-size:12px}
.badge.on{background:#12341f;border:1px solid #2e7d32;color:#4ade80}
.badge.off{background:#2a1515;border:1px solid #5c2b2b;color:#f87171}
.badge.reg{background:#1b2330;border:1px solid #2a3a52;color:#9ecbff}
.sec{border-top:1px solid #2a2e39;padding:10px 0 2px}
.sec h3{font-size:13px;margin:0 0 6px;color:#c7d0dc;font-weight:600}
.row{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
button{background:#22303f;color:#dbe7f3;border:1px solid #34495e;border-radius:8px;padding:7px 12px;font-size:13px}
button:active{background:#2c4157}
button:disabled{opacity:.5}
select,input,textarea{background:#0e1319;color:#e6e6e6;border:1px solid #2a3a52;border-radius:8px;padding:6px 8px;font-size:13px}
textarea{width:100%;box-sizing:border-box;min-height:56px}
input{min-width:120px}
.out{margin-top:6px;font-size:12px;white-space:pre-wrap;word-break:break-all}
.err{color:#f87171}.ok{color:#4ade80}
a{color:#7cc4ff}
pre{margin:6px 0 0;padding:8px;background:#0e1319;border:1px solid #222c38;border-radius:8px;font-size:12px;white-space:pre-wrap;word-break:break-all;max-height:220px;overflow:auto}
</style></head><body>
<header><h1>Gateway · 四个功能分区</h1><div class="dim" id="ver">加载中…</div></header>
<div id="cards"><div class="card dim">加载中…</div></div>
<script>
const ZL={login:'登录',checkin:'签到',relay:'反代',quota:'查询模型余额'};
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'"',"'":'&#39;'}[c];});}
async function api(method,path,body){
  const opt={method:method,headers:{'Content-Type':'application/json'}};
  if(body!==undefined) opt.body=JSON.stringify(body);
  let r,t,j;
  try{ r=await fetch(path,opt); t=await r.text(); }catch(e){ return {error:'网络错误: '+e}; }
  try{ j=JSON.parse(t); }catch(e){ j={raw:t}; }
  if(!r.ok && !j.error) j.error='HTTP '+r.status;
  return j;
}
function fmtTime(s){ if(!s) return ''; return s.replace('T',' ').slice(0,19); }

// ===== 登录 =====
const polls={};
async function startLogin(id){
  const rg=document.getElementById('rg-'+id).value;
  const out=document.getElementById('out-login-'+id);
  out.innerHTML='<span class="dim">正在获取授权链接…</span>';
  const r=await api('POST','/api/'+id+'/login/start',{region:rg});
  if(r.error){ out.innerHTML='<span class="err">'+esc(r.error)+'</span>'; return; }
  let h='';
  if(r.need_login_first){
    h+='<div>① 先打开登录页：<a href="'+esc(r.auth_url)+'" target="_blank" rel="noopener">'+esc(r.auth_url)+'</a></div>';
    if(r.auth_url2) h+='<div>② 登录成功会自动跳到授权页；已经登录过可直接打开：<a href="'+esc(r.auth_url2)+'" target="_blank" rel="noopener">'+esc(r.auth_url2)+'</a></div>';
  } else {
    h+='<div>授权链接：<a href="'+esc(r.auth_url)+'" target="_blank" rel="noopener">'+esc(r.auth_url)+'</a></div>';
    if(r.auth_url2) h+='<div>备用链接：<a href="'+esc(r.auth_url2)+'" target="_blank" rel="noopener">'+esc(r.auth_url2)+'</a></div>';
  }
  if(r.user_code) h+='<div>验证码：<b>'+esc(r.user_code)+'</b></div>';
  if(r.message) h+='<div class="dim">'+esc(r.message)+'</div>';
  h+='<div class="dim" id="poll-'+id+'">等待授权…（每 2.5 秒轮询）</div>';
  out.innerHTML=h;
  if(polls[id]) clearTimeout(polls[id]);
  const started=Date.now();
  (async function loop(){
    const el=document.getElementById('poll-'+id);
    if(!el) return;
    if(Date.now()-started>600000){ el.innerHTML='<span class="err">等待超时（10 分钟），请重新发起</span>'; return; }
    const p=await api('GET','/api/'+id+'/login/poll?session_id='+encodeURIComponent(r.session_id));
    if(p.error){ el.innerHTML='<span class="err">'+esc(p.error)+'</span>'; return; }
    if(p.done){
      if(p.error){ el.innerHTML='<span class="err">登录失败：'+esc(p.error)+'</span>'; }
      else { el.innerHTML='<span class="ok">登录成功</span>　uid='+esc(p.uid)+'　'+esc(p.label); }
      return;
    }
    el.textContent='等待授权… '+(p.message||'');
    polls[id]=setTimeout(loop,2500);
  })();
}

// ===== 签到 =====
async function doCheckin(id,btn){
  const out=document.getElementById('out-checkin-'+id);
  btn.disabled=true; out.innerHTML='<span class="dim">签到中…</span>';
  const r=await api('POST','/api/'+id+'/checkin');
  btn.disabled=false;
  if(r.error){ out.innerHTML='<span class="err">'+esc(r.error)+'</span>'; return; }
  const cls=(r.status==='ok'||r.status==='already')?'ok':'err';
  out.innerHTML='<span class="'+cls+'">['+esc(r.status)+']</span> '+esc(r.message)+' <span class="dim">'+esc(fmtTime(r.at))+'</span>';
}

// ===== 查询模型余额 =====
async function doQuota(id,btn){
  const out=document.getElementById('out-quota-'+id);
  btn.disabled=true; out.innerHTML='<span class="dim">查询中…</span>';
  const r=await api('GET','/api/'+id+'/quota');
  btn.disabled=false;
  if(r.error){ out.innerHTML='<span class="err">'+esc(r.error)+'</span>'; return; }
  let h='<span class="ok">可用 '+esc(r.available)+'</span>'+(r.used?'　已用 '+esc(r.used):'')+'　单位 '+(r.unit||'-');
  if(r.reset_at) h+='　最早到期 '+esc(fmtTime(r.reset_at));
  if(r.note) h+='<div class="dim">'+esc(r.note)+'</div>';
  if(r.fetched_at) h+='<div class="dim">查询时间 '+esc(fmtTime(r.fetched_at))+'</div>';
  out.innerHTML=h;
}

// ===== 模型列表 =====
async function loadModels(id,btn){
  const out=document.getElementById('out-models-'+id);
  btn.disabled=true; out.innerHTML='<span class="dim">拉取模型列表…</span>';
  const r=await api('GET','/api/'+id+'/models');
  btn.disabled=false;
  if(r.error){ out.innerHTML='<span class="err">'+esc(r.error)+'</span>'; return; }
  const ms=r.models||[];
  if(!ms.length){ out.innerHTML='<span class="dim">无模型</span>'; return; }
  const sel=document.getElementById('mdl-'+id);
  sel.innerHTML='';
  let h='<div class="dim">共 '+ms.length+' 个模型：</div>';
  ms.forEach(function(m){
    const o=document.createElement('option');
    o.value=m.id; o.textContent=m.id+(m.description?'　'+m.description:'');
    sel.appendChild(o);
  });
  ms.slice(0,40).forEach(function(m){
    h+='<div>'+esc(m.id)+(m.name&&m.name!==m.id?'　<span class="dim">'+esc(m.name)+'</span>':'')+(m.description?'　<span class="dim">'+esc(m.description)+'</span>':'')+'</div>';
  });
  if(ms.length>40) h+='<div class="dim">…仅显示前 40 个</div>';
  out.innerHTML=h;
}

// ===== 反代 =====
async function doRelay(id,btn){
  const out=document.getElementById('out-relay-'+id);
  const model=document.getElementById('mdl-'+id).value.trim();
  const text=document.getElementById('txt-'+id).value;
  if(!model){ out.innerHTML='<span class="err">请先填/选模型</span>'; return; }
  if(!text){ out.innerHTML='<span class="err">请输入消息</span>'; return; }
  btn.disabled=true; out.innerHTML='<span class="dim">请求中…</span>';
  const r=await api('POST','/api/'+id+'/relay',{model:model,messages:[{role:'user',content:text}],stream:false});
  btn.disabled=false;
  if(r.error){ out.innerHTML='<span class="err">'+esc(r.error)+'</span>'; return; }
  let h='<pre>'+esc(r.content)+'</pre>';
  if(r.usage) h+='<div class="dim">prompt '+esc(r.usage.prompt_tokens)+' / completion '+esc(r.usage.completion_tokens)+'　model '+esc(r.model)+'</div>';
  out.innerHTML=h;
}

// ===== 渲染 =====
function renderAgents(d){
  const cards=document.getElementById('cards');
  let h='';
  for(const a of (d.agents||[])){
    const filled={}; (a.zones||[]).forEach(function(z){ filled[z.zone]=z.filled; });
    const regions=(a.regions||['cn']);
    let ro=''; regions.forEach(function(rg){ ro+='<option value="'+esc(rg)+'">'+esc(rg)+'</option>'; });
    h+='<div class="card" id="card-'+a.id+'">';
    h+='<div class="agent-title"><b>'+esc(a.name)+'</b><span class="dim">'+esc(a.id)+' · 前缀 '+esc(a.model_prefix)+'</span>';
    regions.forEach(function(rg){ h+='<span class="badge reg">'+esc(rg)+'</span>'; });
    (a.zones||[]).forEach(function(z){ h+='<span class="badge '+(z.filled?'on':'off')+'">'+esc(z.label)+' '+(z.filled?'已接入':'未接入')+'</span>'; });
    h+='</div>';
    // 登录
    h+='<div class="sec"><h3>登录</h3><div class="row"><select id="rg-'+a.id+'">'+ro+'</select>';
    h+='<button onclick="startLogin(\''+a.id+'\')"'+(filled.login?'':' disabled')+'>发起登录</button>';
    if(!filled.login) h+='<span class="dim">登录分区未接入</span>';
    h+='</div><div class="out" id="out-login-'+a.id+'"></div></div>';
    // 签到
    h+='<div class="sec"><h3>签到</h3><div class="row"><button onclick="doCheckin(\''+a.id+'\',this)"'+(filled.checkin?'':' disabled')+'>签到</button>';
    if(!filled.checkin) h+='<span class="dim">签到分区未接入</span>';
    h+='</div><div class="out" id="out-checkin-'+a.id+'"></div></div>';
    // 查询模型余额
    h+='<div class="sec"><h3>查询模型余额</h3><div class="row"><button onclick="doQuota(\''+a.id+'\',this)"'+(filled.quota?'':' disabled')+'>查询余额</button>';
    if(!filled.quota) h+='<span class="dim">余额分区未接入</span>';
    h+='</div><div class="out" id="out-quota-'+a.id+'"></div></div>';
    // 反代
    h+='<div class="sec"><h3>反代</h3><div class="row"><button onclick="loadModels(\''+a.id+'\',this)"'+(filled.relay?'':' disabled')+'>拉取模型</button>';
    h+='<select id="mdl-'+a.id+'"><option value="">（先拉取模型或手填）</option></select></div>';
    h+='<div class="row" style="margin-top:6px"><textarea id="txt-'+a.id+'" placeholder="输入测试消息"></textarea></div>';
    h+='<div class="row" style="margin-top:6px"><button onclick="doRelay(\''+a.id+'\',this)"'+(filled.relay?'':' disabled')+'>发送</button></div>';
    if(!filled.relay) h+='<div class="dim">反代分区未接入</div>';
    h+='<div class="out" id="out-models-'+a.id+'"></div><div class="out" id="out-relay-'+a.id+'"></div></div>';
    h+='</div>';
  }
  cards.innerHTML=h;
}

async function refreshHead(){
  const d=await api('GET','/panel/api/overview');
  if(d.error){ document.getElementById('ver').textContent='加载失败: '+d.error; return null; }
  document.getElementById('ver').textContent='已接入分区 '+d.filled+' / '+d.total+' · uptime '+d.uptime_sec+'s';
  return d;
}
(async function init(){
  const d=await refreshHead();
  if(d) renderAgents(d);
  setInterval(refreshHead,5000);
})();
</script></body></html>`
