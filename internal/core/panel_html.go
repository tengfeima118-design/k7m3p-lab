package core

// 四家共用的单一面板（单页面、左侧导航）：账号池 / 用量 / 积分构成 / 余额趋势 / 模型与档位 / API 接口设置 / 运行日志。
// 所有数据来自 /panel/api/* 统一接口（四家合并，每条带 agent）。
const panelHTML = `<!DOCTYPE html>
<html lang="zh-CN" data-theme="dark"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>AgentHub · 网关控制台</title>
<style>
:root{--bg:#0c0e14;--surface:#14171f;--surface-2:#1a1e28;--line:#262c3a;--ink:#e8ebf2;--ink-2:#a8b0c2;--ink-3:#6b7488;--accent:#5b7cfa;--ok:#3ddc97;--warn:#f5b544;--bad:#f0655f;--mono:ui-monospace,Consolas,monospace}
*{box-sizing:border-box;margin:0;padding:0}
body{background:var(--bg);color:var(--ink);font:14px/1.55 system-ui,-apple-system,"PingFang SC",sans-serif}
.shell{display:flex;min-height:100vh}
.nav{width:168px;flex:none;background:var(--surface);border-right:1px solid var(--line);padding:10px 8px;position:sticky;top:0;height:100vh;display:flex;flex-direction:column}
.brand{padding:6px 8px 12px}.brand .name{font-weight:700;font-size:15px}
.brand .sub{font-size:11px;color:var(--ink-3)}
.nav a{display:flex;align-items:center;gap:8px;padding:8px 10px;border-radius:8px;color:var(--ink-2);text-decoration:none;font-size:13px}
.nav a:hover{background:var(--surface-2);color:var(--ink)}
.nav a.on{background:rgba(91,124,250,.13);color:var(--accent);font-weight:600}
.sig{margin-top:auto;font-size:11px;color:var(--ink-3);padding:8px;border-top:1px solid var(--line)}
.main{flex:1;min-width:0;padding:0 0 30px}
.topbar{display:flex;align-items:center;gap:8px;padding:12px 16px;border-bottom:1px solid var(--line);background:var(--surface);position:sticky;top:0;z-index:5}
.topbar h2{font-size:16px}
.topbar .meta{font-size:12px;color:var(--ink-3)}
.view{padding:14px 16px;display:none}
.view.on{display:block}
.box{background:var(--surface);border:1px solid var(--line);border-radius:10px;padding:12px;margin-bottom:12px}
.box h3{font-size:13px;color:var(--ink-2);margin-bottom:8px}
table{width:100%;border-collapse:collapse;font-size:12.5px}
th,td{text-align:left;padding:6px 8px;border-bottom:1px solid var(--line)}
th{color:var(--ink-3);font-weight:500;font-size:11.5px}
td.num{font-family:var(--mono);text-align:right}
.tag{display:inline-block;padding:1px 7px;border-radius:9px;font-size:11px;border:1px solid}
.tag.ok{color:var(--ok);border-color:rgba(61,220,151,.4);background:rgba(61,220,151,.12)}
.tag.warn{color:var(--warn);border-color:rgba(245,181,68,.4);background:rgba(245,181,68,.12)}
.tag.bad{color:var(--bad);border-color:rgba(240,101,95,.4);background:rgba(240,101,95,.12)}
.tag.mute{color:var(--ink-3);border-color:var(--line);background:var(--surface-2)}
.row{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
button{background:var(--surface-2);color:var(--ink);border:1px solid var(--line);border-radius:8px;padding:6px 12px;font-size:12.5px}
button:active{filter:brightness(1.2)}
button.primary{background:var(--accent);border-color:var(--accent);color:#fff}
input,select,textarea{background:var(--bg);color:var(--ink);border:1px solid var(--line);border-radius:8px;padding:6px 8px;font-size:12.5px}
.dim{color:var(--ink-3);font-size:11.5px}
.err{color:var(--bad)}.okc{color:var(--ok)}
pre{background:var(--bg);border:1px solid var(--line);border-radius:8px;padding:8px;font-size:11.5px;white-space:pre-wrap;word-break:break-all;max-height:220px;overflow:auto}
</style></head><body>
<div class="shell">
<nav class="nav">
  <div class="brand"><div class="name">AgentHub</div><div class="sub">四家共用网关</div></div>
  <a href="#accounts" data-view="accounts" class="on">账号池</a>
  <a href="#usage" data-view="usage">用量</a>
  <a href="#packages" data-view="packages">积分构成</a>
  <a href="#balhist" data-view="balhist">余额趋势</a>
  <a href="#models" data-view="models">模型与档位</a>
  <a href="#config" data-view="config">API 接口设置</a>
  <a href="#logs" data-view="logs">运行日志</a>
  <div class="sig"><span id="navState">连接中</span><br><span id="navVer">-</span></div>
</nav>
<div class="main">
  <div class="topbar"><h2 id="ttl">账号池</h2><span class="meta" id="subMeta">-</span></div>

  <section class="view on" id="view-accounts">
    <div class="box">
      <div class="row"><b>四家账号（混排）</b><span class="dim" id="accSummary"></span>
        <button onclick="loadAccounts()">刷新</button>
        <button onclick="openLogin()">登录 / 添加账号</button></div>
      <div id="accList" class="dim" style="margin-top:8px">加载中…</div>
    </div>
    <div class="box" id="loginBox" hidden>
      <h3>发起登录（选 agent + 区域）</h3>
      <div class="row">
        <select id="lgAgent"><option value="workbuddy">WorkBuddy</option><option value="trae">Trae</option><option value="minimax">MiniMax</option><option value="deveco">DevEco Code</option></select>
        <select id="lgRegion"><option value="cn">cn</option><option value="global">global</option></select>
        <button class="primary" onclick="startLogin()">生成授权链接</button>
        <button onclick="document.getElementById('loginBox').hidden=true">关闭</button>
      </div>
      <div id="lgOut" class="dim" style="margin-top:8px"></div>
    </div>
  </section>

  <section class="view" id="view-usage">
    <div class="box"><div class="row"><b>用量</b><span class="dim" id="usageSummary"></span><button onclick="loadUsage()">刷新</button></div>
      <div id="usageList" style="margin-top:8px" class="dim">加载中…</div></div>
  </section>

  <section class="view" id="view-packages">
    <div class="box"><div class="row"><b>积分构成（逐包）</b><span class="dim" id="pkgSummary"></span><button onclick="loadPackages()">刷新</button></div>
      <div id="pkgList" style="margin-top:8px" class="dim">加载中…</div></div>
  </section>

  <section class="view" id="view-balhist">
    <div class="box"><div class="row"><b>余额趋势（快照）</b><span class="dim" id="bhSummary"></span><button onclick="loadBalHist()">刷新</button></div>
      <div id="bhList" style="margin-top:8px" class="dim">加载中…</div></div>
  </section>

  <section class="view" id="view-models">
    <div class="box"><div class="row"><b>模型与档位（四家合并）</b><span class="dim" id="mdlSummary"></span><button onclick="loadModels()">刷新</button></div>
      <div id="mdlList" style="margin-top:8px" class="dim">加载中…</div></div>
  </section>

  <section class="view" id="view-config">
    <div class="box">
      <h3>API 接口设置</h3>
      <div class="row"><input id="cfgKey" placeholder="api_key（留空 = 不鉴权）" style="min-width:240px"><button onclick="saveKey()">保存</button><span class="dim" id="cfgState"></span></div>
      <div class="dim" id="cfgInfo" style="margin-top:8px"></div>
    </div>
  </section>

  <section class="view" id="view-logs">
    <div class="box"><div class="row"><b>运行日志（最近 200 条）</b><button onclick="loadLogs()">刷新</button></div>
      <pre id="logList">加载中…</pre></div>
  </section>
</div></div>
<script>
const V={accounts:'账号池',usage:'用量',packages:'积分构成',balhist:'余额趋势',models:'模型与档位',config:'API 接口设置',logs:'运行日志'};
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&#34;',"'":'&#39;'}[c]));}
function fmtTime(s){if(!s)return '';return String(s).replace('T',' ').slice(0,16);}
async function api(m,p,b){const o={method:m,headers:{'Content-Type':'application/json'}};if(b!==undefined)o.body=JSON.stringify(b);let r,t,j;try{r=await fetch(p,o);t=await r.text();}catch(e){return {error:'网络错误: '+e};}try{j=JSON.parse(t);}catch(e){j={raw:t};}if(!r.ok&&!j.error)j.error='HTTP '+r.status;return j;}

function show(v){document.querySelectorAll('.view').forEach(s=>s.classList.remove('on'));document.getElementById('view-'+v).classList.add('on');document.querySelectorAll('.nav a').forEach(a=>a.classList.toggle('on',a.dataset.view===v));document.getElementById('ttl').textContent=V[v]||v;document.getElementById('subMeta').textContent=new Date().toLocaleTimeString();if(v==='accounts')loadAccounts();if(v==='usage')loadUsage();if(v==='packages')loadPackages();if(v==='balhist')loadBalHist();if(v==='models')loadModels();if(v==='config')loadConfig();if(v==='logs')loadLogs();}
document.querySelectorAll('.nav a').forEach(a=>a.onclick=e=>{e.preventDefault();location.hash='#'+a.dataset.view;show(a.dataset.view);});

async function loadOverview(){const d=await api('GET','/panel/api/overview');const ns=document.getElementById('navState');if(d.error){ns.innerHTML='<span class=err>离线</span>';return;}document.getElementById('navState').innerHTML='已接入 '+d.filled+'/'+d.total;document.getElementById('navVer').textContent='uptime '+d.uptime_sec+'s';}

async function loadAccounts(){
  const d=await api('GET','/panel/api/accounts');const el=document.getElementById('accList');
  if(d.error){el.innerHTML='<span class=err>'+esc(d.error)+'</span>';return;}
  const accs=d.accounts||[];document.getElementById('accSummary').textContent='共 '+accs.length+' 个账号';
  if(!accs.length){el.innerHTML='<span class=dim>暂无账号（点「登录 / 添加账号」）</span>';return;}
  let h='<table><thead><tr><th>agent</th><th>账号</th><th>区域</th><th>到期</th><th>余额</th><th>429 冷却</th><th>操作</th></tr></thead><tbody>';
  accs.forEach(a=>{
    const bal=a.balance?esc(a.balance.available)+' '+(a.balance.unit||''):'—';
    const lim=(a.limits||[]).map(l=>'<span class="tag warn">'+(l.model||'账号级')+' '+esc(l.kind)+' → '+esc(fmtTime(l.reset_at||l.until))+'</span>').join(' ')||'<span class="tag mute">未限流</span>';
    h+='<tr><td><span class="tag mute">'+esc(a.agent)+'</span></td><td>'+esc(a.label||a.uid)+'<div class=dim>'+esc(a.uid)+'</div></td><td>'+esc(a.region||'')+'</td><td class=dim>'+esc(fmtTime(a.expires_at))+'</td><td class=num>'+bal+'</td><td>'+lim+'</td>'+
       '<td><button onclick="doQuota(\''+esc(a.agent)+'\')">查余额</button> <button onclick="doCheckin(\''+esc(a.agent)+'\')">签到</button></td></tr>';
  });
  h+='</tbody></table>';el.innerHTML=h;
}
function openLogin(){document.getElementById('loginBox').hidden=false;}
async function startLogin(){
  const ag=document.getElementById('lgAgent').value,rg=document.getElementById('lgRegion').value;
  const el=document.getElementById('lgOut');el.innerHTML='<span class=dim>正在获取授权链接…</span>';
  const r=await api('POST','/api/'+ag+'/login/start',{region:rg});
  if(r.error){el.innerHTML='<span class=err>'+esc(r.error)+'</span>';return;}
  let h='<div>授权链接：<a href="'+esc(r.auth_url)+'" target="_blank">'+esc(r.auth_url)+'</a></div>';
  if(r.auth_url2)h+='<div class=dim>授权页：<a href="'+esc(r.auth_url2)+'" target="_blank">'+esc(r.auth_url2)+'</a></div>';
  if(r.user_code)h+='<div>验证码：<b>'+esc(r.user_code)+'</b></div>';
  if(r.message)h+='<div class=dim>'+esc(r.message)+'</div>';
  h+='<div class=dim id="poll">等待授权…</div>';el.innerHTML=h;
  pollLogin(ag,r.session_id);
}
async function pollLogin(ag,sid){
  const el=document.getElementById('poll');if(!el)return;
  const p=await api('GET','/api/'+ag+'/login/poll?session_id='+encodeURIComponent(sid));
  if(p.done){el.innerHTML=p.error?'<span class=err>登录失败：'+esc(p.error)+'</span>':'<span class=okc>登录成功</span> uid='+esc(p.uid)+' '+esc(p.label);loadAccounts();return;}
  el.textContent='等待授权… '+(p.message||'');setTimeout(()=>pollLogin(ag,sid),2500);
}
async function doQuota(ag){const r=await api('GET','/api/'+ag+'/quota');if(r.error){alert(r.error);return;}alert(ag+' 余额 '+r.available+' '+(r.unit||'')+(r.reset_at?' 到期 '+fmtTime(r.reset_at):''));loadAccounts();}
async function doCheckin(ag){const r=await api('POST','/api/'+ag+'/checkin');if(r.error){alert(r.error);return;}alert(ag+' 签到 ['+r.status+'] '+r.message);}

async function loadUsage(){
  const d=await api('GET','/panel/api/usage');const el=document.getElementById('usageList');
  if(d.error){el.innerHTML='<span class=err>'+esc(d.error)+'</span>';return;}
  const tod=d.today||{},tot=d.total||{};const agents=Object.keys(tot).concat(Object.keys(tod)).filter((v,i,a)=>a.indexOf(v)===i);
  document.getElementById('usageSummary').textContent='有数据的日期 '+((d.days||[]).length)+' 天';
  if(!agents.length){el.innerHTML='<span class=dim>还没有用量记录（用 /v1 发一次请求就会记）</span>';return;}
  let h='<table><thead><tr><th>agent</th><th>今日请求</th><th>今日成功/失败</th><th>今日 token</th><th>累计请求</th><th>累计 token</th></tr></thead><tbody>';
  agents.forEach(a=>{const t=tod[a]||{},x=tot[a]||{};h+='<tr><td><span class="tag mute">'+esc(a)+'</span></td><td class=num>'+(t.requests||0)+'</td><td class=num>'+(t.ok||0)+' / '+(t.errors||0)+'</td><td class=num>'+(t.prompt_tokens||0)+' / '+(t.completion_tokens||0)+'</td><td class=num>'+(x.requests||0)+'</td><td class=num>'+(x.prompt_tokens||0)+' / '+(x.completion_tokens||0)+'</td></tr>';});
  h+='</tbody></table>';el.innerHTML=h;
}

async function loadPackages(){
  const d=await api('GET','/panel/api/packages');const el=document.getElementById('pkgList');
  if(d.error){el.innerHTML='<span class=err>'+esc(d.error)+'</span>';return;}
  const ps=d.packages||[];document.getElementById('pkgSummary').textContent='共 '+ps.length+' 个包';
  if(!ps.length){el.innerHTML='<span class=dim>暂无额度包（或该家不支持逐包明细）</span>';return;}
  let h='<table><thead><tr><th>agent</th><th>包名</th><th>总量</th><th>已用</th><th>剩余</th><th>到期</th><th>备注</th></tr></thead><tbody>';
  ps.forEach(p=>{h+='<tr><td><span class="tag mute">'+esc(p.agent)+'</span></td><td>'+esc(p.name)+'</td><td class=num>'+(p.total||0)+'</td><td class=num>'+(p.used||0)+'</td><td class=num>'+(p.remain||0)+'</td><td class=dim>'+esc(fmtTime(p.expire_at))+'</td><td class=dim>'+esc(p.note||'')+'</td></tr>';});
  h+='</tbody></table>';el.innerHTML=h;
}

async function loadBalHist(){
  const d=await api('GET','/panel/api/balance_history?days=30');const el=document.getElementById('bhList');
  if(d.error){el.innerHTML='<span class=err>'+esc(d.error)+'</span>';return;}
  const ps=d.points||[];document.getElementById('bhSummary').textContent='近 30 天 '+ps.length+' 条快照';
  if(!ps.length){el.innerHTML='<span class=dim>暂无快照（点一次「查余额」就会记一条）</span>';return;}
  let h='<table><thead><tr><th>时间</th><th>agent</th><th>可用</th><th>已用</th><th>单位</th><th>重置</th></tr></thead><tbody>';
  ps.slice(-100).reverse().forEach(p=>{h+='<tr><td class=dim>'+esc(fmtTime(p.at))+'</td><td><span class="tag mute">'+esc(p.agent)+'</span></td><td class=num>'+(p.available||0)+'</td><td class=num>'+(p.used||0)+'</td><td>'+esc(p.unit||'')+'</td><td class=dim>'+esc(fmtTime(p.reset_at))+'</td></tr>';});
  h+='</tbody></table>';el.innerHTML=h;
}

async function loadModels(){
  const d=await api('GET','/panel/api/models');const el=document.getElementById('mdlList');
  if(d.error){el.innerHTML='<span class=err>'+esc(d.error)+'</span>';return;}
  const ms=d.models||[];document.getElementById('mdlSummary').textContent='共 '+ms.length+' 个模型';
  if(!ms.length){el.innerHTML='<span class=dim>暂无模型（需要先登录至少一家账号）</span>';return;}
  let h='<table><thead><tr><th>agent</th><th>模型 id</th><th>名称</th><th>上下文</th><th>输出</th><th>说明</th></tr></thead><tbody>';
  ms.forEach(m=>{h+='<tr><td><span class="tag mute">'+esc(m.agent)+'</span></td><td>'+esc(m.id)+'</td><td>'+esc(m.name||'')+'</td><td class=num>'+(m.context_window||0)+'</td><td class=num>'+(m.max_output||0)+'</td><td class=dim>'+esc(m.description||'')+'</td></tr>';});
  h+='</tbody></table>';el.innerHTML=h;
}

async function loadConfig(){
  const d=await api('GET','/panel/api/config');const el=document.getElementById('cfgState');
  if(d.error){el.innerHTML='<span class=err>'+esc(d.error)+'</span>';return;}
  el.innerHTML=d.api_key_empty?'当前：空（不鉴权）':'当前：已设置';
  document.getElementById('cfgInfo').innerHTML='监听 '+esc(d.listen||'-')+' · 接口 '+esc((d.routes||[]).join(' , '))+'<br>用 Bearer 调用 /v1/chat/completions；api_key 留空则不鉴权';
}
async function saveKey(){const v=document.getElementById('cfgKey').value.trim();const r=await api('POST','/panel/api/settings/api_key',{api_key:v});if(r.error){alert(r.error);return;}loadConfig();}

async function loadLogs(){const d=await api('GET','/panel/api/logs');const el=document.getElementById('logList');if(d.error){el.textContent=d.error;return;}(d.logs||[]).slice(-200).reverse().forEach(l=>{});el.textContent=(d.logs||[]).slice(-200).reverse().map(l=>fmtTime(l.at)+' ['+l.level+'] '+(l.agent||'')+' '+l.msg).join('\n')||'暂无日志';}

(async function(){const h=(location.hash||'#accounts').slice(1);show(V[h]?h:'accounts');loadOverview();setInterval(loadOverview,5000);})();
</script></body></html>`
