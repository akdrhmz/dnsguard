package main

// Ayar paneli: tek dosya, gömülü HTML/CSS/JS.
// Aydınlık/koyu tema: sistem temasını izler (otomatik), elle de seçilebilir.
const settingsHTML = `<!doctype html>
<html lang="tr" data-theme="dark">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>dnsguard — ayarlar</title>
<style>
  :root[data-theme="dark"]{
    --bg:#12151a; --bg2:#233043; --fg:#e8eaf0; --muted:#9aa1ad;
    --card:rgba(255,255,255,.06); --stroke:rgba(255,255,255,.12); --field:rgba(0,0,0,.28);
    --accent:#4aa8ff; --ok:#2fbf71; --bad:#e5533d; --warn:#e3a01e;
    --shadow:0 18px 50px rgba(0,0,0,.35);
  }
  :root[data-theme="light"]{
    --bg:#eff2f7; --bg2:#dbe6f5; --fg:#151a21; --muted:#5d6673;
    --card:rgba(255,255,255,.72); --stroke:rgba(16,24,40,.12); --field:rgba(255,255,255,.9);
    --accent:#1a73e8; --ok:#1e9e57; --bad:#c7351f; --warn:#a97400;
    --shadow:0 18px 50px rgba(20,32,56,.14);
  }
  *{box-sizing:border-box}
  body{margin:0;min-height:100vh;color:var(--fg);
    background:radial-gradient(900px 480px at 15% -10%,var(--bg2) 0%,var(--bg) 60%);
    font:14px/1.45 "Noto Sans","Segoe UI",system-ui,sans-serif;padding:22px}
  .wrap{max-width:660px;margin:0 auto}
  header{display:flex;align-items:flex-start;gap:12px;margin-bottom:16px;flex-wrap:wrap}
  h1{font-size:18px;font-weight:650;margin:0}
  .sub{color:var(--muted);font-size:12px;margin-top:2px}
  .seg{margin-left:auto;display:flex;border:1px solid var(--stroke);border-radius:10px;overflow:hidden;background:var(--card)}
  .seg button{border:0;background:transparent;color:var(--muted);font:inherit;font-size:12px;padding:7px 11px;cursor:pointer}
  .seg button[aria-pressed="true"]{background:var(--accent);color:#fff}
  .card{background:var(--card);border:1px solid var(--stroke);border-radius:16px;padding:16px;
    backdrop-filter:blur(16px);box-shadow:var(--shadow);margin-bottom:14px}
  .status{display:flex;align-items:center;gap:10px;font-size:17px;font-weight:650}
  .dot{width:11px;height:11px;border-radius:50%;background:var(--muted);box-shadow:0 0 14px currentColor;flex:0 0 auto}
  .dot.on{background:var(--ok);color:var(--ok)}
  .dot.warn{background:var(--warn);color:var(--warn)}
  .dot.off{background:var(--bad);color:var(--bad)}
  .stats{display:grid;grid-template-columns:repeat(3,1fr);gap:8px;margin-top:14px}
  .stat{background:var(--field);border:1px solid var(--stroke);border-radius:11px;padding:9px 11px}
  .stat b{display:block;font-size:16px;font-weight:650}
  .stat span{color:var(--muted);font-size:11px}
  .row{display:grid;grid-template-columns:132px 1fr;gap:10px;align-items:center;margin-bottom:11px}
  @media(max-width:520px){ .row{grid-template-columns:1fr} .stats{grid-template-columns:1fr 1fr} }
  label{color:var(--muted);font-size:13px}
  input[type=text]{width:100%;padding:9px 11px;border-radius:10px;border:1px solid var(--stroke);
    background:var(--field);color:var(--fg);font:inherit}
  input[type=text]:focus{outline:none;border-color:var(--accent);box-shadow:0 0 0 3px color-mix(in srgb,var(--accent) 22%,transparent)}
  .btn{display:inline-flex;align-items:center;gap:6px;padding:8px 14px;border-radius:10px;border:1px solid var(--stroke);
    background:var(--card);color:var(--fg);cursor:pointer;font:inherit}
  .btn:hover{border-color:var(--accent)}
  .btn.primary{background:var(--accent);border-color:transparent;color:#fff;font-weight:600}
  .btn.ghost{background:transparent}
  .foot{display:flex;gap:8px;flex-wrap:wrap;align-items:center}
  .foot .sp{flex:1}
  .hint{color:var(--muted);font-size:12px;margin-top:8px;min-height:16px}
  .muted{color:var(--muted)}
  .sw{display:flex;align-items:center;gap:10px;margin:4px 0 12px}
  .switch{position:relative;width:42px;height:24px;border-radius:99px;background:var(--stroke);cursor:pointer;border:0}
  .switch::after{content:"";position:absolute;top:3px;left:3px;width:18px;height:18px;border-radius:50%;background:var(--fg);transition:.18s}
  .switch[aria-checked="true"]{background:var(--accent)}
  .switch[aria-checked="true"]::after{left:21px;background:#fff}
  pre{margin:0;padding:11px;border-radius:11px;background:var(--field);border:1px solid var(--stroke);
    font:12px/1.5 ui-monospace,monospace;overflow:auto;white-space:pre-wrap;color:var(--fg)}
  a{color:var(--accent);text-decoration:none}
  .err{color:var(--bad);font-size:12px;margin-top:8px;word-break:break-word}
</style>
</head>
<body><div class="wrap">
  <header>
    <div>
      <h1>Reklam engelleme</h1>
      <div class="sub" id="sub">dnsguard · yerel DoH yönlendirici</div>
    </div>
    <div class="seg" role="group" aria-label="Tema">
      <button id="th-auto">Otomatik</button>
      <button id="th-light">Aydınlık</button>
      <button id="th-dark">Koyu</button>
    </div>
  </header>

  <div class="card">
    <div class="status"><span class="dot" id="dot"></span><span id="status">…</span></div>
    <div class="stats">
      <div class="stat"><b id="s-q">–</b><span>sorgu</span></div>
      <div class="stat"><b id="s-b">–</b><span>engellenen</span></div>
      <div class="stat"><b id="s-up">–</b><span>çalışma süresi</span></div>
    </div>
    <div class="foot" style="margin-top:14px">
      <button class="btn primary" id="btnToggle">Aç / Kapat</button>
      <button class="btn" id="btnTest">Test et</button>
      <button class="btn" id="btnRestart">Yeniden başlat</button>
    </div>
    <div class="hint" id="hint"></div>
    <div class="err" id="err"></div>
  </div>

  <div class="card" id="cardTop" hidden>
    <div class="foot" style="margin-bottom:8px">
      <b style="font-size:13px">En çok engellenen</b><span class="sp"></span>
      <span class="hint" style="margin:0">bu oturum</span>
    </div>
    <ol id="topList" style="margin:0;padding-left:20px;font-size:13px;line-height:1.7"></ol>
  </div>

  <div class="card">
    <div class="row"><label for="upstream">DoH adresi</label><input type="text" id="upstream" placeholder="https://dns.example.com/dns-query"></div>
    <div class="row"><label for="bootstrap">Bootstrap DNS</label><input type="text" id="bootstrap" placeholder="1.1.1.1"></div>
    <div class="row"><label for="listen">Dinleme adresi</label><input type="text" id="listen" placeholder="127.0.0.1:5399"></div>
    <div class="row"><label for="panel">Panel adresi</label><input type="text" id="panel" placeholder="https://adguard.example.com"></div>
    <div class="sw">
      <button class="switch" id="swAuto" role="switch" aria-checked="false" aria-label="Açılışta aç"></button>
      <span>Bilgisayar açılınca engelleme açık olsun</span>
    </div>
    <div class="foot">
      <span class="sp"></span>
      <button class="btn" id="btnPanel">Panel</button>
      <button class="btn primary" id="btnSave">Kaydet</button>
    </div>
    <div class="hint" id="cfgHint"></div>
  </div>

  <div class="card">
    <div class="foot" style="margin-bottom:10px">
      <b style="font-size:13px">Tanı</b><span class="sp"></span>
      <button class="btn ghost" id="btnDiag">Yenile</button>
    </div>
    <pre id="diag">…</pre>
  </div>

  <div class="hint">Yönlendirme sistem geneldir; kapatınca internet normale döner. Bu panel yalnız 127.0.0.1'de dinler.</div>
</div>
<script>
const $ = s => document.querySelector(s);
const F = {upstream:'#upstream', bootstrap:'#bootstrap', listen:'#listen', panel:'#panel'};

// ---- tema ----
const mq = window.matchMedia('(prefers-color-scheme: dark)');
function applyTheme(){
  const t = localStorage.getItem('dg-theme') || 'auto';
  const dark = t === 'dark' || (t === 'auto' && mq.matches);
  document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light');
  for (const [id, v] of [['#th-auto','auto'],['#th-light','light'],['#th-dark','dark']]) {
    $('#' + id.slice(1)).setAttribute('aria-pressed', String(t === v));
  }
}
function setTheme(t){ localStorage.setItem('dg-theme', t); applyTheme(); }
$('#th-auto').onclick = () => setTheme('auto');
$('#th-light').onclick = () => setTheme('light');
$('#th-dark').onclick = () => setTheme('dark');
mq.addEventListener('change', applyTheme);
applyTheme();

// ---- api ----
async function api(path, opts){ const r = await fetch(path, opts); try { return await r.json(); } catch(e){ return {}; } }
const post = p => api(p, {method:'POST'});
const num = n => (n === undefined || n === null) ? '–' : String(n).replace(/\B(?=(\d{3})+(?!\d))/g, '.');
function uptime(iso){
  if (!iso) return '–';
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 3600) return Math.floor(s / 60) + ' dk';
  if (s < 86400) return Math.floor(s / 3600) + ' sa ' + Math.floor((s % 3600) / 60) + ' dk';
  return Math.floor(s / 86400) + ' g';
}

async function refresh(){
  const st = await api('/api/state');
  const s = st.status || '…';
  const on = !!st.on;
  $('#status').textContent = s;
  $('#sub').textContent = 'dnsguard v' + (st.version || '?') + ' · ' + (st.os || '') + ' · yerel DoH yönlendirici';
  $('#dot').className = 'dot ' + (s === 'AÇIK' ? 'on' : (s.indexOf('sorunlu') >= 0 ? 'warn' : 'off'));
  $('#hint').textContent = on ? 'Engelleme açık; DNS soruları yerel proxy' + (st.config && st.config.upstream ? ' → ' + st.config.upstream : '') + ' üzerinden gidiyor.' : 'Engelleme kapalı; internet normal DNS ile çalışıyor.';
  const stats = st.stats || {};
  $('#s-q').textContent = num(stats.queries);
  $('#s-b').textContent = num(stats.blocked);
  $('#s-up').textContent = uptime(stats.since);
  const top = stats.top || [];
  $('#cardTop').hidden = top.length === 0;
  if (top.length) {
    $('#topList').innerHTML = top.map(t => '<li><span>' + t.name + '</span> <span class="muted">×' + t.count + '</span></li>').join('');
  }
  const c = st.config || {};
  for (const k in F) if (document.activeElement.id !== k) $(F[k]).value = c[k] || '';
  $('#swAuto').setAttribute('aria-checked', String(!!st.autostart));
  $('#err').textContent = st.error ? ('Son hata: ' + st.error) : '';
}

$('#btnToggle').onclick = async () => { await post('/api/toggle'); refresh(); };
$('#btnTest').onclick = async () => {
  const r = await api('/api/test');
  const up = r.upstream || {}, fl = r.filter || {};
  $('#hint').textContent = 'upstream: ' + (up.ok ? '✓ ' : '✗ ') + (up.message || '') + ' · filtre: ' + (fl.ok ? '✓ ' : '✗ ') + (fl.message || '');
};
$('#btnRestart').onclick = async () => { await post('/api/restart'); refresh(); };
$('#btnDiag').onclick = async () => {
  const d = await api('/api/diag');
  $('#diag').textContent = (d.lines || []).join('\n');
};
$('#btnSave').onclick = async () => {
  const body = {};
  for (const k in F) body[k] = $(F[k]).value.trim();
  const r = await api('/api/config', {method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(body)});
  $('#cfgHint').textContent = r.ok ? 'Kaydedildi.' : ('Hata: ' + (r.error || ''));
  refresh();
};
$('#swAuto').onclick = async () => {
  const cur = $('#swAuto').getAttribute('aria-checked') === 'true';
  await api('/api/autostart', {method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({on: !cur})});
  refresh();
};
$('#btnPanel').onclick = () => { const v = $('#panel').value.trim(); if (v) window.open(v, '_blank'); };

refresh();
$('#btnDiag').click();
setInterval(refresh, 3000);
</script>
</body></html>`
