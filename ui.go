package main

// Ayar paneli: tek dosya, gömülü HTML/CSS/JS.
// Tema: sistem temasını izler (otomatik), elle de seçilebilir (aydınlık/koyu).

const settingsHTML = `<!doctype html>
<html lang="tr" data-theme="dark">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>dnsguard — reklam engelleme</title>
<style>
  :root[data-theme="dark"]{
    --bg:#0e1116; --bg2:#1a2740; --panel:#151a22; --panel2:#1b2230;
    --fg:#e9edf5; --muted:#98a2b3; --stroke:rgba(255,255,255,.09);
    --field:rgba(255,255,255,.04); --field-focus:rgba(255,255,255,.07);
    --accent:#5b9dff; --accent-fg:#08111f;
    --ok:#34c979; --bad:#f0654f; --warn:#f0b32e;
    --shadow:0 24px 60px rgba(0,0,0,.45);
  }
  :root[data-theme="light"]{
    --bg:#f4f6fb; --bg2:#dfe9fb; --panel:#ffffff; --panel2:#f7f9fd;
    --fg:#111826; --muted:#5b6675; --stroke:rgba(16,24,40,.10);
    --field:#f2f5fa; --field-focus:#ffffff;
    --accent:#2563eb; --accent-fg:#ffffff;
    --ok:#0f9d58; --bad:#d93025; --warn:#b17300;
    --shadow:0 18px 44px rgba(23,37,84,.10);
  }
  *{box-sizing:border-box}
  html,body{margin:0}
  body{
    min-height:100vh; color:var(--fg); background:var(--bg);
    background-image:
      radial-gradient(1100px 520px at 12% -12%, var(--bg2) 0%, transparent 60%),
      radial-gradient(700px 420px at 100% 0%, color-mix(in srgb, var(--accent) 14%, transparent) 0%, transparent 55%);
    background-attachment:fixed;
    font:15px/1.5 "Inter","Noto Sans","Segoe UI",system-ui,-apple-system,sans-serif;
    -webkit-font-smoothing:antialiased;
    padding:26px 16px 48px;
  }
  .wrap{max-width:720px;margin:0 auto}

  /* ---- üst bar ---- */
  header{display:flex;align-items:center;gap:12px;margin-bottom:20px;flex-wrap:wrap}
  .brand{display:flex;align-items:center;gap:11px;min-width:0}
  .logo{width:38px;height:38px;border-radius:12px;flex:0 0 auto;
    background:linear-gradient(150deg,var(--accent),color-mix(in srgb,var(--accent) 55%,#000));
    display:grid;place-items:center;box-shadow:0 8px 22px color-mix(in srgb,var(--accent) 35%,transparent)}
  .logo svg{width:20px;height:20px;fill:#fff}
  h1{font-size:17px;font-weight:650;margin:0;letter-spacing:-.01em}
  .sub{color:var(--muted);font-size:12px;margin-top:1px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .seg{margin-left:auto;display:inline-flex;padding:3px;gap:2px;border:1px solid var(--stroke);
    border-radius:11px;background:var(--panel)}
  .seg button{border:0;background:transparent;color:var(--muted);font:inherit;font-size:12.5px;
    padding:7px 10px;border-radius:8px;cursor:pointer;line-height:1;min-height:32px}
  .seg button[aria-pressed="true"]{background:var(--accent);color:var(--accent-fg);font-weight:600;box-shadow:0 1px 4px color-mix(in srgb,var(--accent) 40%,transparent)}
  .seg button:focus-visible{outline:2px solid var(--accent);outline-offset:1px}

  /* ---- kartlar ---- */
  .card{background:var(--panel);border:1px solid var(--stroke);border-radius:18px;
    box-shadow:var(--shadow);padding:18px;margin-bottom:14px}
  .card h2{font-size:12px;font-weight:600;letter-spacing:.06em;text-transform:uppercase;
    color:var(--muted);margin:0 0 14px}

  /* ---- durum ---- */
  .hero{display:flex;align-items:center;gap:14px;flex-wrap:wrap}
  .pill{display:inline-flex;align-items:center;gap:9px;font-size:15px;font-weight:650;
    padding:9px 14px;border-radius:999px;border:1px solid var(--stroke);background:var(--panel2)}
  .dot{width:10px;height:10px;border-radius:50%;background:var(--muted)}
  .pill.on .dot{background:var(--ok);box-shadow:0 0 0 4px color-mix(in srgb,var(--ok) 22%,transparent)}
  .pill.warn .dot{background:var(--warn);box-shadow:0 0 0 4px color-mix(in srgb,var(--warn) 22%,transparent)}
  .pill.off .dot{background:var(--bad);box-shadow:0 0 0 4px color-mix(in srgb,var(--bad) 20%,transparent)}
  .hero .sp{flex:1}
  .actions{display:flex;gap:8px;flex-wrap:wrap}

  .btn{display:inline-flex;align-items:center;justify-content:center;gap:7px;
    min-height:40px;padding:0 15px;border-radius:11px;border:1px solid var(--stroke);
    background:var(--panel2);color:var(--fg);font:inherit;font-size:14px;cursor:pointer;
    transition:transform .06s ease,border-color .15s ease,background .15s ease}
  .btn:hover{border-color:color-mix(in srgb,var(--accent) 45%,var(--stroke))}
  .btn:active{transform:translateY(1px)}
  .btn:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
  .btn.primary{background:var(--accent);border-color:transparent;color:var(--accent-fg);font-weight:650}
  .btn.primary:hover{filter:brightness(1.06)}
  .btn.ghost{background:transparent}
  .btn[disabled]{opacity:.5;cursor:not-allowed}
  .btn svg{width:16px;height:16px;fill:currentColor;flex:0 0 auto}

  /* ---- sayaçlar ---- */
  .stats{display:grid;grid-template-columns:repeat(3,1fr);gap:10px;margin-top:16px}
  .stat{background:var(--panel2);border:1px solid var(--stroke);border-radius:13px;padding:11px 13px}
  .stat b{display:block;font-size:22px;font-weight:680;letter-spacing:-.02em;font-variant-numeric:tabular-nums}
  .stat span{color:var(--muted);font-size:11.5px}
  .stat.hot b{color:var(--accent)}

  .note{color:var(--muted);font-size:12.5px;margin-top:12px}
  .err{color:var(--bad);font-size:12.5px;margin-top:6px;word-break:break-word}

  /* ---- en çok engellenen ---- */
  .toplist{list-style:none;margin:0;padding:0;display:grid;gap:10px}
  .toplist li{display:grid;grid-template-columns:1fr auto;gap:5px 10px;font-size:13.5px}
  .toplist .name{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
  .toplist .cnt{color:var(--muted);font-variant-numeric:tabular-nums;font-size:12.5px}
  .bar{grid-column:1/-1;height:6px;border-radius:99px;background:var(--field);overflow:hidden}
  .bar i{display:block;height:100%;border-radius:99px;
    background:linear-gradient(90deg,var(--accent),color-mix(in srgb,var(--accent) 45%,var(--ok)))}

  /* ---- ayarlar ---- */
  .grid{display:grid;grid-template-columns:1fr 1fr;gap:12px}
  .field{display:flex;flex-direction:column;gap:6px;min-width:0}
  .field label{font-size:12.5px;color:var(--muted)}
  .field input{height:40px;padding:0 12px;border-radius:10px;border:1px solid var(--stroke);
    background:var(--field);color:var(--fg);font:inherit;font-size:13.5px;width:100%}
  .field input:focus{outline:none;border-color:var(--accent);background:var(--field-focus);
    box-shadow:0 0 0 3px color-mix(in srgb,var(--accent) 20%,transparent)}
  .field input::placeholder{color:color-mix(in srgb,var(--muted) 88%,var(--fg))}
  .field.full{grid-column:1/-1}

  .switchrow{display:flex;align-items:center;gap:12px;margin-top:14px;
    padding:12px 14px;border:1px solid var(--stroke);border-radius:12px;background:var(--panel2)}
  .switchrow .txt{font-size:13.5px}
  .switchrow .txt small{display:block;color:var(--muted);font-size:11.5px;margin-top:1px}
  .switch{position:relative;width:44px;height:26px;flex:0 0 auto;border-radius:99px;
    background:var(--field);border:1px solid var(--stroke);cursor:pointer;margin-left:auto;
    transition:background .18s ease,border-color .18s ease}
  .switch::after{content:"";position:absolute;top:3px;left:3px;width:18px;height:18px;border-radius:50%;
    background:var(--muted);box-shadow:0 1px 3px rgba(0,0,0,.3);transition:left .18s ease,background .18s ease}
  .switch[aria-checked="true"]{background:var(--accent);border-color:transparent}
  .switch[aria-checked="true"]::after{left:21px;background:#fff}
  .switch:focus-visible{outline:2px solid var(--accent);outline-offset:2px}

  .savebar{display:flex;align-items:center;gap:8px;margin-top:16px;flex-wrap:wrap}
  .savebar .sp{flex:1}

  /* ---- tanı ---- */
  details.card{padding:0;overflow:hidden}
  details.card summary{list-style:none;cursor:pointer;padding:16px 18px;display:flex;align-items:center;gap:10px;
    font-size:13px;font-weight:600;color:var(--fg)}
  details.card summary::-webkit-details-marker{display:none}
  details.card summary .chev{margin-left:auto;color:var(--muted);transition:transform .18s ease;display:inline-flex}
  details.card[open] summary .chev{transform:rotate(180deg)}
  details.card .body{padding:0 18px 16px}
  pre{margin:0;padding:12px 13px;border-radius:12px;background:var(--field);border:1px solid var(--stroke);
    font:12px/1.6 ui-monospace,SFMono-Regular,Menlo,monospace;overflow:auto;white-space:pre-wrap;color:var(--fg)}

  footer{color:color-mix(in srgb,var(--muted) 55%,var(--fg));font-size:11.5px;text-align:center;margin-top:18px;line-height:1.7}
  a{color:var(--accent);text-decoration:none}
  a:hover{text-decoration:underline}

  /* ---- toast ---- */
  .toast{position:fixed;left:50%;bottom:22px;transform:translate(-50%,20px);opacity:0;pointer-events:none;
    background:var(--fg);color:var(--bg);padding:10px 16px;border-radius:999px;font-size:13px;font-weight:600;
    box-shadow:0 12px 30px rgba(0,0,0,.35);transition:opacity .18s ease,transform .18s ease;z-index:20;max-width:90vw}
  .toast.show{opacity:1;transform:translate(-50%,0)}

  @media (max-width:620px){
    body{padding:16px 12px 40px}
    .grid{grid-template-columns:1fr}
    .stats{grid-template-columns:repeat(3,1fr);gap:8px}
    .stat{padding:10px}
    .stat b{font-size:19px}
    .hero{gap:10px}
    .actions{width:100%;display:grid;grid-template-columns:1fr 1fr;gap:8px}
    .actions .btn:first-child{grid-column:1/-1}
    .actions .btn{min-height:44px}
    .seg{order:3;margin-left:0;width:100%;justify-content:space-between}
    .seg button{flex:1}
    .card{padding:15px;border-radius:16px}
    h1{font-size:16px}
  }
  @media (prefers-reduced-motion:reduce){*{transition:none!important}}
</style>
</head>
<body><div class="wrap">

  <header>
    <div class="brand">
      <span class="logo" aria-hidden="true">
        <svg viewBox="0 0 24 24"><path d="M12 2 4 5v6.1c0 5 3.4 9.3 8 10.9 4.6-1.6 8-5.9 8-10.9V5l-8-3Zm0 4.2 5 1.9v3c0 3.5-2.2 6.6-5 7.8-2.8-1.2-5-4.3-5-7.8v-3l5-1.9Z"/></svg>
      </span>
      <div style="min-width:0">
        <h1>Reklam engelleme</h1>
        <div class="sub" id="sub">dnsguard · yerel DoH yönlendirici</div>
      </div>
    </div>
    <div class="seg" role="group" aria-label="Tema">
      <button id="th-auto" title="Sistem temasını izle">Otomatik</button>
      <button id="th-light" title="Aydınlık tema">Aydınlık</button>
      <button id="th-dark" title="Koyu tema">Koyu</button>
    </div>
  </header>

  <section class="card" aria-live="polite">
    <div class="hero">
      <span class="pill" id="pill"><span class="dot"></span><span id="status">…</span></span>
      <span class="sp"></span>
      <div class="actions">
        <button class="btn primary" id="btnToggle"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3a1 1 0 0 1 1 1v7a1 1 0 1 1-2 0V4a1 1 0 0 1 1-1Zm6.4 2.6a1 1 0 0 1 1.4 0A9 9 0 1 1 4.2 5.6a1 1 0 0 1 1.5 1.3 7 7 0 1 0 12.6 0 1 1 0 0 1 .1-1.3Z"/></svg><span id="btnToggleText">Aç / Kapat</span></button>
        <button class="btn" id="btnTest"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 2h6a2 2 0 0 1 2 2v1h-2V4H9v1H7V4a2 2 0 0 1 2-2Zm-4 5h14l-3.2 5.4a4 4 0 0 0-.6 2.1V21H9v-6.5a4 4 0 0 0-.6-2.1L5.2 7Z"/></svg>Test et</button>
        <button class="btn ghost" id="btnRestart" title="Proxy ve yönlendirmeyi tazele"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5V2L7 6l5 4V7a5 5 0 1 1-5 5H5a7 7 0 1 0 7-7Z"/></svg>Yenile</button>
      </div>
    </div>
    <div class="stats">
      <div class="stat" title="Bu oturumda yanıtlanan DNS sorgusu"><b id="s-q">–</b><span>sorgu</span></div>
      <div class="stat hot" title="Filtre tarafından engellenen sorgu"><b id="s-b">–</b><span>engellenen</span></div>
      <div class="stat" title="Servisin çalışma süresi"><b id="s-up">–</b><span>çalışma süresi</span></div>
    </div>
    <div class="note" id="note"></div>
    <div class="err" id="err" role="alert"></div>
  </section>

  <section class="card" id="cardTop" hidden>
    <h2 style="display:flex;justify-content:space-between;align-items:baseline;gap:8px">En çok engellenen
      <span style="text-transform:none;letter-spacing:0;font-weight:500;font-size:11.5px" id="topMeta">bu oturum</span>
    </h2>
    <ul class="toplist" id="topList"></ul>
  </section>

  <section class="card">
    <h2>Ayarlar</h2>
    <div class="grid">
      <div class="field full">
        <label for="upstream">DoH adresi</label>
        <input type="text" id="upstream" placeholder="https://dns.example.com/dns-query" spellcheck="false" autocomplete="off">
      </div>
      <div class="field">
        <label for="bootstrap">Bootstrap DNS</label>
        <input type="text" id="bootstrap" placeholder="1.1.1.1" spellcheck="false" autocomplete="off">
      </div>
      <div class="field">
        <label for="listen">Dinleme adresi</label>
        <input type="text" id="listen" placeholder="127.0.0.1:5399" spellcheck="false" autocomplete="off">
      </div>
      <div class="field full">
        <label for="panel">Panel adresi</label>
        <input type="text" id="panel" placeholder="https://adguard.example.com" spellcheck="false" autocomplete="off">
      </div>
    </div>
    <div class="switchrow">
      <div class="txt">Bilgisayar açılınca engelleme açık olsun<small>Oturum açılışında servis kendiliğinden başlar</small></div>
      <button class="switch" id="swAuto" role="switch" aria-checked="false" aria-label="Açılışta aç"></button>
    </div>
    <div class="savebar">
      <button class="btn ghost" id="btnPanel">AdGuard paneli</button>
      <span class="sp"></span>
      <button class="btn primary" id="btnSave">Kaydet</button>
    </div>
  </section>

  <details class="card">
    <summary>Tanı bilgisi
      <span class="chev" aria-hidden="true">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor"><path d="M7 10l5 5 5-5z"/></svg>
      </span>
    </summary>
    <div class="body">
      <pre id="diag">…</pre>
    </div>
  </details>

  <details class="card" id="about">
    <summary>Hakkında
      <span class="chev" aria-hidden="true">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor"><path d="M7 10l5 5 5-5z"/></svg>
      </span>
    </summary>
    <div class="body">
      <p><strong>dnsguard</strong> v{{VER}} — yerel DNS reklam engelleyici.</p>
      <p>Linux'ta nftables ile 53/udp-tcp trafiğini yerel DoH proxy'sine yönlendirir,
      Windows'ta adaptör DNS'ini 127.0.0.1 yapar. Ayarlar yalnız bu cihazda tutulur;
      hiçbir veri toplanmaz, dışarıya gönderilmez.</p>
      <p>Kaynak ve sürümler:
        <a href="https://github.com/akdrhmz/dnsguard" target="_blank" rel="noreferrer">github.com/akdrhmz/dnsguard</a><br>
        İletişim: <a href="mailto:info@kadirhamza.com">info@kadirhamza.com</a></p>
    </div>
  </details>

  <footer>Yönlendirme sistem geneldir; kapatınca internet normal DNS'e döner.<br>
  Panel yalnız 127.0.0.1 üzerinde dinler.</footer>
</div>
<div class="toast" id="toast" role="status"></div>

<script>
const $ = s => document.querySelector(s);
const F = {upstream:'#upstream', bootstrap:'#bootstrap', listen:'#listen', panel:'#panel'};
let toastTimer = null;

// ---- tema ----
const mq = window.matchMedia('(prefers-color-scheme: dark)');
function applyTheme(){
  const t = localStorage.getItem('dg-theme') || 'auto';
  const dark = t === 'dark' || (t === 'auto' && mq.matches);
  document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light');
  for (const [id, v] of [['th-auto','auto'],['th-light','light'],['th-dark','dark']]) {
    $('#' + id).setAttribute('aria-pressed', String(t === v));
  }
}
function setTheme(t){ localStorage.setItem('dg-theme', t); applyTheme(); }
$('#th-auto').onclick = () => setTheme('auto');
$('#th-light').onclick = () => setTheme('light');
$('#th-dark').onclick = () => setTheme('dark');
mq.addEventListener('change', applyTheme);
applyTheme();

// ---- yardımcılar ----
async function api(path, opts){ const r = await fetch(path, opts); try { return await r.json(); } catch(e){ return {}; } }
const post = p => api(p, {method:'POST'});
const num = n => (n === undefined || n === null) ? '–' : String(n).replace(/\B(?=(\d{3})+(?!\d))/g, '.');
function uptime(iso){
  if (!iso) return '–';
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return Math.floor(s) + ' sn';
  if (s < 3600) return Math.floor(s / 60) + ' dk';
  if (s < 86400) return Math.floor(s / 3600) + ' sa ' + Math.floor((s % 3600) / 60) + ' dk';
  return Math.floor(s / 86400) + ' g';
}
function toast(msg){
  const t = $('#toast');
  t.textContent = msg;
  t.classList.add('show');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove('show'), 2600);
}
function esc(s){ return String(s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }

// ---- durum ----
async function refresh(){
  const st = await api('/api/state');
  const s = st.status || '…';
  const on = !!st.on;
  const cls = s === 'AÇIK' ? 'on' : (String(s).indexOf('sorunlu') >= 0 ? 'warn' : 'off');
  $('#status').textContent = s;
  $('#pill').className = 'pill ' + cls;
  $('#sub').textContent = 'dnsguard v' + (st.version || '?') + ' · ' + (st.os || '') + ' · yerel DoH yönlendirici';
  $('#btnToggleText').textContent = on ? 'Kapat' : 'Aç';
  $('#note').textContent = on
    ? 'Engelleme açık; sorgular yerel proxy üzerinden' + (st.config && st.config.upstream ? ' ' + st.config.upstream : '') + ' adresine gidiyor.'
    : 'Engelleme kapalı; internet normal DNS ile çalışıyor.';
  const stats = st.stats || {};
  $('#s-q').textContent = num(stats.queries);
  $('#s-b').textContent = num(stats.blocked);
  $('#s-up').textContent = uptime(stats.since);

  const top = stats.top || [];
  $('#cardTop').hidden = top.length === 0;
  if (top.length) {
    const max = Math.max.apply(null, top.map(t => t.count)) || 1;
    const total = top.reduce((a, t) => a + t.count, 0);
    $('#topMeta').textContent = total + ' engel · bu oturum';
    $('#topList').innerHTML = top.map(t =>
      '<li><span class="name" title="' + esc(t.name) + '">' + esc(t.name) + '</span>' +
      '<span class="cnt">' + t.count + '</span>' +
      '<span class="bar"><i style="width:' + Math.max(6, Math.round(100 * t.count / max)) + '%"></i></span></li>'
    ).join('');
  }

  const c = st.config || {};
  for (const k in F) if (document.activeElement.id !== k) $(F[k]).value = c[k] || '';
  $('#swAuto').setAttribute('aria-checked', String(!!st.autostart));
  $('#err').textContent = st.error ? ('Son hata: ' + st.error) : '';
}

async function loadDiag(){
  const d = await api('/api/diag');
  $('#diag').textContent = (d.lines || []).join('\n');
}

// ---- eylemler ----
$('#btnToggle').onclick = async (e) => {
  e.currentTarget.disabled = true;
  const r = await post('/api/toggle');
  e.currentTarget.disabled = false;
  toast(r.ok ? (r.status === 'AÇIK' ? 'Engelleme açıldı' : 'Engelleme kapatıldı') : ('Hata: ' + (r.error || '')));
  refresh();
};
$('#btnTest').onclick = async (e) => {
  e.currentTarget.disabled = true;
  const r = await api('/api/test');
  e.currentTarget.disabled = false;
  const up = r.upstream || {}, fl = r.filter || {};
  toast('upstream ' + (up.ok ? '✓' : '✗') + ' · filtre ' + (fl.ok ? '✓' : '✗'));
  $('#note').textContent = 'upstream: ' + (up.message || '-') + ' · filtre: ' + (fl.message || '-');
};
$('#btnRestart').onclick = async (e) => {
  e.currentTarget.disabled = true;
  const r = await post('/api/restart');
  e.currentTarget.disabled = false;
  toast(r.ok ? 'Yeniden başlatıldı' : ('Hata: ' + (r.error || '')));
  refresh();
};
$('#btnSave').onclick = async (e) => {
  const body = {};
  for (const k in F) body[k] = $(F[k]).value.trim();
  e.currentTarget.disabled = true;
  const r = await api('/api/config', {method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(body)});
  e.currentTarget.disabled = false;
  toast(r.ok ? 'Kaydedildi' : ('Hata: ' + (r.error || '')));
  refresh();
};
$('#swAuto').onclick = async () => {
  const cur = $('#swAuto').getAttribute('aria-checked') === 'true';
  await api('/api/autostart', {method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({on: !cur})});
  toast(!cur ? 'Açılışta açık olacak' : 'Açılışta kapalı olacak');
  refresh();
};
$('#btnPanel').onclick = () => { const v = $('#panel').value.trim(); if (v) window.open(v, '_blank'); else toast('Panel adresi boş — yukarıya AdGuard panel adresini yazıp Kaydet'); };
document.querySelector('details.card').addEventListener('toggle', e => { if (e.target.open) loadDiag(); });

refresh();
setInterval(refresh, 3000);
</script>
</body></html>`
