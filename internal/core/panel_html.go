package core

// 四家共用的单一面板（照 workbuddy2api-android 的 index.html 结构与色板）。
const panelHTML = `<!DOCTYPE html>
<html lang="zh-CN" data-theme="dark"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>AgentHub · 控制台</title>
<style>

/* ── 设计令牌：明暗两套独立色板 ─────────────────────────────────────────
   冷石墨基调（仪表盘语言，非营销页）：底色分层 + 单一靛蓝强调（仅交互），
   语义色只给状态。等宽数字承载所有观测值，tabular-nums 对齐。 */
:root {
  --bg: #0c0e14; --surface: #14171f; --surface-2: #1a1e28; --raise: #202531;
  --line: #262c3a; --line-soft: #1e232e;
  --ink: #e8ebf2; --ink-2: #a8b0c2; --ink-3: #6b7488;
  --accent: #5b7cfa; --accent-ink: #ffffff; --accent-soft: rgba(91,124,250,.13);
  --ok: #3ddc97; --ok-soft: rgba(61,220,151,.12);
  --warn: #f5b544; --warn-soft: rgba(245,181,68,.12);
  --bad: #f0655f; --bad-soft: rgba(240,101,95,.12);
  --shadow: 0 1px 2px rgba(0,0,0,.4), 0 8px 24px -12px rgba(0,0,0,.5);
  --mono: ui-monospace, "Cascadia Mono", "SF Mono", Consolas, monospace;
  --sans: system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
}
[data-theme="light"] {
  --bg: #f4f5f8; --surface: #ffffff; --surface-2: #f8f9fb; --raise: #ffffff;
  --line: #e2e5ec; --line-soft: #eceef3;
  --ink: #14171f; --ink-2: #545c6e; --ink-3: #8b93a5;
  --accent: #3d5fe0; --accent-ink: #ffffff; --accent-soft: rgba(61,95,224,.09);
  --ok: #0f9d63; --ok-soft: rgba(15,157,99,.1);
  --warn: #b47611; --warn-soft: rgba(180,118,17,.11);
  --bad: #cf3b34; --bad-soft: rgba(207,59,52,.09);
  --shadow: 0 1px 2px rgba(16,20,32,.06), 0 8px 24px -14px rgba(16,20,32,.14);
}
* { box-sizing: border-box; margin: 0; padding: 0; }
[hidden] { display: none !important; }
html, body { height: 100%; }
body {
  background: var(--bg); color: var(--ink); font: 14px/1.55 var(--sans);
  -webkit-font-smoothing: antialiased;
}
::selection { background: var(--accent-soft); }
:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: 4px; }
@media (prefers-reduced-motion: reduce) { * { transition: none !important; animation: none !important; } }

/* ── 壳层：左侧导航 + 主区 ─────────────────────────────────────────── */
.shell { display: grid; grid-template-columns: 208px 1fr; min-height: 100vh; }
.nav {
  background: var(--surface); border-right: 1px solid var(--line);
  display: flex; flex-direction: column; position: sticky; top: 0; height: 100vh;
}
.brand { padding: 20px 18px 16px; border-bottom: 1px solid var(--line-soft); }
.brand .name { font-weight: 650; letter-spacing: -.01em; font-size: 15px; }
.brand .sub { color: var(--ink-3); font-size: 11.5px; font-family: var(--mono); margin-top: 3px; }
.nav ul { list-style: none; padding: 10px 8px; flex: 1; }
.nav a {
  display: flex; align-items: center; gap: 10px; padding: 8px 11px; margin-bottom: 2px;
  color: var(--ink-2); text-decoration: none; border-radius: 7px; font-size: 13.5px;
}
.nav a:hover { background: var(--surface-2); color: var(--ink); }
.nav a.on { background: var(--accent-soft); color: var(--accent); font-weight: 550; }
.nav a svg { width: 15px; height: 15px; flex: none; opacity: .85; }
.nav .sig { padding: 12px 16px; border-top: 1px solid var(--line-soft); font-size: 11.5px; color: var(--ink-3); }
.nav .sig .row { display: flex; align-items: center; gap: 7px; }
/* 日志频道筛选 chips */
.chips { display: inline-flex; gap: 4px; align-items: center; }
.chips .chip { padding: 2px 10px; border-radius: 999px; }
.chips .chip.on { background: var(--accent-soft); color: var(--accent); border-color: transparent; font-weight: 550; }
.ln .lch { font-style: normal; display: inline-block; font-size: 10px; line-height: 1; padding: 2px 6px; border-radius: 4px; margin-right: 8px; vertical-align: 1px; }
.ln .lch.c-task { background: var(--accent-soft); color: var(--accent); }
.ln .lch.c-chat { background: var(--ok-soft); color: var(--ok); }
.ln .lch.c-sys { background: var(--surface-2); color: var(--ink-3); }

.sel-note { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--ink-3); white-space: nowrap; flex: none; }
.sel-note select {
  appearance: none; -webkit-appearance: none;
  background: var(--surface-2) url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='10' height='6' viewBox='0 0 10 6'%3E%3Cpath d='M1 1l4 4 4-4' fill='none' stroke='%23888' stroke-width='1.6' stroke-linecap='round'/%3E%3C/svg%3E") no-repeat right 8px center;
  border: 1px solid var(--line); border-radius: 7px; color: var(--ink);
  font: 550 12px var(--sans); padding: 3px 24px 3px 9px; cursor: pointer;
}
.srow { display: grid; grid-template-columns: minmax(150px, 210px) 1fr auto; gap: 14px; align-items: center; padding: 13px 16px; }
.srow + .srow { border-top: 1px solid var(--line-soft); }
.srow .who .nm { font-weight: 600; font-size: 13.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.srow .who .id { font: 10.5px var(--mono); color: var(--ink-3); margin-top: 2px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.shead {
  display: grid; grid-template-columns: minmax(150px, 210px) 1fr auto;
  gap: 14px; align-items: center; padding: 9px 16px 7px;
  font-size: 11.5px; color: var(--ink-3); border-bottom: 1px solid var(--line-soft);
}
.shead .stasks span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.stasks { display: grid; grid-template-columns: repeat(5, minmax(64px, 1fr)); gap: 6px 10px; }
.stask { display: inline-flex; align-items: center; gap: 6px; font-size: 12.5px; color: var(--ink-2); }
.stask .mark { font-size: 13px; line-height: 1; width: 14px; text-align: center; flex: none; }
.stask.ok .mark { color: var(--ok); }
.stask.warn .mark { color: var(--warn); } .stask.warn .fr { color: var(--warn); font-variant-numeric: tabular-nums; }
.stask.todo { color: var(--ink-3); }
.srow .luck { display: flex; align-items: center; gap: 5px; font-size: 12.5px; color: var(--ink-2); font-variant-numeric: tabular-nums; white-space: nowrap; }
.srow .luck svg { width: 14px; height: 14px; opacity: .7; }
.srow .err { grid-column: 1 / -1; font-size: 12px; color: var(--bad); margin-top: -4px; }
.pulse { width: 7px; height: 7px; border-radius: 50%; background: var(--ok); flex: none; }
.pulse.bad { background: var(--bad); }
.pulse.warn { background: var(--warn); }

.main { min-width: 0; display: flex; flex-direction: column; }
.topbar {
  display: flex; align-items: center; gap: 14px; padding: 14px 24px;
  border-bottom: 1px solid var(--line); background: var(--surface); position: sticky; top: 0; z-index: 20;
}
.topbar h2 { font-size: 15.5px; font-weight: 620; letter-spacing: -.01em; }
.topbar .sep { color: var(--ink-3); }
.topbar .meta { color: var(--ink-3); font-size: 12px; font-family: var(--mono); }
.topbar .grow { flex: 1; }
.view { padding: 22px 24px 60px; max-width: 1560px; margin: 0 auto; width: 100%; }
.view[hidden] { display: none; }

/* ── 控件 ─────────────────────────────────────────────────────────── */
button {
  font: inherit; color: var(--ink); background: var(--surface-2);
  border: 1px solid var(--line); border-radius: 7px; padding: 7px 13px; cursor: pointer;
  transition: border-color .12s, background .12s;
}
button:hover:not(:disabled) { border-color: var(--accent); }
button:disabled { opacity: .5; cursor: default; }
button.primary { background: var(--accent); border-color: var(--accent); color: var(--accent-ink); font-weight: 550; }
button.primary:hover:not(:disabled) { filter: brightness(1.08); }
button.ghost { background: transparent; }
button.danger { color: var(--bad); }
button.danger:hover:not(:disabled) { border-color: var(--bad); }
button.xs { padding: 3.5px 9px; font-size: 12.5px; border-radius: 6px; white-space: nowrap; }
/* select.xs：header 里的紧凑选择框。通用 input/select 规则是 width:100%（表单页用），
   header 里若不收窄会把同行 note 挤到换行——收成内容宽并压小外观，与 button.xs 同款。 */
select.xs { width: auto; padding: 3.5px 9px; font-size: 12.5px; border-radius: 6px; }
button.icon { padding: 7px 9px; }
input, select {
  font: inherit; color: var(--ink); background: var(--surface-2);
  border: 1px solid var(--line); border-radius: 7px; padding: 7px 11px; width: 100%;
}
input:focus, select:focus { outline: none; border-color: var(--accent); }
input.invalid { border-color: var(--bad); background: var(--bad-soft); }
input.invalid:focus { border-color: var(--bad); }
input[type=checkbox] { width: auto; accent-color: var(--accent); }
label.fld { display: block; margin-bottom: 14px; }
label.fld > .lb { display: block; font-size: 12.5px; color: var(--ink-2); margin-bottom: 5px; }
label.fld > .hint { display: block; font-size: 11.5px; color: var(--ink-3); margin-top: 4px; }
.inline { display: flex; align-items: center; gap: 9px; }

/* ── 统计条（观测区）──────────────────────────────────────────────── */
.stats {
  display: grid; grid-template-columns: repeat(7, 1fr);
  border: 1px solid var(--line); border-radius: 11px; background: var(--surface);
  overflow: hidden; margin-bottom: 20px; box-shadow: var(--shadow);
}
@media (max-width: 980px) { .stats { grid-template-columns: repeat(3, 1fr); } }
@media (max-width: 560px) { .stats { grid-template-columns: repeat(2, 1fr); } }
.stat { padding: 14px 17px; border-right: 1px solid var(--line-soft); border-bottom: 1px solid var(--line-soft); }
.stat .v { font: 600 26px/1.15 var(--mono); font-variant-numeric: tabular-nums; letter-spacing: -.02em; white-space: nowrap; }
.stat .k { color: var(--ink-3); font-size: 11.5px; margin-top: 5px; }
.stat.good .v { color: var(--ok); } .stat.warn .v { color: var(--warn); } .stat.bad .v { color: var(--bad); }

/* ── 面板块 ───────────────────────────────────────────────────────── */
.box { background: var(--surface); border: 1px solid var(--line); border-radius: 11px; box-shadow: var(--shadow); margin-bottom: 20px; overflow: hidden; }
.box > header { display: flex; align-items: center; gap: 12px; padding: 12px 17px; border-bottom: 1px solid var(--line-soft); }
.box > header h3 { font-size: 13.5px; font-weight: 600; }
.box > header h3 .hint { font-size: 11.5px; font-weight: 400; color: var(--ink-3); margin-left: 6px; }
.box > header .grow { flex: 1; }
.box > header .note { color: var(--ink-3); font-size: 12px; white-space: nowrap; }
/* 面板块头部的下拉/输入按内容取宽：全局 input/select 是 width:100%（配置表单要整行），
   在 header 里会把标题挤成两行、把"近 3 天"这类短选项拉成一整条。 */
.box > header select, .box > header input { width: auto; }
.box > header h3 { white-space: nowrap; }
.box .pad { padding: 17px; }

/* ── 账号表（签名元素：健康色条 + 积分量条）───────────────────────── */
.tbl-wrap { overflow-x: auto; }
.acc { width: 100%; border-collapse: collapse; font-size: 13px; min-width: 640px; }
.acc th {
  text-align: left; font-weight: 500; font-size: 11.5px; color: var(--ink-3);
  padding: 9px 11px; border-bottom: 1px solid var(--line); white-space: nowrap;
}
.acc td { padding: 11px; border-bottom: 1px solid var(--line-soft); vertical-align: middle; }
.acc tr:last-child td { border-bottom: none; }
.acc tbody tr:hover { background: var(--surface-2); }
/* 健康色条用真实单元格（td.mark）实现，而不是 tr::before 伪元素：
   伪元素在表格行内会被浏览器当作匿名单元格插入行首，整行内容右移一列、
   与表头错位——窗口越宽列越宽越明显。 */
.acc .mark { width: 3px; min-width: 3px; padding: 0; }
.acc .mark i { display: block; width: 3px; height: 100%; min-height: 36px; background: var(--ok); }
.acc tbody tr.cool .mark i { background: var(--warn); }
.acc tbody tr.off .mark i { background: var(--bad); }
/* 模型表无色条（健康指示只属于账号表）。 */
.acc.md .mark { display: none; }
/* 操作列用 width:1px + nowrap 的经典技巧：列宽恰为内容宽，其余列按内容自适应 */
.acc .c-acts { width: 1px; white-space: nowrap; }
/* 档位标签列：允许换行在标签之间（不拆字），并给足最小宽度 */
.acc .efs { min-width: 150px; }
.acc .efs .tag { margin: 1px 0; }
/* 模型表：紧凑一些，7 列在常见窗口下尽量免横向滚动 */
.acc.md { min-width: 700px; }
.acc.md th, .acc.md td { padding: 10px 9px; }
.who { min-width: 118px; max-width: 200px; }
#taskTable .who { max-width: 360px; }
#taskTable .who .nm, #taskTable .who .id { white-space: normal; word-break: break-all; }
.who .nm { font-weight: 550; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.who .id { font-family: var(--mono); font-size: 11.5px; color: var(--ink-3); margin-top: 1px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.realm-tag { display: inline-block; margin-left: 6px; padding: 1px 5px; border-radius: 4px; font: 500 10px/1 var(--sans); color: var(--accent); background: var(--accent-soft); border: 1px solid color-mix(in srgb, var(--accent) 22%, transparent); vertical-align: 1px; }
.realm-row { display: flex; align-items: center; gap: 14px; padding: 4px 0 10px; }
.realm-opt { display: inline-flex; align-items: center; gap: 5px; font-size: 12.5px; color: var(--ink-2); cursor: pointer; }
.realm-opt input { accent-color: var(--accent); margin: 0; }
.num { font-family: var(--mono); font-variant-numeric: tabular-nums; white-space: nowrap; }
.usage-cell { min-width: 268px; }
.usage-line {
  display: inline-flex; align-items: center; gap: 4px; max-width: 100%;
  font: 600 11.5px/1.25 var(--mono); font-variant-numeric: tabular-nums; white-space: nowrap;
}
.usage-item {
  display: inline-flex; align-items: baseline; padding: 3px 6px; border: 1px solid transparent;
  border-radius: 5px; background: var(--surface-2);
}
.usage-item b { font-weight: 650; }
.usage-item em { margin-left: 2px; font: 500 10px/1 var(--sans); font-style: normal; }
.usage-count { color: var(--accent); background: var(--accent-soft); border-color: color-mix(in srgb, var(--accent) 18%, transparent); }
.usage-total {
  color: var(--accent); background: var(--accent-soft);
  border-color: color-mix(in srgb, var(--accent) 24%, transparent);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent) 6%, transparent);
}
.usage-total b { font-size: 12px; letter-spacing: -.02em; }
.usage-total em { color: var(--ink-2); }
.usage-latency { color: var(--warn); background: var(--warn-soft); border-color: color-mix(in srgb, var(--warn) 18%, transparent); }
.usage-rate { color: var(--ok); background: var(--ok-soft); border-color: color-mix(in srgb, var(--ok) 18%, transparent); }
.cred { min-width: 84px; }
.cred .n { font-family: var(--mono); font-variant-numeric: tabular-nums; font-size: 13px; white-space: nowrap; }
.cred .n .of { color: var(--ink-3); font-size: 11px; }
.bar { height: 3px; background: var(--line); border-radius: 2px; margin-top: 5px; overflow: hidden; max-width: 88px; }
.bar i { display: block; height: 100%; background: var(--accent); border-radius: 2px; }
.tag {
  display: inline-flex; align-items: center; gap: 5px; padding: 1px 9px;
  border-radius: 999px; font-size: 11.5px; font-weight: 500; white-space: nowrap;
}
.tag.ok { background: var(--ok-soft); color: var(--ok); }
.tag.warn { background: var(--warn-soft); color: var(--warn); }
.tag.bad { background: var(--bad-soft); color: var(--bad); }
.tag.mute { background: var(--surface-2); color: var(--ink-3); border: 1px solid var(--line); }
/* 版本徽标（1017）：中性蓝，跟能力徽标的绿/黄分开，一眼能认出是版本号而不是能力 */
.tag.info { background: var(--accent-soft); color: var(--accent); }
.rate-limits { display: flex; flex-direction: column; gap: 4px; margin-top: 6px; min-width: 210px; }
.rate-limit {
  display: flex; align-items: baseline; gap: 6px; padding: 4px 7px;
  border: 1px solid color-mix(in srgb, var(--warn) 24%, var(--line));
  border-radius: 6px; background: var(--warn-soft); font-size: 11.5px; line-height: 1.35;
}
.rate-limit.model-unavailable { border-color: var(--line); background: var(--surface-2); color: var(--ink-3); }
.rate-limit b { color: var(--ink); font-family: var(--mono); font-weight: 600; }
.rate-limit span { color: var(--ink-2); }
.acts { display: flex; gap: 5px; justify-content: flex-end; white-space: nowrap; }
.acts button { padding: 3.5px 8px; font-size: 12.5px; white-space: nowrap; flex: none; }
/* 表格里的操作列是 <td class="acts">：上面的 display:flex 会把 td 踢出表格布局，
   导致 vertical-align:middle 失效（按钮整体偏上、行线不齐）。这里强制恢复
   table-cell，让该列和其他列一样参与行高与垂直居中；按钮排列交给内层 .acts-inner。 */
td.acts { display: table-cell; vertical-align: middle; text-align: right; }
/* 账号池操作列：每个动作占固定槽位（签到 / 余额 / 任务 / 探活 / 选号 / 禁用 / 移除），
   缺哪个留空槽。否则「解冻 / 暂停选号 / 恢复选号」互斥、企业号没有签到/任务，
   按钮个数随行变化，整列左右错位。
   分列放在内层 div：td 保持 table-cell，vertical-align:middle 才继续生效
   （直接给 td 设 display:grid 会退出表格布局，按钮变顶对齐）。 */
.acts-inner { display: grid; grid-template-columns: repeat(3, 54px) 50px 68px repeat(3, 54px); gap: 5px; justify-content: end; align-items: center; }
/* 统一盒模型：primary 与 ghost 的边框/行高不同会让「解冻」行比「暂停选号」行高 2~3px，
   行线因此参差。固定高度 + border-box 后每行等高、按钮底边对齐。 */
/* 账号备注：有备注时原标识降为浅色虚体，备注本身用正文色。 */
.rm-ghost { color: var(--ink-3); font-size: .92em; margin-left: 6px; }
.rm-row { display: flex; align-items: center; gap: 10px; padding: 5px 0; }
.rm-who { flex: 0 0 132px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--ink-2); }
.rm-row input { flex: 1 1 auto; min-width: 0; }

/* 模型行内：网关档位下拉与下游可见开关；被隐藏的行整体降透明，开关仍可点。 */
.gw select { height: 24px; font-size: 12px; padding: 0 4px; background: var(--bg-2); color: var(--ink); border: 1px solid var(--line); border-radius: 5px; }
.vis label { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; color: var(--ink-2); white-space: nowrap; }
.md-off { opacity: .5; }

.acts-inner button { width: 100%; height: 26px; box-sizing: border-box; padding: 0; display: inline-flex; align-items: center; justify-content: center; }

.empty { padding: 40px 20px; text-align: center; color: var(--ink-3); }
.empty .big { font-size: 14px; color: var(--ink-2); margin-bottom: 6px; }

/* ── 日志（终端质感）────────────────────────────────────────────── */
#logBox {
  max-height: 420px; overflow: auto; margin: 0; padding: 15px 17px;
  font: 12px/1.75 var(--mono); white-space: pre-wrap; word-break: break-all; color: var(--ink-2);
}
#logBox .ln { display: block; }
#logBox .ln.e { color: var(--bad); }
#logBox .ln.w { color: var(--warn); }
#view-logs .box > header { flex-wrap: wrap; }
#reqSummary, #reqNote { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
#reqSummary { flex: 1 1 320px; }
#reqNote { flex: 0 1 260px; text-align: right; }

/* ── 配置表单 ─────────────────────────────────────────────────────── */
.grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0 20px; }
.grid3 { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 0 16px; }
@media (max-width: 860px) { .grid2, .grid3 { grid-template-columns: 1fr; } }
fieldset { border: none; margin-bottom: 6px; }
legend { font-size: 12px; color: var(--ink-3); font-weight: 600; padding-bottom: 10px; }
.hr { height: 1px; background: var(--line-soft); margin: 4px 0 16px; }
.switch { display: flex; align-items: center; justify-content: space-between; padding: 9px 0; }
.switch .lb { font-size: 13.5px; }
.savebar {
  display: flex; align-items: center; gap: 12px; padding: 13px 17px;
  border-top: 1px solid var(--line-soft); background: var(--surface-2);
  position: sticky; bottom: 0;
}
.savebar .grow { flex: 1; }
.restart-note { color: var(--warn); font-size: 12.5px; }

/* ── 弹层 ─────────────────────────────────────────────────────────── */
.veil { position: fixed; inset: 0; background: rgba(6,8,13,.62); backdrop-filter: blur(2px); display: none; z-index: 60; }
.veil.on { display: flex; align-items: center; justify-content: center; padding: 20px; }
.dlg {
  background: var(--surface); border: 1px solid var(--line); border-radius: 13px;
  width: 560px; max-width: 100%; max-height: 86vh; display: flex; flex-direction: column;
  box-shadow: 0 24px 64px -24px rgba(0,0,0,.6);
}
.dlg header { padding: 17px 20px 13px; border-bottom: 1px solid var(--line-soft); }
.dlg header h3 { font-size: 15px; font-weight: 620; }
.dlg header .hint { color: var(--ink-3); font-size: 12.5px; margin-top: 5px; }
.dlg .body { padding: 18px 20px; overflow: auto; }
.dlg footer { padding: 13px 20px; border-top: 1px solid var(--line-soft); display: flex; gap: 10px; }
.dlg footer .grow { flex: 1; }
.dlg .tabs { display: inline-flex; gap: 2px; background: var(--surface-2); border-radius: 9px; padding: 3px; margin-left: 10px; vertical-align: middle; }
.dlg .tabs .tab { padding: 4px 14px; border-radius: 7px; border: none; background: transparent; color: var(--ink-3); font: 550 12.5px var(--sans); cursor: pointer; }
.dlg .tabs .tab.on { background: var(--surface); color: var(--ink); box-shadow: 0 1px 3px rgba(0,0,0,.25); }
.tab-panel + .tab-panel { border-top: 1px solid var(--line-soft); margin: 0 -20px; padding: 14px 20px 0; }
.url {
  background: var(--surface-2); border: 1px solid var(--line); border-radius: 8px;
  padding: 11px 13px; font: 12px var(--mono); word-break: break-all; color: var(--accent);
  margin: 8px 0 12px; user-select: all;
}
.state { font-size: 13px; color: var(--ink-2); display: flex; align-items: center; gap: 8px; }
.state.ok { color: var(--ok); } .state.err { color: var(--bad); }
.dots::after { content: "…"; animation: blink 1.2s steps(4) infinite; }
@keyframes blink { 0% { opacity: 1; } 50% { opacity: .3; } 100% { opacity: 1; } }

.vc.expired .hd, .vc.expired .meta { opacity: .55; }

/* ── Toast ───────────────────────────────────────────────────────── */
#toasts { position: fixed; right: 20px; bottom: 20px; z-index: 90; display: flex; flex-direction: column; gap: 8px; align-items: flex-end; }
.tst {
  background: var(--raise); border: 1px solid var(--line); border-left: 3px solid var(--ink-3);
  border-radius: 8px; padding: 10px 15px; font-size: 13px; box-shadow: var(--shadow); max-width: 380px;
}
.tst.ok { border-left-color: var(--ok); } .tst.err { border-left-color: var(--bad); }

@media (max-width: 760px) {
  .shell { grid-template-columns: 1fr; }
  .nav { position: static; height: auto; flex-direction: row; align-items: center; overflow-x: auto; }
  .nav ul { display: flex; padding: 8px; } .nav .sig { border: none; }
  .stat { border-right: none; border-bottom: 1px solid var(--line-soft); }
}
  /* ── 用量视图 ─────────────────────────────────────────────────────
     这一页一屏要放下「两组 KPI + 图表 + 三张表」，所以视觉语言比账号池更轻：
     卡片用左侧色轨区分语义，数字用等宽体对齐，分隔靠留白而不是更多边框。 */
  /* KPI 卡：左侧 3px 色轨是唯一的重色，数值大、标签小，扫一眼就能读出量级。 */
  .kpis { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 10px; padding: 14px 17px 2px; }
  .kpis.k4 { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  @media (max-width: 1180px) { .kpis { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
  @media (max-width: 700px) { .kpis, .kpis.k4 { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  .kpi {
    position: relative; min-width: 0; overflow: hidden;
    background: var(--surface-2); border: 1px solid var(--line-soft);
    border-radius: 10px; padding: 11px 14px 12px 16px;
  }
  .kpi::before {
    content: ''; position: absolute; left: 0; top: 0; bottom: 0; width: 3px;
    background: var(--kpi-c, var(--ink-3)); opacity: .9;
  }
  .kpi .k { font-size: 11.5px; color: var(--ink-3); white-space: nowrap;
    overflow: hidden; text-overflow: ellipsis; }
  .kpi .v { font: 600 23px/1.15 var(--mono); font-variant-numeric: tabular-nums;
    letter-spacing: -.02em; margin-top: 5px; white-space: nowrap; }
  .kpi .s { font-size: 11px; color: var(--ink-3); margin-top: 4px; white-space: nowrap;
    overflow: hidden; text-overflow: ellipsis; }
  .kpi.c-accent { --kpi-c: var(--accent); } .kpi.c-accent .v { color: var(--accent); }
  .kpi.c-ok { --kpi-c: var(--ok); } .kpi.c-ok .v { color: var(--ok); }
  .kpi.c-warn { --kpi-c: var(--warn); } .kpi.c-warn .v { color: var(--warn); }
  .kpi.c-bad { --kpi-c: var(--bad); } .kpi.c-bad .v { color: var(--bad); }
  .kpi.c-mute { --kpi-c: var(--line); }
  /* 中性但带一点主色：用于 prompt / 平均延迟这类"要看但不抢眼"的指标——
     纯灰轨在深色主题下几乎看不见，纯主色又会让六张卡都在喊。 */
  .kpi.c-soft { --kpi-c: color-mix(in srgb, var(--accent) 45%, var(--line)); }
  /* KPI 内的构成条（总 token 卡的 prompt/completion 占比） */
  .kpi .kbar { display: flex; height: 4px; border-radius: 3px; overflow: hidden;
    background: var(--line); margin-top: 7px; }
  .kpi .kbar i { display: block; height: 100%; min-width: 2px; }

  .uschart { border: 1px solid var(--line-soft); border-radius: 10px; overflow: hidden;
    background: var(--surface-2); }
  .uschart-hd { display: flex; align-items: center; gap: 10px; padding: 10px 14px;
    border-bottom: 1px solid var(--line-soft); font-size: 12px; }
  .uschart-hd .lb { color: var(--ink-2); font-weight: 600; }
  .uschart-hd .legend { color: var(--ink-3); font-size: 11.5px; display: flex; align-items: center; gap: 6px; }
  .uschart-hd .legend .sep { width: 1px; height: 11px; background: var(--line); margin: 0 3px; }
  .uschart-hd .sw { width: 9px; height: 9px; border-radius: 2px; display: inline-block; }
  .uschart-hd .sw-p { background: var(--accent); }
  .uschart-hd .sw-c { background: var(--ok); }
  .uschart-hd .sw-t { background: var(--warn); }
  .uschart-body { padding: 8px 10px 4px; }
  /* 用量时序柱（按天，prompt 在下 / completion 在上） */
  .usbars { display: flex; align-items: flex-end; gap: 6px; overflow-x: auto; padding: 4px 2px 2px; }
  .usbar-col { flex: 0 0 auto; width: 42px; display: flex; flex-direction: column; align-items: center; gap: 3px; }
  .usbar-stack { width: 100%; height: 110px; display: flex; flex-direction: column-reverse; gap: 1px; }
  .usbar-stack i { display: block; border-radius: 2px; }
  .usbar-stack i.p { background: var(--accent); }
  .usbar-stack i.c { background: var(--ok); }
  .usbar-col .tk { color: var(--ink-3); font: 10px var(--mono); }

  .uschart-body svg { display: block; width: 100%; height: auto; }
  .uschart-body .ax { stroke: var(--line); stroke-width: 1; }
  .uschart-body .gl { stroke: var(--line-soft); stroke-width: 1; stroke-dasharray: 2 3; opacity: .75; }
  .uschart-body .avg { stroke: var(--warn); stroke-width: 1; stroke-dasharray: 4 4; opacity: .55; }
  .uschart-body .tk { fill: var(--ink-3); font: 10px var(--mono); }
  .uschart-body .tk-avg { fill: var(--warn); font: 10px var(--mono); opacity: .9; }
  .uschart-body .tk-peak { fill: var(--ink-2); font: 600 10px var(--mono); }
  .uschart-body rect.usbar { transition: opacity .12s; }
  .uschart-body rect.usbar:hover { opacity: .78; }
  .uschart-body .us-empty { padding: 30px 0; text-align: center; color: var(--ink-3); font-size: 12.5px; }

  /* 用量表内的 prompt/completion 占比条。用 .us-mix 而不是复用账号池的 .bar：
     全局 .bar 是块级容器（积分条），同优先级下会互相覆盖（v1.9.0 回归）。 */
  .us-mix { display: flex; height: 3px; border-radius: 2px; overflow: hidden;
    background: var(--line); margin-top: 5px; min-width: 60px; }
  .us-mix i { display: block; height: 100%; }
  .us-mix .p { background: var(--accent); }
  .us-mix .c { background: var(--ok); }
  /* 表内 zebra：三张表行数多，靠极淡的交替底色帮眼睛横向对齐。 */
  .acc.zebra tbody tr:nth-child(even) { background: color-mix(in srgb, var(--surface-2) 55%, transparent); }
  .acc.zebra tbody tr:hover { background: var(--surface-2); }

  /* ── 积分构成 ───────────────────────────────────────────────── */
  /* 模型表：说明列给足够宽度（之前被挤得只有一半，长文本折很多行） */
  .mdl-desc-col { width: auto; white-space: normal; word-break: break-word; }
  /* 模型表：本机 360px 也要能直接看全（合并列 + 说明独占一行，不再横滑） */
  #mdlTbl { table-layout: auto; min-width: 0; width: 100%; }
  #mdlTbl td, #mdlTbl th { padding: 7px 8px; }
  #mdlTbl td.mdl-desc-col { max-width: none; }
  #mdlTbl tr.mdl-r1 > td { border-bottom: 0; padding-bottom: 2px; }
  #mdlTbl tr.mdl-r2 > td { border-top: 0; padding-top: 0; font-size: 11.5px; line-height: 1.5; }
  #mdlTbl td.mdl-model b { font-size: 13px; }
  #mdlTbl td.mdl-model .note { font-size: 11px; color: var(--ink-3); word-break: break-all; }
  #mdlTbl .tag { font-size: 10.5px; padding: 1px 5px; }
  @media (max-width: 480px) {
    #mdlTbl td, #mdlTbl th { padding: 6px 5px; font-size: 12px; }
    #mdlTbl td.mdl-model b { font-size: 12.5px; }
  }

  /* ── 各 agent 余额卡（首页第一屏）── */
  .agent-bal { display: grid; grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: 10px; }
  .ab-card { border: 1px solid var(--line-soft); border-radius: 10px; padding: 11px 13px; background: var(--surface-2); }
  .ab-card .ab-name { font-size: 12.5px; color: var(--ink-2); font-weight: 600; margin-bottom: 4px; }
  .ab-card .ab-val { font: 600 22px/1.1 var(--mono); font-variant-numeric: tabular-nums; }
  .ab-card .ab-unit { font-size: 11.5px; color: var(--ink-3); font-weight: 400; }
  .ab-card .ab-sub { font-size: 11px; color: var(--ink-3); margin-top: 3px; }
  .ab-card.ab-cool { border-color: var(--warn); }

  .pk-grid { display: flex; flex-wrap: wrap; gap: 10px; }
  .pk-card { flex: 1 1 220px; min-width: 200px; border: 1px solid var(--line-soft);
    border-radius: 8px; padding: 11px 13px; }
  .pk-card .who { display: flex; align-items: baseline; gap: 7px; margin-bottom: 7px; }
  .pk-card .nm { font-weight: 600; font-size: 13px; }
  .pk-card .realm { font-size: 11px; color: var(--ink-3); font-family: var(--mono); }
  .pk-card .big { font: 600 24px/1.1 var(--mono); font-variant-numeric: tabular-nums; }
  .pk-card .sub { font-size: 11.5px; color: var(--ink-3); margin-top: 3px; }
  .pk-card .mixbar { display: flex; height: 7px; border-radius: 4px; overflow: hidden;
    margin-top: 8px; background: var(--surface-2); }
  .pk-card .mixbar i { display: block; height: 100%; }
  .pk-card .err { color: var(--warn); font-size: 12px; }
  .pk-card .pk-near { font-size: 11.5px; color: var(--ink-2); margin-top: 4px; font-variant-numeric: tabular-nums; }
  .pk-legend { display: flex; flex-wrap: wrap; gap: 4px 12px; margin-top: 7px;
    font-size: 11px; color: var(--ink-3); }
  .pk-legend span { display: flex; align-items: center; gap: 5px; }
  .pk-legend i { width: 9px; height: 9px; border-radius: 2px; display: inline-block; }
  .pk-group-summary td { padding: 7px 11px; background: var(--surface-2); }
  .pk-group-toggle { width: 100%; padding: 4px 0; border: 0; background: transparent;
    color: var(--ink-2); text-align: left; }
  .pk-group-toggle:hover:not(:disabled) { border: 0; color: var(--accent); }
  .pk-hidden-row[hidden] { display: none; }
  .pk-hidden-row td { color: var(--ink-3); }
  .pk-expiry-chart { max-height: 260px; overflow-y: auto; overflow-x: hidden;
    scrollbar-gutter: stable; scrollbar-width: thin; padding-right: 10px;
    overscroll-behavior: contain; }
  .pk-expiry-hdr { display: grid; grid-template-columns: 64px minmax(80px, 1fr) 72px;
    align-items: center; gap: 9px; margin-bottom: 4px; color: var(--ink-3);
    font-size: 11px; }
  .pk-expiry-hdr > b { text-align: right; font-weight: 600; }
  .pk-expiry-row { display: grid; grid-template-columns: 64px minmax(80px, 1fr) 72px;
    align-items: center; gap: 9px; min-height: 30px; padding-right: 2px; }
  .pk-expiry-row > span { color: var(--ink-3); font-size: 11.5px; }
  .pk-expiry-row > b { text-align: right; font: 600 11.5px var(--mono);
    font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .pk-expiry-track { display: flex; align-items: stretch; gap: 2px; height: 9px;
    border-radius: 5px; background: var(--surface-2); overflow: hidden; }
  .pk-expiry-seg { display: block; min-width: 3px; height: 100%; cursor: default;
    background: var(--seg-color, var(--accent)); transition: filter .15s, transform .15s; }
  .pk-expiry-seg:hover { filter: brightness(1.12); transform: scaleY(1.35); }
  .pk-expiry-legend { display: flex; flex-wrap: wrap; gap: 5px 12px; margin-top: 8px;
    color: var(--ink-3); font-size: 11px; }
  .pk-expiry-legend span { display: inline-flex; align-items: center; gap: 5px; }
  .pk-expiry-legend i { width: 9px; height: 9px; border-radius: 3px; flex: 0 0 9px; }
  .pk-expiry-foot { margin-top: 9px; padding-top: 8px; border-top: 1px solid var(--line-soft);
    color: var(--ink-3); font-size: 11px; }
  .pk-expiry-empty { padding: 22px 0; text-align: center; color: var(--ink-3); font-size: 12px; }
  .pk-card .expirybar { display: flex; height: 5px; border-radius: 3px; overflow: hidden;
    margin-top: 6px; background: var(--surface-2); }
  .pk-card .expirybar i { display: block; height: 100%; min-width: 2px; }

  /* ── 筛选栏（模型档位 / 运行日志 / 用量共用）─────────────────────────
     面板控件默认 input/select 是 width:100%（配置表单要整行），筛选栏里必须显式
     收回宽度，否则第一个控件会把整行撑满、后面的控件被挤到下一行。 */
  .fbar {
    display: flex; align-items: center; gap: 8px; flex-wrap: wrap;
    padding: 10px 17px; border-bottom: 1px solid var(--line-soft); background: var(--surface-2);
  }
  .fbar > input, .fbar > select {
    width: auto; padding: 5px 10px; font-size: 12.5px; border-radius: 6px;
  }
  .fbar > input[type=search] { min-width: 200px; flex: 0 1 280px; }
  .fbar > input[type=search]::-webkit-search-cancel-button { cursor: pointer; }
  .fbar .grow { flex: 1; }
  .fbar .flab { color: var(--ink-3); font-size: 12px; white-space: nowrap; }
  .fbar select { cursor: pointer; }
  /* 用量总览的头部在「自定义」态会多出两个时间输入框：允许换行，宁可整组折到
     下一行，也不要把标题挤成两行、把下拉压成窄条。
     口径说明（#usNote）单行截断而不是折行——它是长文本，一旦允许折行就会在窄屏
     被挤成一列竖排的碎字，把标题和控件一起带歪；完整内容走 title 悬停看。 */
  #view-usage .box > header { flex-wrap: wrap; }
  #view-usage .box > header > .note {
    flex: 0 1 auto; min-width: 0;
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  #view-usage .box > header > button { flex: none; }

  /* ── 时间范围控件（用量 / 请求记录共用）────────────────────────────
     预设下拉 + 「自定义」时展开的起止时间。整组是 inline-flex 且允许换行：
     自定义态下在窄屏会整体折到下一行，而不是把标题挤扁。 */
  .trange { display: inline-flex; align-items: center; gap: 6px; flex-wrap: wrap; }
  .trange .tr-custom { display: inline-flex; align-items: center; gap: 6px; }
  .trange .tr-sep { color: var(--ink-3); font-size: 12px; }
  .trange select, .trange input { width: auto; padding: 5px 9px; font-size: 12.5px; border-radius: 6px; }
  .trange input[type=datetime-local] { font-family: var(--mono); font-size: 12px; }
  /* 原生日期选择器的弹出面板要跟随明暗主题，否则深色下是一块刺眼的白。 */
  .trange input[type=datetime-local] { color-scheme: light; }
  [data-theme="dark"] .trange input[type=datetime-local] { color-scheme: dark; }
  .trange .tr-bad { border-color: var(--bad); background: var(--bad-soft); }

  /* ── 视图内维度切换（用量「按账号/按模型/按域」等）────────────────── */
  .vtabs { display: inline-flex; gap: 2px; background: var(--surface-2); border-radius: 8px; padding: 3px; }
  .vtabs button {
    padding: 3.5px 13px; border: none; background: transparent; border-radius: 6px;
    color: var(--ink-3); font: 550 12.5px var(--sans); cursor: pointer;
  }
  .vtabs button:hover:not(:disabled) { border: none; color: var(--ink); }
  .vtabs button.on { background: var(--surface); color: var(--ink); box-shadow: 0 1px 3px rgba(0,0,0,.22); }
  .vtabs .cnt { color: var(--ink-3); font-weight: 400; margin-left: 4px; font-variant-numeric: tabular-nums; }
  .vtabs button.on .cnt { color: var(--ink-2); }

  /* ── 请求记录表（运行日志）────────────────────────────────────────── */
  .acc.req { min-width: 1080px; }
  .acc.req th, .acc.req td { padding: 8px 10px; }
  .acc.req tbody tr { cursor: default; }
  /* 请求记录最多可读 1000 条，不限高会把下面的「运行日志」推到很远的地方。
     限高 + 表头吸顶：滚动区域内始终能看到列名。 */
  .req-wrap { max-height: 460px; overflow: auto; }
  .req-wrap thead th { position: sticky; top: 0; background: var(--surface); z-index: 1; }
  .clip { display: block; max-width: 300px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .clip.ip { max-width: 150px; font-family: var(--mono); font-size: 12.5px; }
  .clip.rid { max-width: 150px; font-family: var(--mono); font-size: 11.5px; color: var(--ink-3); }
  .acc.req .muted { color: var(--ink-3); }
  .src-off { color: var(--warn); }

  /* 用量统计条已改用 .kpis（见「用量视图」段），此处不再保留 .stats.compact 变体。 */

  /* 到期提醒卡片（首页）：每账号一行，色点=危险度，正文数字用 mono 对齐。 */
  .exp-row { display: flex; align-items: flex-start; gap: 10px; padding: 8px 0;
    font-size: 12.5px; }
  .exp-row + .exp-row { border-top: 1px solid var(--line-soft); }
  .exp-dot { width: 9px; height: 9px; border-radius: 50%; margin-top: 4px; flex: none; }
  .exp-nm { font-weight: 600; flex: none; min-width: 9em; }
  .exp-main { color: var(--ink-2, inherit); }
  .exp-main b { font-family: var(--mono); font-variant-numeric: tabular-nums; }
  .exp-main .note { margin-top: 2px; font-size: 11px; color: var(--ink-3); }
  .exp-main.err { color: var(--bad); }

/* ══ DSH-MOBILE-PATCH-BEGIN（勿手改此块，改 patches/panel-mobile.css 后重跑脚本）══ */
/* ══ 手机端补丁（DSH 移植）════════════════════════════════════════════
   上游本身已经有 viewport meta + 五组 media query（作者是适配过的），
   所以这里**不是重写**：只补窄屏实测会出问题的六处，一行都不碰 JS，
   也完全不影响桌面端（全部包在 ≤760px / ≤560px 里）。

   实测依据（360px 视口打开 /panel/ 的 DOM 快照 + CSS 逐条比对）：
     ① .nav 的 7 个 tab 只露出 4 个，另外 3 个 off-screen（要横滑才够得着）
     ② .nav 窄屏被改成 position:static → 页面往下滚就没了入口
     ③ button 高 34px、button.xs 高 26px → 手指点不准（目标 ≥40/32px）
     ④ .qrow(118px 1fr 52px 84px minmax(120,240)) 与 .srow/.shead(150px 1fr auto)
        是固定列宽网格，且**不在横向滚动容器里** → 把整页撑出横向滚动条
     ⑤ .view 左右各 24px + .acc min-width 640px → 360px 屏白扔 13% 宽度
     ⑥ .veil.on 居中 + 20px 内边距，弹层在手机上偏窄 → 改底部抽屉更顺手

   ══ 2026-11-02 v2：Miuix 风格移植（xiaofan6ya 的视觉语言）══
   用户提供对比反馈：「1.40 性能更强，但界面不好看，想按 xiaofan6ya 的设计」。
   xiaofan6ya 用 Miuix Compose 组件库，视觉特征：
   - 底色三层深浅分明（页面 < 卡片 < 悬浮），卡片圆角大（16dp+）
   - 无边框、靠底色区分层次；阴影极轻
   - 列表行高 ≥56dp，主字段大字、次字段小灰
   - 操作入口是底部弹出的动作面板（action sheet）
   - 强调色克制：大面积中性色，只有状态点/主按钮用亮色
   移植原则：只改 CSS 变量与容器规则，不碰 JS 逻辑与 DOM 结构（改 DOM 会
   与 frontend_test.go 的结构断言冲突）。全部包在 media query 里，桌面端零影响。 */

/* ── Miuix 深色变量覆盖（只作用于窄屏，桌面保持原样）── */
@media (max-width: 760px) {
  /* 2026-11-04 修复：此处原为裸 :root，与 [data-theme="light"] 同为 (0,1,0) 特律，
      但出现在第 590 行、晚于第 29 行的浅色字典，所以宽屏下永远胜出：
      --bg 被改回深黑、--ink 却没改，于是点亮色主题后等于「黑底 + 近黑字」，
      用户看到的就是「按月亮后文字全没了，而且还是黑的」。
      用 :not([data-theme="light"]) 把浅色排除在外，浅色下完整走第 29 行那套变量。 */
  :root:not([data-theme="light"]) {
    /* 三层底色：页面最深、卡片中、悬浮最亮（xiaofan6ya 的层次感来源） */
    --bg: #0a0c11;
    --surface: #12151c;
    --surface-2: #191d26;
    --raise: #212633;
    /* 边框弱化：Miuix 靠底色分层，线条只在必要处出现 */
    --line: #20242f;
    --line-soft: #1b1f28;
    /* 强调色微调：更饱和一点的蓝紫（Miuix 主色近似值） */
    --accent: #6a8bff;
    --accent-soft: rgba(106, 139, 255, .15);
    /* 圆角与阴影令牌（原 :root 没有，这里新增供本块使用） */
    --r-card: 16px;
    --r-btn: 12px;
    --shadow-card: 0 1px 2px rgba(0, 0, 0, .3), 0 6px 20px -10px rgba(0, 0, 0, .45);
  }
  /* 上面那块被 :not([data-theme="light"]) 排除了，但圆角与阴影是结构令牌、与明暗无关，
     浅色下必须也存在，否则 .box 会退回 0 圆角、无阴影（2026-11-04 补）。 */
  :root[data-theme="light"] {
    --r-card: 16px;
    --r-btn: 12px;
    --shadow-card: 0 1px 2px rgba(16, 20, 32, .06), 0 6px 20px -10px rgba(16, 20, 32, .16);
  }

  /* 全局圆角与底色应用 */
  .box {
    background: var(--surface);
    border: 1px solid transparent;           /* 去边框：靠底色分层 */
    border-radius: var(--r-card);
    box-shadow: var(--shadow-card);
    overflow: hidden;                        /* 圆角裁切 header 底色 */
  }
  .box > header {
    background: transparent;                 /* 与卡片同底，视觉一体 */
    border-bottom: 1px solid var(--line-soft);
  }
  .box .pad { background: transparent; }

  /* 顶部导航 → Miuix 顶栏：大标题、无底色差、底部细分线 */
  .nav {
    background: var(--bg);                   /* 与页面同底，去掉「另一层」感 */
    padding: 10px 14px 6px;
  }
  .nav .brand .name { font-size: 17px; font-weight: 700; letter-spacing: .2px; }
  .nav .brand .sub { color: var(--ink-3); font-size: 12px; }
  .nav ul { gap: 6px; }
  .nav a {
    border-radius: var(--r-btn);
    font-weight: 500;
    background: transparent;
    transition: background .15s;
  }
  .nav a.on { background: var(--accent-soft); color: var(--accent); }
  .nav a svg { width: 15px; height: 15px; }

  /* 指标卡（.stat）→ Miuix 数据卡：圆角更大、无边框、数字更醒目 */
  .stat {
    background: var(--surface-2);
    border: none;
    border-radius: 14px;
    padding: 14px 16px;
  }
  .stat .k { color: var(--ink-3); font-size: 12px; font-weight: 400; }
  .stat .v { font-size: 24px; font-weight: 700; letter-spacing: -.3px; }

  /* 表格 → 弱化表格感：去竖线、行高加大、首列加粗 */
  .acc { border-radius: var(--r-card); overflow: hidden; }
  .acc th {
    background: var(--surface-2);
    font-weight: 500;
    color: var(--ink-3);
    border-bottom: 1px solid var(--line-soft);
  }
  .acc td { border-bottom: 1px solid var(--line-soft); }
  .acc.zebra tbody tr:nth-child(even) { background: transparent; }   /* 去斑马纹：Miuix 用分隔线不用斑马 */
  .acc.zebra tbody tr:hover { background: var(--surface-2); }

  /* 按钮 → Miuix 胶囊按钮：全圆角、无边框、主次分明 */
  button {
    border-radius: var(--r-btn);
    font-weight: 600;
    border: none;
    background: var(--surface-2);
    color: var(--ink);
  }
  button.primary { background: var(--accent); color: var(--accent-ink); }
  button.ghost, button.xs {
    background: var(--surface-2);
    border: none;
  }

  /* 标签（tag）→ 更圆润的胶囊 */
  .tag { border-radius: 999px; padding: 3px 10px; font-weight: 500; }

  /* 输入框与下拉 → 填充式（无外框，底色区分） */
  input[type="text"], input[type="search"], input[type="password"],
  input[type="number"], input[type="datetime-local"], select, textarea {
    background: var(--surface-2);
    border: 1px solid transparent;
    border-radius: var(--r-btn);
    padding: 10px 12px;
  }
  input:focus, select:focus, textarea:focus {
    border-color: var(--accent);
    background: var(--raise);
  }

  /* 弹层 → Miuix action sheet：大圆角顶部、把手条 */
  .veil.on { align-items: flex-end; padding: 0; }
  .dlg {
    width: 100%; max-width: 100%; max-height: 92vh;
    border-radius: 20px 20px 0 0;
    border: none;
    background: var(--raise);
    box-shadow: 0 -12px 40px -12px rgba(0, 0, 0, .6);
    padding-bottom: env(safe-area-inset-bottom, 0px);
  }
  .dlg::before {
    /* 顶部把手条：Miuix action sheet 的视觉锚点 */
    content: '';
    display: block;
    width: 36px; height: 4px;
    border-radius: 2px;
    background: var(--line);
    margin: 10px auto 4px;
  }
  .dlg header { border-bottom: 1px solid var(--line-soft); }

  /* 页面底色与滚动留白 */
  body { background: var(--bg); }
  .view { padding: 14px 14px calc(84px + env(safe-area-inset-bottom, 0px)); }
  .topbar { background: var(--bg); }

/* ── v2.2 抽屉导航（用户截图同款）：侧栏默认收起，☰ 呼出 ───────────
   上一版把侧栏平铺成横条占掉一整行。这一版：
   - topbar 加 ☰ 按钮（navToggle，HTML 已加）
   - .nav 默认平移出屏，body.nav-open 时滑入
   - .main 加右移遮罩（::before 蒙层），点内容区即关闭
   - topbar 里的汉堡按钮只在窄屏显示（桌面侧栏常驻用不到） */
  .nav {
    position: fixed !important;              /* 覆盖 sticky：抽屉要盖在内容上 */
    inset: 0 auto 0 0;
    width: min(44vw, 158px);
    background: var(--surface);
    transform: translateX(-105%);
    transition: transform .22s ease;
    z-index: 90;
    border-right: 1px solid var(--line-soft);
    box-shadow: 8px 0 32px -12px rgba(0,0,0,.5);
    flex-direction: column;
    overflow-y: auto;
    padding: 14px 12px calc(20px + env(safe-area-inset-bottom, 0px));
  }
  body.nav-open .nav { transform: translateX(0); }
  /* 遮罩：nav-open 时铺满，点它关闭（CSS 只负责视觉，关闭由 app.js 的 main 点击处理） */
  .main::before {
    content: '';
    position: fixed; inset: 0;
    background: rgba(0,0,0,.45);
    z-index: 80;
    opacity: 0; pointer-events: none;
    transition: opacity .2s;
  }
  body.nav-open .main::before { opacity: 1; pointer-events: auto; }

  /* 汉堡按钮：桌面隐藏，窄屏显示 */
@media (max-width: 760px) {
  /* 横屏/平板等宽屏 ≤760px 时抽屉恢复侧栏常驻（与桌面同观感）：
     横屏下屏幕够宽，抽屉反而碍事；抽屉只在竖屏窄宽度生效。 */
  @media (orientation: landscape) and (min-width: 640px) {
    .nav {
      position: static !important;
      transform: none !important;
      width: auto;
      inset: auto;
      box-shadow: none;
    }
    .nav ul { flex-direction: row; }
    .nav ul li a { padding: 8px 10px; font-size: 12.5px; }
    .nav-toggle { display: none; }
    .main::before { display: none; }
  }
  .nav-toggle { display: inline-flex; }

  /* 导航项改紧凑行（宽度 158px 后 14.5px 字 + 13px padding 会溢出，全收） */
  .nav ul { flex-direction: column; gap: 1px; }
  .nav ul li { flex: none; }
  .nav ul li a {
    flex-direction: row; gap: 8px;
    padding: 9px 10px;
    font-size: 12.5px;
    border-radius: 10px;
  }
  .nav ul li a svg { width: 16px; height: 16px; flex: none; }
  .nav .brand { padding: 2px 4px 8px; }
  .nav .brand .name { font-size: 14px; }
  .nav .sig { margin-top: auto; padding: 8px 4px 0; border-top: 1px solid var(--line-soft); }
  .nav .sig .row { font-size: 10.5px; }

  /* ── 超屏整治（用户反馈：多处提示超出屏幕）──────────────────
     根因：多个 header 的 h3 内嵌 .hint 长句（如「积分到期提醒」的口径说明），
     h3 不换行 → header 被撑出屏；note 也常是长串。统一收进可换行 + 截断。 */
  .box > header h3 { white-space: normal; word-break: break-word; }
  .box > header h3 .hint {
    display: block;              /* hint 独立成行，不跟标题挤 */
    margin-left: 0;
    margin-top: 2px;
    font-size: 10.5px;
    white-space: normal;
  }
  .box > header .note {
    white-space: normal;
    word-break: break-word;
    font-size: 11.5px;
  }
  /* topbar 页标题长时截断 */
  .topbar h2 { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 40vw; }
  /* kpis 数字卡：值超长时缩字 */
  .kpis .stat .v { font-size: 18px; }
  /* 账号池表格在 560px 内仍可能横向溢出，套滚动容器（上游已有 .tbl-wrap） */
  .tbl-wrap { overflow-x: auto; }
  .nav ul li a.on { background: var(--accent-soft); }

/* ── v2.4（用户反馈：没放下的还是超屏）─────────────────────────
   根因盘点：超屏的都是 .box > header 一行式 flex —— 上游默认不换行，
   title + hint + note + 按钮组全部 nowrap。逐项强制：
   1) 所有 box header 允许换行（不只 usage/logs）
   2) header 内 .note 撤销 nowrap（上游 169 行写死），改可换行
   3) header 内 h3.hint 已在上轮 block 化；这里补 note 的 flex-basis 上限
   4) header 内按钮组自然换行；topbar 也强制 wrap
   5) 表格 min-width 全降（.acc 560px 在 360px 屏仍然溢出，靠 wrap 容器滑）
   6) 任何元素都不得把页面撑出：main 加 overflow-x:hidden 兜底 */
  .box > header { flex-wrap: wrap; row-gap: 6px; }
  .box > header .note { white-space: normal; word-break: break-word; max-width: 100%; }
  .box > header h3 { white-space: normal; word-break: break-word; max-width: 100%; }
  .box > header h3 .hint { white-space: normal; display: block; width: 100%; margin-left: 0; margin-top: 2px; }
  .topbar { flex-wrap: wrap; row-gap: 6px; }
  /* 2026-11-04 修复：overflow-x:hidden 会把 overflow-y 计算成 auto（CSS 规范），
     .main 因此变成滚动容器，而它自身高度随内容、永远不滚，
     于是 position:sticky 的 顶栏被粘在一个不动的盒子上，实际表现就是「跟着内容一起滚」。
     改用 overflow-x:clip：同样裁掉横向溢出，但不创建滚动容器（Chromium 90+ 支持，
     本机 WebView 151 完全 OK），sticky 重新按 viewport 定位，顶栏就能真正钉住。 */
  .main { overflow-x: clip; }
  /* 表格最小宽度降级：560 → 480，560px 内靠 .tbl-wrap 滑动 */
  .acc { min-width: 480px; }
  /* pk-card（积分构成账号卡）min-width 200 → 收 */
  .pk-card { min-width: 160px; }
  /* gw-cat 猫卡片与 gw-raw 折叠区不溢出 */
  .gw-cats { max-width: 100%; overflow-x: auto; }
  .gw-raw { max-width: 100%; }

  /* v2.3 收紧规则（保留）*/
  .topbar { gap: 8px; padding: 8px 12px; }
  .topbar h2 { font-size: 15px; }
  .topbar button { min-height: 34px; padding: 6px 12px; font-size: 12.5px; }
  .topbar button.icon { padding: 6px 8px; }
  .topbar .meta { display: none; }

  /* realm 筛选条：标题在左、分段控件在右，一条矮行 */
  .acc-realm-bar {
    display: flex; align-items: center; gap: 10px;
    margin: 2px 0 10px;
  }
  .acc-realm-bar .lbl {
    font-size: 15px; font-weight: 700; color: var(--ink);
    letter-spacing: .2px;
  }
  .acc-realm-bar .vtabs { margin-left: auto; }
  .acc-realm-bar .vtabs button { padding: 4px 10px; font-size: 11.5px; min-height: 28px; }
  .acc-realm-bar .vtabs button b {
    color: var(--ink-3); font-weight: 500; font-size: 10.5px;
    margin-left: 3px; font-variant-numeric: tabular-nums;
  }
  .acc-realm-bar .vtabs button.on b { color: var(--accent); }

  /* 账号池 header 按钮组：换行 + 缩小（全部签到/旅行巡检/活跃上报…七个按钮） */
  .box > header { row-gap: 6px; }
  .box > header .xs { min-height: 28px; padding: 4px 9px; font-size: 11.5px; }
  .box > header h3 { font-size: 13.5px; }

  /* kpis 收紧（沿用 v2 设定） */
  .kpis { gap: 8px; }
  .kpis .stat { padding: 12px 13px; }
  .kpis .stat .v { font-size: 18px; }
  /* 账号池视图：topbar 标题已移至页内筛选条，topbar 里的空 h2 不占位 */
  .topbar h2:empty { display: none; }
}

@media (max-width: 560px) {
  .nav a { font-size: 12px; padding: 7px 7px; }
  .qprog, .acts, .savebar { flex-wrap: wrap; }
  /* 账号池操作列：桌面端是七个固定槽位的 grid（保证逐行对齐），一行放不下 360px 屏。
     窄屏改回流式 + 换行：横向溢出比列对齐更糟。空槽（.slot）本来就是占位，
     流式布局下没有意义，直接不显示。 */
  .acts-inner { display: flex; flex-wrap: wrap; justify-content: flex-end; }
  .acts-inner .slot { display: none; }
  .dlg .tabs { margin-left: 0; }
}
/* ══ 窄屏卡片化（2026-12-21，用户：本机直接看全，不用左右滑）══════════════
   之前 .acc 在 560px 以下是 min-width:480 + .tbl-wrap 横滑，360px 屏必须
   左右拖动才能看全。这里把带 data-label 的表格在 <=640px 改成一账号/模型一张卡片：
   - tr → 块状卡片（圆角卡 + 分隔线）
   - td → 2 列网格（label | value），label 用 td::before 取 data-label
   - thead 隐藏（不需要列头了）
   仅作用在带 data-label 的 td 上（账号/模型/积分包），其余表不动。 */
@media (max-width: 640px) {
  table.acc:has(td[data-label]) > thead { display: none; }
  table.acc:has(td[data-label]) { min-width: 0 !important; width: 100%; display: block; }
  table.acc:has(td[data-label]) > tbody { display: block; }
  table.acc:has(td[data-label]) > tbody > tr {
    display: grid; grid-template-columns: 1fr 1fr; gap: 2px 10px;
    background: var(--surface-2); border-radius: 12px; padding: 10px 12px;
    margin-bottom: 8px;
  }
  table.acc:has(td[data-label]) > tbody > tr > td {
    display: flex; align-items: center; justify-content: space-between;
    gap: 8px; padding: 2px 0; border: 0; min-width: 0;
    white-space: normal; word-break: break-word; text-align: right;
  }
  table.acc:has(td[data-label]) > tbody > tr > td::before {
    content: attr(data-label); color: var(--ink-3); font-size: 11.5px;
    font-weight: 400; text-align: left; flex: none;
  }
  /* 账号列（who）与操作列占整行 */
  table.acc:has(td[data-label]) td.who,
  table.acc:has(td[data-label]) td.acts { grid-column: 1 / -1; }
  table.acc:has(td[data-label]) td.who { display: block; text-align: left; }
  table.acc:has(td[data-label]) td.who::before { display: none; }
  table.acc:has(td[data-label]) td.mark { display: none; }
  table.acc:has(td[data-label]) td.acts .acts-inner { justify-content: flex-start; }
  table.acc:has(td[data-label]) td.usage-cell { min-width: 0; }
  table.acc:has(td[data-label]) td.cred { display: grid; grid-template-columns: auto 1fr; }
  /* 空状态行（colspan）不能变卡片 */
  table.acc:has(td[data-label]) > tbody > tr:has(td[colspan]) { display: block; }
  table.acc:has(td[data-label]) > tbody > tr:has(td[colspan]) > td { display: block; }
  table.acc:has(td[data-label]) > tbody > tr:has(td[colspan]) > td::before { display: none; }
}
/* ══ DSH-MOBILE-PATCH-END ══ */
/* ── 余额趋势（view-balhist）──────────────────────────────── */
.stats .st { padding: 14px 17px; border-right: 1px solid var(--line-soft); }
.stats .st:last-child { border-right: none; }
.stats .st .k { display: block; color: var(--ink-3); font-size: 11.5px; margin-bottom: 5px; }
.stats .st .v { display: block; font: 600 26px/1.15 var(--mono); font-variant-numeric: tabular-nums; letter-spacing: -.02em; white-space: nowrap; }
.stats .st .v.ok { color: var(--ok); }
.stats .st .v.warn { color: var(--warn); }
.stats .st .v.bad { color: var(--bad); }
/* 卡数不固定（余额趋势 4 张、别处 7 张）：auto-fit 自适应列数 */
.stats.auto { grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); }
.bh-daylegend { display: flex; gap: 12px; flex-wrap: wrap; padding: 6px 2px 0; font-size: 11.5px; color: var(--ink-3); }

/* gateway additions */
.gw-auto{font-size:11.5px;color:var(--ink-3)}
.gw-chart{display:flex;align-items:flex-end;gap:3px;height:110px;padding:10px 4px 0}
.gw-chart .b{flex:1;min-width:6px;background:var(--accent);border-radius:2px 2px 0 0;opacity:.85}
.gw-chart .b.gain{background:var(--ok)}
.gw-chart .b.loss{background:var(--bad)}
.gw-days{display:flex;gap:3px;margin-top:2px}
.gw-days span{flex:1;font-size:9px;color:var(--ink-3);text-align:center}
pre.gwlog{margin:0;padding:14px 17px;font:11.5px/1.5 var(--mono);white-space:pre-wrap;word-break:break-all;max-height:420px;overflow:auto}
</style></head><body>
<div class="shell">
<nav class="nav">
  <div class="brand"><div class="name">AgentHub</div><div class="sub" id="navSub">四家共用网关</div></div>
  <ul>
    <li><a href="#accounts" data-view="accounts" class="on"><svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><circle cx="8" cy="5.5" r="2.6"/><path d="M2.8 13.5c.6-2.6 2.7-4 5.2-4s4.6 1.4 5.2 4"/></svg>账号池</a></li>
    <li><a href="#usage" data-view="usage"><svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M2 13.5h12"/><path d="M4.5 13.5V8.2M8 13.5V3.5M11.5 13.5v-3"/></svg>用量</a></li>
    <li><a href="#packages" data-view="packages"><svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M2.2 5.4 8 2.5l5.8 2.9v5.2L8 13.5l-5.8-2.9z"/><path d="M2.2 5.4 8 8.3l5.8-2.9M8 8.3v5.2"/></svg>积分构成</a></li>
    <li><a href="#balhist" data-view="balhist"><svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M2 11.5 6 7l3 2.6L14 4.5"/><path d="M14 8.5v-4h-4"/></svg>余额趋势</a></li>
    <li><a href="#models" data-view="models"><svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M8 1.8 14 5v6L8 14.2 2 11V5z"/><path d="M2 5l6 3.2L14 5M8 8.2v6"/></svg>模型与档位</a></li>
    <li><a href="#access" data-view="access"><svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M6 10.5 3.5 8 6 5.5M10 5.5 12.5 8 10 10.5"/><rect x="1.8" y="2.2" width="12.4" height="11.6" rx="2"/></svg>API 接口设置</a></li>
    <li><a href="#logs" data-view="logs"><svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M2.5 3.5h11M2.5 8h11M2.5 12.5h7"/></svg>运行日志</a></li>
  </ul>
  <div class="sig"><div class="row"><span class="pulse" id="navPulse"></span><span id="navState">连接中</span></div><div class="row" style="margin-top:5px"><span id="navVer">v-</span></div></div>
</nav>
<div class="main">
  <div class="topbar">
    <button class="icon ghost nav-toggle" id="navToggle" aria-label="菜单">≡</button>
    <h2 id="ttl">账号池</h2>
    <span class="grow"></span>
    <span class="meta" id="subMeta">-</span>
    <span class="grow"></span>
    <button class="icon ghost" id="btnTheme" title="明暗切换">◐</button>
    <button id="btnRefresh">刷新</button>
    <button class="primary" id="btnAdd">添加账号</button>
  </div>

  <section class="view" id="view-accounts">
    <div class="acc-realm-bar">
      <span class="lbl" id="accRealmLbl">账号池</span>
      <span class="vtabs" id="accRealmTabs">
        <button data-realm="all" class="on">全部<b id="accCntAll">0</b></button>
        <button data-realm="cn">国内<b id="accCntCn">0</b></button>
        <button data-realm="global">国际<b id="accCntGlobal">0</b></button>
      </span>
      <span class="grow"></span>
      <span class="note gw-auto" id="autoNote"></span>
    </div>
    <div class="kpis" id="accStats">
      <div class="stat"><div class="v" id="sTotal">-</div><div class="k">账号总数</div></div>
      <div class="stat good"><div class="v" id="sHealthy">-</div><div class="k">可用</div></div>
      <div class="stat warn"><div class="v" id="sCooling">-</div><div class="k">冷却中</div></div>
      <div class="stat"><div class="v" id="sAgents">-</div><div class="k">已登录家数</div></div>
      <div class="stat"><div class="v" id="sCredits">-</div><div class="k">余额合计</div></div>
      <div class="stat"><div class="v" id="sGain">-</div><div class="k">今日净获得</div></div>
    </div>
    <div class="box" id="agentBalBox">
      <header><h3>各 agent 余额<span class="hint">一眼看全 · 单位 / 到期</span></h3><span class="grow"></span><span class="note" id="agentBalNote"></span></header>
      <div class="pad"><div id="agentBal" class="agent-bal"></div></div>
    </div>
    <div class="box">
      <header><h3>账号池<span class="hint">四家混排 · 余额自动刷新</span></h3><span class="grow"></span><span class="note" id="accNote"></span><button class="xs" id="btnQuotaAll">立即刷新余额</button></header>
      <div class="tbl-wrap"><table class="acc"><thead><tr>
        <th class="mark" aria-hidden="true"></th><th>账号</th><th>状态</th><th>积分</th><th>成功 / 失败</th><th>用量</th><th>最近更新</th><th class="c-acts"></th>
      </tr></thead><tbody id="accBody"></tbody></table></div>
    </div>
    <div class="box" id="loginBox" hidden>
      <header><h3>发起登录</h3><span class="grow"></span><button class="xs" id="btnCloseLogin">关闭</button></header>
      <div class="pad">
        <div class="row"><select id="lgAgent"><option value="workbuddy">WorkBuddy</option><option value="trae">Trae</option><option value="minimax">MiniMax</option><option value="deveco">DevEco Code</option></select>
        <select id="lgRegion"><option value="cn">cn</option><option value="global">global</option></select>
        <button class="primary" id="btnStartLogin">生成授权链接</button></div>
        <div id="lgOut" class="hint"></div>
      </div>
    </div>
  </section>

  <section class="view" id="view-usage" hidden>
    <div class="box"><header><h3>用量总览<span class="hint">经本网关的请求</span></h3><span class="grow"></span>
      <select id="usModel" class="xs" aria-label="选择模型" style="max-width:150px"><option value="">全部模型</option></select>
      <span class="note" id="usageSummary"></span>
      <span class="trange" id="usRange"></span>
      <button class="xs" id="btnUsage">刷新</button></header>
      <div class="pad"><div class="kpis k4" id="usStats"></div></div>
      <div class="pad">
        <div class="uschart"><div class="uschart-hd"><span class="lb">Token 时序（按天）</span><span class="grow"></span><span class="legend"><i class="sw sw-p"></i>prompt<i class="sw sw-c"></i>completion</span></div><div id="usChart" class="uschart-body"></div></div>
      </div>
    </div>
    <div class="box"><header><h3>用量明细</h3>
      <span class="vtabs" id="usDimTabs"><button data-dim="model" class="on">按模型</button><button data-dim="account">按账号</button></span>
      <span class="grow"></span><span class="note" id="usDimNote"></span>
      <label class="sel-note">排序 <select id="usSort"><option value="total" selected>合计 Token</option><option value="requests">请求数</option><option value="errors">失败数</option></select></label>
    </header>
      <div class="tbl-wrap"><table class="acc" id="usageModelTbl"><thead id="usDimHead"></thead><tbody id="usageModelBody"></tbody></table></div>
    </div>
    <div class="box"><header><h3>按 agent 汇总<span class="hint">当日 + 累计</span></h3></header>
      <div class="tbl-wrap"><table class="acc" id="usageAgentTbl"><thead><tr><th>agent</th><th class="num">今日请求</th><th class="num">今日成功/失败</th><th class="num">今日 Prompt</th><th class="num">今日 Completion</th><th class="num">今日合计</th><th class="num">累计请求</th><th class="num">累计合计</th></tr></thead><tbody id="usageBody"></tbody></table></div>
    </div>
  </section>

  <section class="view" id="view-packages" hidden>
    <div class="box"><header><h3>积分构成<span class="hint">按账号 · 含到期</span></h3><span class="grow"></span><span class="note" id="pkgSummary"></span><button class="xs" id="btnPkg">刷新</button></header>
      <div class="pad"><div id="pkCards" class="pk-grid"></div></div>
    </div>
    <div class="box"><header><h3>直到期分布<span class="hint">各到期日到期的剩余积分</span></h3><span class="grow"></span><span class="note" id="pkExpiryNote"></span></header>
      <div class="pad"><div id="pkExpiry" class="pk-expiry-chart"></div></div>
    </div>
    <div class="box"><header><h3>逐包明细<span class="hint">默认到期近的在前</span></h3></header>
      <div class="tbl-wrap"><table class="acc"><thead><tr><th>agent</th><th>包名</th><th>总量</th><th>已用</th><th>剩余</th><th>到期</th><th>剩余天数</th><th>备注</th></tr></thead><tbody id="pkgBody"></tbody></table></div>
    </div>
  </section>

  <section class="view" id="view-balhist" hidden>
    <div class="box"><header><h3>今天各 agent 获得<span class="hint">净获得 &gt; 0 = 当天确实进账（可判签到成功）</span></h3><span class="grow"></span><span class="note" id="bhTodayNote"></span><button class="xs" id="btnBh">刷新</button></header>
      <div class="pad"><div id="bhToday" class="agent-bal"></div></div>
    </div>
    <div class="box"><header><h3>每日净获得<span class="hint">相邻采样差值累加</span></h3><span class="grow"></span><span class="note" id="bhNote"></span></header>
      <div class="pad"><div id="bhChart" class="gw-chart"></div><div id="bhDays" class="gw-days"></div></div>
    </div>
    <div class="box"><header><h3>逐日明细<span class="hint">口径：相邻采样差值的累加（下界估计）· 今日尚未采完</span></h3></header>
      <div class="tbl-wrap"><table class="acc"><thead><tr><th>日期</th><th>净获得</th><th>消耗</th><th>变化</th><th>采样</th><th>agent</th><th>说明</th></tr></thead><tbody id="bhDayTbody"></tbody></table></div>
    </div>
  </section>

  <section class="view" id="view-models" hidden>
    <div class="box"><header><h3>模型与档位<span class="hint">四家合并 · 可按 agent 筛选、按倍率排序</span></h3><span class="grow"></span><span class="note" id="mdlSummary"></span>
      <select id="mdlAgent" class="xs"><option value="">全部 agent</option><option value="workbuddy">workbuddy</option><option value="trae">trae</option><option value="minimax">minimax</option><option value="deveco">deveco</option></select>
      <select id="mdlSort" class="xs"><option value="price_asc" selected>价格 ↑ 低到高</option><option value="rate_asc">倍率 ↑ 便宜在前</option><option value="rate_desc">倍率 ↓ 贵在前</option><option value="ctx_desc">上下文 ↓</option></select>
      <input id="mdlQ" placeholder="搜索模型"><button class="xs" id="btnModels">刷新</button></header>
      <div class="tbl-wrap"><table class="acc mdl" id="mdlTbl"><thead id="mdlHead"><tr><th>模型</th><th class="num">价格 / 倍率</th><th class="num">上下文 / 输出</th></tr></thead><tbody id="mdlBody"></tbody></table></div>
    </div>
  </section>

  <section class="view" id="view-access" hidden>
    <div class="box"><header><h3>API 接入<span class="hint">Base URL + 鉴权</span></h3><span class="grow"></span><span class="note" id="axNote"></span></header>
      <div class="pad" id="axInfo"></div>
    </div>
    <div class="box"><header><h3>下游 Key<span class="hint">sk-dk-… · 明文只在创建时显示一次</span></h3><span class="grow"></span><span class="note" id="dkNote"></span><button class="xs primary" id="btnDkNew">创建 Key</button></header>
      <div class="tbl-wrap"><table class="acc"><thead><tr><th>名称</th><th>摘要</th><th>额度</th><th>并发/频率</th><th>已用</th><th>状态</th><th class="c-acts"></th></tr></thead><tbody id="dkBody"></tbody></table></div>
    </div>
    <div class="box"><header><h3>管理员 api_key</h3><span class="grow"></span><span class="note" id="cfgState"></span></header>
      <div class="pad"><div class="row"><input id="cfgKey" placeholder="api_key（留空 = 不鉴权）" style="min-width:260px"><button class="primary" id="btnSaveKey">保存</button></div>
      <div class="hint" id="cfgInfo"></div></div>
    </div>
  </section>

  <section class="view" id="view-logs" hidden>
    <div class="box"><header><h3>运行日志<span class="hint">最近 200 条</span></h3><span class="grow"></span><button class="xs" id="btnLogs">刷新</button></header><pre class="gwlog" id="logList">加载中…</pre></div>
  </section>
</div></div>
<script>
var V={accounts:'账号池',usage:'用量',packages:'积分构成',balhist:'余额趋势',models:'模型与档位',access:'API 接口设置',logs:'运行日志'};
var accRealmFilter='all',lastAccounts=[],lastModels=[],axData=null,loginState=null,loginAgent='',loginTimer=null;
function $(id){return document.getElementById(id);}
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&#34;',"'":'&#39;'}[c];});}
function fmtTime(s){if(!s)return '';var t=new Date(s);if(isNaN(t))return String(s);return t.toLocaleString('zh-CN',{month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit'});}
function ago(s){if(!s)return '—';var t=new Date(s);if(isNaN(t))return '—';var d=(Date.now()-t)/1000;if(d<60)return Math.round(d)+'s';if(d<3600)return Math.round(d/60)+'m';if(d<86400)return Math.round(d/3600)+'h';return Math.round(d/86400)+'d';}
function fmtK(n){n=Number(n||0);if(n>=1e6)return (n/1e6).toFixed(1)+'M';if(n>=1e3)return (n/1e3).toFixed(1)+'k';return String(Math.round(n*10)/10);}
async function api(m,p,b){
  var o={method:m,headers:{'Content-Type':'application/json'}};if(b!==undefined)o.body=JSON.stringify(b);
  var r,t,j;try{r=await fetch(p,o);t=await r.text();}catch(e){return {error:'网络错误: '+e};}
  try{j=JSON.parse(t);}catch(e){j={raw:t};}if(!r.ok&&!j.error)j.error='HTTP '+r.status;
  // 成功的 GET 结果写入 localStorage：首屏先用旧数据立即渲染，避免白屏等上游
  if(m==='GET'&&r.ok&&!j.error){try{sessionStorage.setItem('gw7cache:'+p,JSON.stringify({at:Date.now(),data:j}));}catch(e){}}
  return j;
}
// cachedData 取上次成功结果（只用于首屏先画，随后一定会被新数据替换）。
function cachedData(p){try{var raw=sessionStorage.getItem('gw7cache:'+p);if(!raw)return null;var o=JSON.parse(raw);return o&&o.data?o.data:null;}catch(e){return null;}}
// apiFirst 先拿缓存回调一次（快速上屏），再用真数据回调一次。
// 这样“打开面板要等很久”变成“立刻看到上次的数字，几秒后自动变成最新”。
async function apiFirst(p,apply){
  var c=cachedData(p);
  if(c){try{apply(c,true);}catch(e){}}
  var d=await api('GET',p);
  if(d&&!d.error){try{apply(d,false);}catch(e){}}
  return d;
}

function show(v){
  if(!V[v])v='accounts';
  document.querySelectorAll('.view').forEach(function(s){s.hidden=true;});
  $('view-'+v).hidden=false;
  document.querySelectorAll('.nav a').forEach(function(a){a.classList.toggle('on',a.dataset.view===v);});
  $('ttl').textContent=V[v];
  $('subMeta').textContent=new Date().toLocaleTimeString();
  if(v==='accounts')loadAccounts();
  if(v==='usage')loadUsage();
  if(v==='packages')loadPackages();
  if(v==='balhist')loadBalHist();
  if(v==='models')loadModels();
  if(v==='access')loadAccess();
  if(v==='logs')loadLogs();
}
function closeNavDrawer(){document.body.classList.remove('nav-open');}
document.querySelectorAll('.nav a').forEach(function(a){a.onclick=function(e){e.preventDefault();location.hash='#'+a.dataset.view;show(a.dataset.view);closeNavDrawer();};});
$('btnTheme').onclick=function(){var h=document.documentElement;h.setAttribute('data-theme',h.getAttribute('data-theme')==='dark'?'light':'dark');};
$('btnRefresh').onclick=function(){show((location.hash||'#accounts').slice(1));};
$('btnAdd').onclick=function(){$('loginBox').hidden=false;};
$('btnCloseLogin').onclick=function(){$('loginBox').hidden=true;};
$('navToggle').onclick=function(e){e.stopPropagation();document.body.classList.toggle('nav-open');};
// 点内容区（遮罩/其他位置）关闭抽屉：navToggle 在 .main 内必须先 stopPropagation（上面已做）。
(function(){
  var main=document.querySelector('.main');
  if(!main)return;
  main.addEventListener('click',function(e){
    if(!document.body.classList.contains('nav-open'))return;
    if(e.target.closest('.nav')||e.target.closest('#navToggle'))return;
    closeNavDrawer();
  });
})();

document.querySelectorAll('#accRealmTabs button').forEach(function(b){b.onclick=function(){accRealmFilter=b.dataset.realm;renderAccounts(lastAccounts);};});

async function loadOverview(){
  var d=await api('GET','/panel/api/overview');
  if(d.error){$('navState').innerHTML='<span style="color:var(--bad)">离线</span>';$('navPulse').style.background='var(--bad)';return;}
  $('navState').textContent='已接入 '+d.filled+'/'+d.total;
  $('navVer').textContent='uptime '+d.uptime_sec+'s';
}

async function loadAccounts(){
  var d=await apiFirst('/panel/api/accounts',function(x){
    lastAccounts=(x.accounts||[]);
    renderAccounts(lastAccounts);
  });
  if(d&&d.error){$('accBody').innerHTML='<tr><td colspan="8"><div class="empty">'+esc(d.error)+'</div></td></tr>';}
}
function renderAccounts(list){
  var tb=$('accBody');
  var total=list.length,gl=list.filter(function(s){return s.region==='global';}).length,cn=total-gl;
  $('accCntAll').textContent=total;$('accCntCn').textContent=cn;$('accCntGlobal').textContent=gl;
  document.querySelectorAll('#accRealmTabs button').forEach(function(b){b.classList.toggle('on',b.dataset.realm===accRealmFilter);});
  $('sTotal').textContent=total;
  $('sHealthy').textContent=list.filter(function(s){return s.enabled&&!(s.limits&&s.limits.length);}).length;
  $('sCooling').textContent=list.filter(function(s){return s.limits&&s.limits.length;}).length;
  var cred=0;list.forEach(function(s){if(s.balance)cred+=Number(s.balance.available||0);});
  $('sCredits').textContent=fmtK(cred);
  if($('sAgents'))$('sAgents').textContent=new Set(list.map(function(s){return s.agent;})).size;
  // 今日净获得：balance_history 今日 gained 之和（异步取，不阻塞渲染）
  if($('sGain'))(async function(){
    try{var bh=await api('GET','/panel/api/balance_history?days=2');
      var tdy=new Date().toLocaleDateString('sv-SE');
      var g=0;(bh.daily||[]).forEach(function(f){if(f.day===tdy)g+=Number(f.gained||0);});
      $('sGain').textContent=(g>0?'+':'')+fmtK(g);
    }catch(e){$('sGain').textContent='—';}
  })();
  // 各 agent 余额卡（第一屏就能看到）
  var byAg={};
  list.forEach(function(s){var k=s.agent||'?';if(!byAg[k])byAg[k]={agent:k,balances:[],accounts:0,cooling:0};byAg[k].accounts++;if(s.limits&&s.limits.length)byAg[k].cooling++;if(s.balance)byAg[k].balances.push(s.balance);});
  var ags=Object.keys(byAg);
  if($('agentBal')){
    $('agentBal').innerHTML=ags.map(function(k){
      var b=byAg[k];var sum=0,unit='';b.balances.forEach(function(x){sum+=Number(x.available||0);if(x.unit)unit=x.unit;});
      var note='';if(b.balances[0]&&b.balances[0].note)note=b.balances[0].note;
      return '<div class="ab-card'+(b.cooling?' ab-cool':'')+'"><div class="ab-name">'+esc(k)+(b.cooling?' <span class="tag warn">冷却中</span>':'')+'</div>'+
        '<div class="ab-val">'+fmtK(sum)+(unit?'<span class="ab-unit"> '+esc(unit)+'</span>':'')+'</div>'+
        '<div class="ab-sub">'+(b.accounts>1?b.accounts+' 个账号 · ':'')+(note?esc(note):'')+'</div></div>';
    }).join('')||'<div class="empty">还没有账号余额</div>';
    $('agentBalNote').textContent=ags.length+' 家';
  }
  var f=list;
  if(accRealmFilter==='cn')f=list.filter(function(s){return s.region!=='global';});
  if(accRealmFilter==='global')f=list.filter(function(s){return s.region==='global';});
  if(!f.length){tb.innerHTML='<tr><td colspan="8"><div class="empty"><div class="big">'+(total?'该区域没有账号':'账号池是空的')+'</div>点右上角「添加账号」发起登录</div></td></tr>';return;}
  var maxCred=Math.max(1,Math.max.apply(null,f.map(function(s){return s.balance?s.balance.available:0;})));
  tb.innerHTML=f.map(function(s){
    var cool=(s.limits||[]).length;
    var tag=cool? '<span class="tag warn">'+(s.limits[0].model||'账号级')+'限流 · '+ago(s.limits[0].reset_at||s.limits[0].until)+'</span>' : (s.enabled?'<span class="tag ok">可用</span>':'<span class="tag mute">未启用</span>');
    var lim=(s.limits||[]).map(function(l){return '<div class="hint">'+esc(l.model||'账号级')+' '+esc(l.kind)+' → '+fmtTime(l.reset_at||l.until)+'</div>';}).join('');
    var avail=s.balance?s.balance.available:null;
    var credTxt=avail==null?'—':fmtK(avail)+(s.balance.unit?'<span class="of"> '+esc(s.balance.unit)+'</span>':'');
    var pct=avail==null?0:Math.min(100,Math.round(avail/maxCred*100));
    var st=s.stats||{};
    var usage='<span class="usage-line"><span class="usage-item"><b>'+fmtK(st.requests||0)+'</b><em>次</em></span> <span class="usage-item"><b>'+fmtK((st.prompt_tokens||0)+(st.completion_tokens||0))+'</b><em>tok</em></span></span>';
    return '<tr title="uid: '+esc(s.uid)+'">'+
      '<td class="mark" aria-hidden="true"><i></i></td>'+
      '<td class="who"><div class="nm">'+esc(s.label||s.uid||'未命名')+(s.region==='global'?' <span class="realm-tag">国际版</span>':'')+'</div><div class="id">'+esc(s.agent)+' · '+esc(String(s.uid||'').slice(0,16))+'</div>'+
        (s.expires_at?'<div class="hint">到期 '+fmtTime(s.expires_at)+'</div>':'')+'</td>'+
      '<td>'+tag+lim+'</td>'+
      '<td class="cred"><div class="n">'+credTxt+'</div><div class="bar"><i style="width:'+pct+'%"></i></div></td>'+
      '<td class="num">'+(s.stats?(s.stats.ok||0):0)+' <span style="color:var(--ink-3)">/</span> <span style="color:var(--bad)">'+(s.stats?(s.stats.errors||0):0)+'</span></td>'+
      '<td class="num usage-cell">'+usage+'</td>'+
      '<td class="num" style="color:var(--ink-3)">'+ago(s.balance?s.balance.fetched_at:'')+'</td>'+
      '<td class="acts"><div class="acts-inner">'+
        '<button class="xs ghost" onclick="doQuota(\''+s.agent+'\')">查余额</button>'+
        '<button class="xs ghost" onclick="doCheckin(\''+s.agent+'\')">签到</button>'+
      '</div></td></tr>';
  }).join('');
}
async function doQuota(ag){var r=await api('GET','/api/'+ag+'/quota');if(r.error){alert(r.error);return;}loadAccounts();}
async function doCheckin(ag){var r=await api('POST','/api/'+ag+'/checkin');if(r.error){alert(r.error);return;}alert(ag+' 签到 ['+r.status+'] '+r.message);loadAccounts();}
$('btnQuotaAll').onclick=async function(){var r=await api('POST','/panel/api/refresh_balances');if(r.error){alert(r.error);return;}loadAccounts();};

$('btnStartLogin').onclick=function(){
  var ag=$('lgAgent').value,rg=$('lgRegion').value;loginAgent=ag;
  $('lgOut').innerHTML='<span class="dim">正在获取授权链接…</span>';
  api('POST','/api/'+ag+'/login/start',{region:rg}).then(function(r){
    if(r.error){$('lgOut').innerHTML='<span style="color:var(--bad)">'+esc(r.error)+'</span>';return;}
    loginState=r.session_id;
    var h='<div>授权链接：<a href="'+esc(r.auth_url)+'" target="_blank">'+esc(r.auth_url)+'</a></div>';
    if(r.auth_url2)h+='<div class="hint">授权页：<a href="'+esc(r.auth_url2)+'" target="_blank">'+esc(r.auth_url2)+'</a></div>';
    if(r.user_code)h+='<div>验证码：<b>'+esc(r.user_code)+'</b></div>';
    if(r.message)h+='<div class="hint">'+esc(r.message)+'</div>';
    h+='<div class="hint" id="poll">等待授权…</div>';
    $('lgOut').innerHTML=h;
    if(loginTimer)clearInterval(loginTimer);
    loginTimer=setInterval(pollLogin,3000);
  });
};
async function pollLogin(){
  if(!loginState)return;
  var p=await api('GET','/api/'+loginAgent+'/login/poll?session_id='+encodeURIComponent(loginState));
  var el=$('poll');if(!el)return;
  if(p.done){clearInterval(loginTimer);loginTimer=null;
    el.innerHTML=p.error?'<span style="color:var(--bad)">登录失败：'+esc(p.error)+'</span>':'<span style="color:var(--ok)">登录成功</span> uid='+esc(p.uid)+' '+esc(p.label);
    loadAccounts();return;}
  el.textContent='等待授权… '+(p.message||'');
}

document.addEventListener('visibilitychange',function(){if(!document.hidden&&loginState)pollLogin();});

var usageData=null,usDim='model',usSort='total',usModelSel='';

/* ── 时间范围控件（照 wb2api 的 trange：预设 + 自定义起止）────────────
   预设：今天 / 近24小时 / 近3天 / 近7天 / 近30天 / 全部历史 / 自定义…
   区间一律由前端算好再发（今天=浏览器本地 00:00；滚动预设发 hours；
   自定义发 from/to），与 wb2api 完全同口径。 */
var TRANGE_PRESETS=[['today','今天'],['24','近 24 小时'],['72','近 3 天'],['168','近 7 天'],['720','近 30 天'],['0','全部历史'],['custom','自定义…']];
var TRANGE_DEFAULT='today';
var trangeStates={};
function dtLocalValue(d){function p(n){return String(n).padStart(2,'0');}return d.getFullYear()+'-'+p(d.getMonth()+1)+'-'+p(d.getDate())+'T'+p(d.getHours())+':'+p(d.getMinutes());}
function dtLocalParse(s){if(!s)return null;var d=new Date(s);return isNaN(d.getTime())?null:d;}
function trangeMidnight(){var d=new Date();d.setHours(0,0,0,0);return d;}
function trangeState(id){if(!trangeStates[id]){trangeStates[id]={preset:TRANGE_DEFAULT,from:trangeMidnight(),to:new Date()};}return trangeStates[id];}
function trangeRender(id){
  var host=$(id);if(!host)return;
  var st=trangeState(id);var custom=st.preset==='custom';
  host.innerHTML='<select class="tr-preset" aria-label="时间范围">'+TRANGE_PRESETS.map(function(p){return '<option value="'+p[0]+'"'+(p[0]===st.preset?' selected':'')+'>'+esc(p[1])+'</option>';}).join('')+'</select>'+
    '<span class="tr-custom"'+(custom?'':' hidden')+'>'+
    '<input type="datetime-local" class="tr-from" value="'+esc(st.from?dtLocalValue(st.from):'')+'" aria-label="起始时间">'+
    '<span class="tr-sep">→</span>'+
    '<input type="datetime-local" class="tr-to" value="'+esc(st.to?dtLocalValue(st.to):'')+'" aria-label="结束时间"></span>';
  var preset=host.querySelector('.tr-preset');
  if(preset)preset.onchange=function(){st.preset=preset.value;if(st.preset==='custom'&&(!st.from||!st.to)){st.from=trangeMidnight();st.to=new Date();}trangeRender(id);trangeEmit(id);};
  var fromEl=host.querySelector('.tr-from'),toEl=host.querySelector('.tr-to');
  function readCustom(){st.from=dtLocalParse(fromEl.value);st.to=dtLocalParse(toEl.value);var bad=st.from&&st.to&&st.from>st.to;fromEl.classList.toggle('tr-bad',!!bad);toEl.classList.toggle('tr-bad',!!bad);if(bad)return;trangeEmit(id);}
  if(fromEl)fromEl.onchange=readCustom;
  if(toEl)toEl.onchange=readCustom;
}
var trangeHandlers={};
function trangeBind(id,onChange,preset){trangeHandlers[id]=onChange;if(preset)trangeState(id).preset=preset;trangeRender(id);}
function trangeEmit(id){var fn=trangeHandlers[id];if(fn)fn();}
function trangeQuery(id){
  var st=trangeState(id);var q=new URLSearchParams();
  function sec(d){return Math.floor(d.getTime()/1000);}
  if(st.preset==='custom'){if(st.from)q.set('from',sec(st.from));if(st.to)q.set('to',sec(st.to));return q;}
  if(st.preset==='today'){q.set('from',sec(trangeMidnight()));return q;}
  if(st.preset==='0'){q.set('hours','0');return q;}
  q.set('hours',st.preset);return q;
}
function trangeLabel(id){
  var st=trangeState(id);var found=TRANGE_PRESETS.filter(function(p){return p[0]===st.preset;})[0];
  if(st.preset!=='custom')return found?found[1]:'';
  if(!st.from&&!st.to)return '自定义';
  function f(d){return d?(d.getMonth()+1)+'-'+String(d.getDate()).padStart(2,'0')+' '+String(d.getHours()).padStart(2,'0')+':'+String(d.getMinutes()).padStart(2,'0'):'…';}
  return f(st.from)+' → '+f(st.to);
}

async function loadUsage(){
  var q=trangeQuery('usRange');
  var up='/panel/api/usage?'+q.toString();
  var cached=cachedData(up);
  if(cached){try{renderUsageData(cached);}catch(e){}}
  var d=await api('GET',up);
  if(d.error){$('usageBody').innerHTML='<tr><td colspan="8"><div class="empty">'+esc(d.error)+'</div></td></tr>';return;}
  usageData=d;
  renderUsageData(d);
}
// renderUsageData 只负责「把一份 usage 数据画出来」，拆出来给缓存先画用。
function renderUsageData(d){
  var byAg=d.by_account||{},byMd=d.by_model||{};
  var win=d.window_days||[];
  // 模型下拉（选项来自当前窗口实际出现过流量的模型，选择记忆到 localStorage）
  var sel=$('usModel');
  if(sel){
    var ms=Object.keys(byMd).slice().sort(function(a,b){return (Number((byMd[b]||{}).prompt_tokens||0)+Number((byMd[b]||{}).completion_tokens||0))-(Number((byMd[a]||{}).prompt_tokens||0)+Number((byMd[a]||{}).completion_tokens||0));});
    var cur=localStorage.getItem('gw7.usModel')||'';
    usModelSel=ms.indexOf(cur)>=0?cur:'';
    sel.innerHTML='<option value="">全部模型</option>'+ms.map(function(k2){return '<option value="'+esc(k2)+'"'+(k2===usModelSel?' selected':'')+'>'+esc(k2.replace('|',' · '))+'</option>';}).join('');
  }
  var sum=function(o,f){var n=0;Object.keys(o||{}).forEach(function(k2){n+=Number((o[k2]||{})[f]||0);});return n;};
  // 选中模型时：totals 换成该模型聚合（wb2api 口径）
  var effAg=byAg;
  if(usModelSel){var mm=byMd[usModelSel]||{};effAg={__sel:{requests:mm.requests||0,errors:mm.errors||0,prompt_tokens:mm.prompt_tokens||0,completion_tokens:mm.completion_tokens||0}};}
  var k=$('usStats');
  if(k){
    var tr=sum(effAg,'requests'),tp=sum(effAg,'prompt_tokens'),tc=sum(effAg,'completion_tokens'),er=sum(effAg,'errors');
    k.innerHTML=
      '<div class="stat"><div class="v">'+fmtTok(tr)+'</div><div class="k">请求数</div></div>'+
      '<div class="stat"><div class="v">'+fmtTok(tp)+' / '+fmtTok(tc)+'</div><div class="k">Prompt / Completion</div></div>'+
      '<div class="stat"><div class="v">'+fmtTok(tp+tc)+'</div><div class="k">合计 Token</div></div>'+
      '<div class="stat"><div class="v">'+fmtTok(er)+'</div><div class="k">失败</div></div>';
  }
  var winLbl=trangeLabel('usRange');
  $('usageSummary').textContent=winLbl+' · '+win.length+' 天有数据';
  // 明细表：按模型 / 按账号（都按所选窗口）
  if(usDim==='model'){
    var rows=Object.keys(byMd).map(function(k2){
      var p=k2.indexOf('|');var ag=p>0?k2.slice(0,p):'',mid=p>0?k2.slice(p+1):k2;
      var t=byMd[k2]||{};
      return {key:mid,ag:ag,requests:t.requests||0,errors:t.errors||0,prompt_tokens:t.prompt_tokens||0,completion_tokens:t.completion_tokens||0,total_tokens:(t.prompt_tokens||0)+(t.completion_tokens||0)};
    });
    if(usModelSel)rows=rows.filter(function(r){return (r.ag+'|'+r.key)===usModelSel;});
    sortDim(rows);
    $('usDimHead').innerHTML='<tr><th>模型</th><th>agent</th><th class="num">请求</th><th class="num">失败</th><th class="num">Prompt</th><th class="num">Completion</th><th class="num">合计</th></tr>';
    $('usDimNote').textContent=rows.length+' 行（'+winLbl+'）';
    $('usageModelBody').innerHTML=rows.length?rows.map(function(r){
      return '<tr><td>'+esc(r.key)+'</td><td><span class="tag mute">'+esc(r.ag)+'</span></td>'+
        '<td class="num">'+fmtTok(r.requests)+'</td><td class="num">'+fmtTok(r.errors)+'</td>'+
        '<td class="num">'+fmtTok(r.prompt_tokens)+'</td><td class="num">'+fmtTok(r.completion_tokens)+'</td>'+
        '<td class="num">'+fmtTok(r.total_tokens)+'</td></tr>';
    }).join(''):'<tr><td colspan="7"><div class="empty">所选时间范围内没有按模型的用量记录</div></td></tr>';
  } else {
    var ags=Object.keys(byAg).map(function(k2){var t=byAg[k2]||{};return {key:k2,requests:t.requests||0,errors:t.errors||0,prompt_tokens:t.prompt_tokens||0,completion_tokens:t.completion_tokens||0,total_tokens:(t.prompt_tokens||0)+(t.completion_tokens||0)};});
    sortDim(ags);
    $('usDimHead').innerHTML='<tr><th>账号</th><th class="num">请求</th><th class="num">失败</th><th class="num">Prompt</th><th class="num">Completion</th><th class="num">合计</th></tr>';
    $('usDimNote').textContent=ags.length+' 行（'+winLbl+'）';
    $('usageModelBody').innerHTML=ags.length?ags.map(function(r){
      return '<tr><td><span class="tag mute">'+esc(r.key)+'</span></td><td class="num">'+fmtTok(r.requests)+'</td><td class="num">'+fmtTok(r.errors)+'</td>'+
        '<td class="num">'+fmtTok(r.prompt_tokens)+'</td><td class="num">'+fmtTok(r.completion_tokens)+'</td><td class="num">'+fmtTok(r.total_tokens)+'</td></tr>';
    }).join(''):'<tr><td colspan="6"><div class="empty">所选时间范围内没有用量记录</div></td></tr>';
  }
  // 时序图：按天柱状（窗口内每日 prompt/completion）
  var ch=$('usChart');
  if(ch){
    var se=d.series||[];
    if(!se.length){ch.innerHTML='<div class="hint" style="padding:10px">所选时间范围内没有逐日数据</div>';}
    else{
      var mx=Math.max.apply(null,se.map(function(x){return Number(x.total||0);}).concat([1]));
      ch.innerHTML='<div class="usbars">'+se.map(function(x){
        var hp=Math.max(2,Math.round(Number(x.prompt||0)/mx*100)),hc=Math.max(2,Math.round(Number(x.completion||0)/mx*100));
        return '<div class="usbar-col" title="'+esc(x.day)+' prompt '+fmtTok(x.prompt)+' completion '+fmtTok(x.completion)+'">'+
          '<div class="usbar-stack"><i class="c" style="height:'+hc+'%"></i><i class="p" style="height:'+hp+'%"></i></div>'+
          '<span class="tk">'+esc(String(x.day).slice(5))+'</span></div>';
      }).join('')+'</div>';
    }
  }
  // 按 agent 汇总表（窗口内）
  var tb=$('usageBody');
  var agents=Object.keys(byAg);
  if(!agents.length){tb.innerHTML='<tr><td colspan="8"><div class="empty">所选时间范围内没有用量记录（用 /v1 发一次请求就会记）</div></td></tr>';return;}
  tb.innerHTML=agents.map(function(a){var t=byAg[a]||{};
    var tt=(t.prompt_tokens||0)+(t.completion_tokens||0);
    return '<tr><td><span class="tag mute">'+esc(a)+'</span></td>'+
      '<td class="num">'+fmtTok(t.requests||0)+'</td>'+
      '<td class="num">'+(t.ok||0)+' / '+(t.errors||0)+'</td>'+
      '<td class="num">'+fmtTok(t.prompt_tokens||0)+'</td>'+
      '<td class="num">'+fmtTok(t.completion_tokens||0)+'</td>'+
      '<td class="num">'+fmtTok(tt)+'</td>'+
      '<td class="num">'+fmtTok((d.total||{})[a]?(d.total[a].requests||0):0)+'</td>'+
      '<td class="num">'+fmtTok((d.total||{})[a]?((d.total[a].prompt_tokens||0)+(d.total[a].completion_tokens||0)):0)+'</td></tr>';
  }).join('');
}
function sortDim(rows){
  var f=usSort==='requests'?'requests':usSort==='errors'?'errors':'total_tokens';
  rows.sort(function(a,b){return Number(b[f]||0)-Number(a[f]||0);});
}
if($('usDimTabs'))$('usDimTabs').onclick=function(e){var b=e.target.closest('button[data-dim]');if(!b)return;usDim=b.getAttribute('data-dim');document.querySelectorAll('#usDimTabs button').forEach(function(x){x.classList.toggle('on',x===b);});loadUsage();};
if($('usSort'))$('usSort').onchange=function(){usSort=this.value;loadUsage();};
if($('usRange'))trangeBind('usRange',loadUsage);
if($('usModel'))$('usModel').onchange=function(){localStorage.setItem('gw7.usModel',this.value);usModelSel=this.value;loadUsage();};
function fmtTok(n){n=Number(n||0);if(n>=1e9)return (n/1e9).toFixed(2)+'B';if(n>=1e6)return (n/1e6).toFixed(2)+'M';if(n>=1e3)return (n/1e3).toFixed(1)+'k';return String(n);}

var lastPackages=[];
async function loadPackages(){
  var apply=function(d){
    var ps=d.packages||[];lastPackages=ps;
    $('pkgSummary').textContent='共 '+ps.length+' 个包';
    renderPackages(ps);
  };
  var d=await apiFirst('/panel/api/packages',apply);
  if(d&&d.error){$('pkgBody').innerHTML='<tr><td colspan="8"><div class="empty">'+esc(d.error)+'</div></td></tr>';$('pkCards').innerHTML='';$('pkExpiry').innerHTML='';}
}
function daysLeft(t){if(!t)return null;var x=new Date(t);if(isNaN(x))return null;var d=(x.getTime()-Date.now())/86400000;return d;}
function expiryColor(days){if(days==null)return 'var(--ink-3)';if(days<0)return 'var(--ink-3)';if(days<=3)return 'var(--bad)';if(days<=14)return 'var(--warn)';return 'var(--ok)';}
function renderPackages(ps){
  // 按 agent 聚合账户卡（每 agent 一张，显示余额、来源构成、到期条）
  var byAg={};ps.forEach(function(p){var a=p.agent||'?';if(!byAg[a])byAg[a]={agent:a,items:[]};byAg[a].items.push(p);});
  var ags=Object.keys(byAg);
  $('pkCards').innerHTML=ags.map(function(a){
    var it=byAg[a].items;var remain=0;it.forEach(function(p){remain+=Number(p.remain||0);});
    // 来源构成条：按包名分组
    var byName={};it.forEach(function(p){var n=p.name||'(未命名)';byName[n]=(byName[n]||0)+Number(p.remain||0);});
    var tmax=Math.max(1,remain);
    var bar=Object.keys(byName).map(function(n){var w=Math.round(byName[n]/tmax*100);return '<i style="width:'+w+'%;background:var(--accent)" title="'+esc(n)+' '+fmtK(byName[n])+'"></i>';}).join('');
    // 到期分布条：按 days 排序设色
    var sorted=it.slice().sort(function(x,y){return (daysLeft(x.expire_at)||9999)-(daysLeft(y.expire_at)||9999);});
    var ebar=sorted.map(function(p){var dl=daysLeft(p.expire_at);var c=expiryColor(dl);return '<i style="flex:'+Math.max(1,Math.round(Number(p.remain||0)))+' 1 0;background:'+c+'" title="'+esc(p.name)+' '+fmtK(p.remain)+' 到期 '+fmtTime(p.expire_at)+'"></i>';}).join('');
    // 最近到期（用户要求：卡片后面加「还有多少积分、多久过期」，只写最近的）
    var nextP=null;
    it.forEach(function(p){if(Number(p.remain||0)<=0||!p.expire_at)return;if(!nextP||daysLeft(p.expire_at)<daysLeft(nextP.expire_at))nextP=p;});
    var near='';
    if(nextP){var nd=daysLeft(nextP.expire_at);var nlbl=nd==null?'':(nd<=0?'已过期':(nd<1?Math.round(nd*24)+'小时后过期':'约'+Math.round(nd)+'天后过期'));
      near='<div class="pk-near" style="color:'+expiryColor(nd)+'">最近到期 '+fmtK(nextP.remain)+' · '+nlbl+'（'+fmtTime(nextP.expire_at)+'）</div>';}
    else near='<div class="pk-near">没有带到期时间的剩余积分</div>';
    return '<div class="pk-card"><div class="who"><span class="nm">'+esc(a)+'</span></div>'+
      '<div class="big">'+fmtK(remain)+'</div>'+
      '<div class="sub">共 '+it.length+' 个包</div>'+
      near+
      '<div class="mixbar">'+bar+'</div>'+
      '<div class="expirybar">'+ebar+'</div></div>';
  }).join('');
  // 到期分布：按日期分组汇总
  var byDay={};ps.forEach(function(p){if(!p.expire_at)return;var k=String(p.expire_at).slice(0,10);byDay[k]=(byDay[k]||0)+Number(p.remain||0);});
  var days=Object.keys(byDay).sort();
  $('pkExpiryNote').textContent=days.length?days.length+' 个到期日':'';
  if(!days.length){$('pkExpiry').innerHTML='<div class="pk-expiry-empty">暂无到期数据</div>';return;}
  var maxv=Math.max.apply(null,days.map(function(k){return byDay[k];}).concat([1]));
  var lastd=days[days.length-1];var dl=daysLeft(lastd);
  var head='<div class="pk-expiry-hdr"><span>到期日</span><span>剩余积分</span><b>即将过期</b></div>';
  $('pkExpiry').innerHTML=head+days.map(function(k){
    var v=byDay[k];var w=Math.round(v/maxv*100);var dl=daysLeft(k);var col=expiryColor(dl);
    var lbl='随时';if(dl!=null)lbl=dl<=0?'已过期':(dl<1?''+Math.round(dl*24)+'h':'约'+Math.round(dl)+'天');
    return '<div class="pk-expiry-row"><span>'+esc(String(k).slice(5))+'</span>'+
      '<div class="pk-expiry-track"><i class="pk-expiry-seg" style="width:'+w+'%;--seg-color:'+col+'"></i></div>'+
      '<b>'+lbl+'</b></div>';
  }).join('');
  // 明细：默认到期近的在前
  var tb=$('pkgBody');
  if(!ps.length){tb.innerHTML='<tr><td colspan="8"><div class="empty">暂无额度包</div></td></tr>';return;}
  var rows=ps.slice().sort(function(x,y){return (daysLeft(x.expire_at)||9999)-(daysLeft(y.expire_at)||9999);});
  tb.innerHTML=rows.map(function(p){var dl=daysLeft(p.expire_at);var col=expiryColor(dl);
    return '<tr><td><span class="tag mute">'+esc(p.agent||'')+'</span></td><td>'+esc(p.name||'')+'</td><td class="num">'+(p.total||0)+'</td><td class="num">'+(p.used||0)+'</td><td class="num">'+(p.remain||0)+'</td><td class="hint">'+fmtTime(p.expire_at)+'</td><td class="num" style="color:'+col+'">'+(dl!=null?(Math.round(dl)+'d'):'—')+'</td><td class="hint">'+esc(p.note||'')+'</td></tr>';
  }).join('');
}

async function loadBalHist(){
  var d=await api('GET','/panel/api/balance_history?days=30');
  var ch=$('bhChart'),days=$('bhDays'),tb=$('bhDayTbody');
  if(d.error){tb.innerHTML='<tr><td colspan="7"><div class="empty">'+esc(d.error)+'</div></td></tr>';return;}
  var daily=d.daily||[];
  $('bhNote').textContent='样本 '+((d.samples||0))+' 条';
  // 今日各 agent 获得（第一屏就能看到）
  var todayStr=new Date().toLocaleDateString('sv-SE');
  var todayByAg={};
  daily.forEach(function(f){if(f.day===todayStr){todayByAg[f.agent]=f;}});
  var tkeys=Object.keys(todayByAg);
  if($('bhToday')){
    if(!tkeys.length){$('bhToday').innerHTML='<div class="empty">今天还没有采样（下一次刷新后会显示）</div>';$('bhTodayNote').textContent='';}
    else{
      $('bhToday').innerHTML=tkeys.map(function(a){
        var f=todayByAg[a];var g=Number(f.gained||0);
        return '<div class="ab-card"><div class="ab-name">'+esc(a)+'</div>'+
          '<div class="ab-val" style="color:'+(g>0?'var(--ok)':'var(--ink-3)')+'">'+(g>0?'+':'')+fmtK(g)+'</div>'+
          '<div class="ab-sub">今日获得 · 消耗 '+fmtK(f.consumed||0)+' · '+f.n+' 采样</div></div>';
      }).join('');
      $('bhTodayNote').textContent=tkeys.length+' 家';
    }
  }
  if(!daily.length){ch.innerHTML='';days.innerHTML='';tb.innerHTML='<tr><td colspan="7"><div class="empty">暂无按日数据（需至少两次采样）</div></td></tr>';return;}
  var byDay={};
  daily.forEach(function(f){var k=f.day;if(!byDay[k])byDay[k]={day:k,gained:0,consumed:0,change:0,n:0,full:true,agents:{}};var c=byDay[k];c.gained+=f.gained;c.consumed+=f.consumed;c.change+=f.change;c.n+=f.n;if(!f.full)c.full=false;c.agents[f.agent]=f.gained;});
  var keys=Object.keys(byDay).sort();
  var maxV=Math.max.apply(null,keys.map(function(k){return Math.abs(byDay[k].change);}).concat([1]));
  ch.innerHTML=keys.map(function(k){var c=byDay[k];var h=Math.max(4,Math.round(Math.abs(c.change)/maxV*100));var cls=c.change>0?'gain':c.change<0?'loss':'';return '<div class="b '+cls+'" style="height:'+h+'%" title="'+esc(k)+' 净 '+c.change+'"></div>';}).join('');
  days.innerHTML=keys.map(function(k){return '<span>'+esc(k.slice(5))+'</span>';}).join('');
  var today=new Date().toLocaleDateString('sv-SE');
  tb.innerHTML=keys.slice().reverse().map(function(k){
    var c=byDay[k];var isToday=k===today;
    var ags=Object.keys(c.agents).filter(function(a){return c.agents[a]>0;}).map(function(a){return a+' +'+fmtK(c.agents[a]);}).join(' · ')||'—';
    return '<tr><td><b>'+esc(k)+'</b></td>'+
      '<td class="num" '+ (c.gained>0?'style="color:var(--ok);font-weight:600"':'')+'>'+(c.gained>0?'+'+fmtK(c.gained):'—')+'</td>'+
      '<td class="num" '+(c.consumed>0?'style="color:var(--bad)"':'')+'>'+(c.consumed>0?'-'+fmtK(c.consumed):'—')+'</td>'+
      '<td class="num" '+ (c.change>0?'style="color:var(--ok)"':c.change<0?'style="color:var(--bad)"':'')+'>'+(c.change>0?'+':'')+fmtK(c.change)+'</td>'+
      '<td class="num mute">'+c.n+'</td><td class="hint">'+esc(ags)+'</td><td class="hint">'+(isToday?'今日（采样中）':(c.full?'':'采样不完整'))+'</td></tr>';
  }).join('');
}

async function loadModels(){
  var ag=$('mdlAgent')?$('mdlAgent').value:'';
  var p='/panel/api/models'+(ag?'?agent='+encodeURIComponent(ag):'');
  var tb=$('mdlBody');
  var hasCache=!!cachedData(p);
  // 有上次结果：先直接画（renderModels 里会填 “上次数据” 提示），不等上游。
  if(!hasCache&&tb)tb.innerHTML='<tr><td colspan="5"><div class="empty">查询中…（上游目录可能较慢）</div></td></tr>';
  if(!hasCache&&$('mdlSummary'))$('mdlSummary').textContent='查询中…';
  var d=await apiFirst(p,function(x){
    lastModels=x.models||[];
    renderModels();
  });
  if(d&&d.error&&tb){tb.innerHTML='<tr><td colspan="5"><div class="empty">'+esc(d.error)+'</div></td></tr>';}
}
function renderModels(){
  var q=($('mdlQ').value||'').toLowerCase();
  var ms=lastModels.filter(function(m){if(!q)return true;return (String(m.id)+' '+String(m.name||'')+' '+String(m.description||'')).toLowerCase().indexOf(q)>=0;});
  var sort=$('mdlSort')?$('mdlSort').value:'price_asc';
  var priceOf=function(m){var a=Number(m.input_price||0),b=Number(m.output_price||0);if(a<=0&&b<=0)return Infinity;return a+b;};
  if(sort==='price_asc')ms=ms.slice().sort(function(a,b){var x=priceOf(a),y=priceOf(b);if(x===y)return (b.rate||0)-(a.rate||0);return x-y;});
  if(sort==='rate_asc')ms=ms.slice().sort(function(a,b){var x=a.rate||0,y=b.rate||0;if(x===0&&y!==0)return 1;if(y===0&&x!==0)return -1;return x-y;});
  if(sort==='rate_desc')ms=ms.slice().sort(function(a,b){return (b.rate||0)-(a.rate||0);});
  if(sort==='ctx_desc')ms=ms.slice().sort(function(a,b){return (b.context_window||0)-(a.context_window||0);});
  $('mdlSummary').textContent='共 '+lastModels.length+' 个，显示 '+ms.length;
  // 思考档位：只有确实有数据的列才占地方（与价格/倍率同一规则）
  var anyThink=ms.some(function(m){return m.thinking||(m.efforts&&m.efforts.length)||m.default_effort;});
  var cols=[{k:'model',label:'模型'},{k:'price',label:'价格 / 倍率'},{k:'ctx',label:'上下文 / 输出'}];
  if(anyThink)cols.push({k:'think',label:'思考档位'});
  var head=$('mdlHead');
  if(head)head.innerHTML='<tr>'+cols.map(function(c){return '<th'+(c.k==='price'||c.k==='ctx'||c.k==='think'?' class="num"':'')+'>'+c.label+'</th>';}).join('')+'</tr>';
  var tb=$('mdlBody');
  if(!ms.length){tb.innerHTML='<tr><td colspan="'+cols.length+'"><div class="empty">'+(lastModels.length?'没有匹配':'暂无模型（需要先登录账号）')+'</div></td></tr>';return;}
  var fmtCtx=function(n){n=Number(n||0);if(n>=1e6)return (n/1e6).toFixed(1)+'M';if(n>=1e3)return Math.round(n/1e3)+'k';return String(n);};
  tb.innerHTML=ms.map(function(m){
    var priceCell;
    if(Number(m.input_price||0)>0||Number(m.output_price||0)>0)priceCell=Number(m.input_price||0).toFixed(2)+' / '+Number(m.output_price||0).toFixed(2);
    else if(Number(m.rate||0)>0)priceCell='x'+Number(m.rate).toFixed(2);
    else priceCell='—';
    var ctxCell=fmtCtx(m.context_window)+(Number(m.max_output||0)>0?' / '+fmtCtx(m.max_output):'');
    var thinkCell='—';
    if(m.efforts&&m.efforts.length)thinkCell=(m.default_effort?'默认 '+esc(m.default_effort)+' · ':'')+esc(m.efforts.join(' / '));
    else if(m.default_effort)thinkCell='默认 '+esc(m.default_effort);
    else if(m.thinking)thinkCell='支持';
    var first='<tr class="mdl-r1">'+
      '<td class="mdl-model"><b>'+esc(m.name||m.id)+'</b><div class="note"><span class="tag mute">'+esc(m.agent)+'</span> '+esc(m.id)+'</div></td>'+
      '<td class="num">'+priceCell+'</td>'+
      '<td class="num">'+ctxCell+'</td>'+
      (anyThink?'<td class="num">'+thinkCell+'</td>':'')+'</tr>';
    var desc=(m.description||'');
    var second=desc?'<tr class="mdl-r2"><td colspan="'+cols.length+'" class="hint mdl-desc-col">'+esc(desc)+'</td></tr>':'';
    return first+second;
  }).join('');
}

async function loadAccess(){
  var a=await api('GET','/panel/api/access');
  axData=a||{};
  if($('axInfo')){
    $('axInfo').innerHTML=[['Base URL · OpenAI',a.openai_base_url||'—'],['Base URL · Claude',a.claude_base_url||'—'],['鉴权',a.auth_header||'—']].map(function(f){
      return '<div class="fld"><span class="lb">'+esc(f[0])+'</span><div class="inline"><input readonly value="'+esc(f[1])+'"><button type="button" class="xs" data-copy="'+esc(f[1])+'">复制</button></div></div>';
    }).join('')+'<div class="hint">OpenAI SDK 填含 /v1 的；Claude Code 填不包含 /v1 的那个。两套共用同一批 Key。</div>';
    $('axInfo').querySelectorAll('[data-copy]').forEach(function(b){b.onclick=function(){try{navigator.clipboard.writeText(b.getAttribute('data-copy'));b.textContent='已复制';setTimeout(function(){b.textContent='复制';},1500);}catch(e){}};});
  }
  $('axNote').textContent=a.has_dkeys?'下游 Key 可用':'内置密钥模式';
  loadKeys();
  loadConfig();
}
async function loadKeys(){
  var d=await api('GET','/panel/api/dkeys');
  var tb=$('dkBody');
  if(d.error){tb.innerHTML='<tr><td colspan="7"><div class="empty">'+esc(d.error)+'</div></td></tr>';return;}
  var ks=d.keys||[];
  $('dkNote').textContent=ks.length+' 把';
  if(!ks.length){tb.innerHTML='<tr><td colspan="7"><div class="empty">还没有下游 Key，点「创建 Key」生成一把分发给客户端</div></td></tr>';return;}
  tb.innerHTML=ks.map(function(k){
    var lim=(k.max_concurrent||0)+' / '+(k.rate_per_minute||0);
    var used=fmtK(k.used_credits||0)+' · '+(k.req_count||0)+' 次';
    return '<tr><td>'+esc(k.name||'(未命名)')+'</td><td class="mono">'+esc(k.summary||'')+'</td><td class="num">'+(k.unlimited?'不限':fmtK(k.credit_limit))+'</td><td class="num">'+lim+'</td><td class="num">'+used+'</td><td>'+(k.enabled?'<span class="tag ok">启用</span>':'<span class="tag mute">停用</span>')+'</td>'+
      '<td class="acts"><div class="acts-inner"><button class="xs ghost" data-dk-toggle="'+k.id+'" data-on="'+(k.enabled?'0':'1')+'">'+(k.enabled?'停用':'启用')+'</button><button class="xs ghost danger" data-dk-del="'+k.id+'">删除</button></div></td></tr>';
  }).join('');
  tb.querySelectorAll('[data-dk-toggle]').forEach(function(b){b.onclick=async function(){await api('POST','/panel/api/dkeys/'+b.getAttribute('data-dk-toggle')+'/toggle',{enabled:b.getAttribute('data-on')==='1'});loadKeys();};});
  tb.querySelectorAll('[data-dk-del]').forEach(function(b){b.onclick=async function(){if(!confirm('删除这把 Key？用它的客户端会立即 401。'))return;await api('POST','/panel/api/dkeys/'+b.getAttribute('data-dk-del')+'/remove',{});loadKeys();};});
}
$('btnDkNew').onclick=async function(){
  var name=prompt('Key 名称（备注，可空）','')||'';
  var unlimited=confirm('不限额度？\n确定 = 不限额\n取消 = 接下来输入积分上限');
  var credit=0;
  if(!unlimited)credit=Number(prompt('累计积分上限','100')||'0')||0;
  var d=await api('POST','/panel/api/dkeys',{name:name,unlimited:unlimited,credit_limit:credit});
  if(d.error){alert('创建失败：'+d.error);return;}
  if(d.secret){prompt('新 Key 已创建（完整密钥只显示这一次，请复制保存）：',d.secret);try{navigator.clipboard.writeText(d.secret);}catch(e){}}
  loadKeys();
};

async function loadConfig(){
  var d=await api('GET','/panel/api/config');
  if(d.error){$('cfgState').textContent='';return;}
  $('cfgState').innerHTML=d.api_key_empty?'当前：空（不鉴权）':'当前：已设置';
  $('cfgInfo').textContent='监听 '+(d.listen||'-')+' · '+(d.routes||[]).join(' , ');
}
$('btnSaveKey').onclick=async function(){var v=$('cfgKey').value.trim();var r=await api('POST','/panel/api/settings/api_key',{api_key:v});if(r.error){alert(r.error);return;}loadConfig();};

async function loadLogs(){
  var d=await api('GET','/panel/api/logs');
  if(d.error){$('logList').textContent=d.error;return;}
  var ls=(d.logs||[]).slice(-200).reverse();
  $('logList').textContent=ls.map(function(l){return fmtTime(l.at)+' ['+l.level+'] '+(l.agent||'')+' '+l.msg;}).join('\n')||'暂无日志';
}
$('btnUsage').onclick=loadUsage;$('btnPkg').onclick=loadPackages;$('btnBh').onclick=loadBalHist;$('btnModels').onclick=loadModels;$('btnLogs').onclick=loadLogs;
$('mdlQ').oninput=renderModels;
if($('mdlAgent'))$('mdlAgent').onchange=loadModels;
if($('mdlSort'))$('mdlSort').onchange=renderModels;

(async function(){
  var h=(location.hash||'#accounts').slice(1);show(V[h]?h:'accounts');
  loadOverview();setInterval(loadOverview,8000);
  setInterval(function(){if(!$('view-accounts').hidden)loadAccounts();},60000);
  // 后台预热：面板一打开就并行把四个慢接口的响应灌进缓存。
  // 用户之后点「积分构成 / 模型与档位 / 余额趋势 / 用量」时命中 sessionStorage，
  // 不再等待上游（这几个接口首次要打四家上游，实测 5~10s）。
  ['/panel/api/packages','/panel/api/models','/panel/api/balance_history?days=30',
   '/panel/api/usage?hours=72'].forEach(function(u){api('GET',u).catch(function(){});});
})();
</script></body></html>`
