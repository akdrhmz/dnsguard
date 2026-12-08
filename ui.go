package main

// Ayarlar arayüzü: tek dosya, gömülü HTML/CSS/JS. Koyu "cam" görünüm.
const settingsHTML = `<!doctype html>
<html lang="tr"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>dnsguard — ayarlar</title>
<style>
  :root{
    --bg:#16181d; --card:rgba(255,255,255,.06); --stroke:rgba(255,255,255,.12);
    --fg:#e8eaf0; --muted:#9aa1ad; --accent:#4aa8ff; --ok:#2fbf71; --bad:#e5533d;
  }
  *{box-sizing:border-box}
  body{margin:0;min-height:100vh;background:radial-gradient(1200px 600px at 20% -10%,#24303f 0%,var(--bg) 55%);
       color:var(--fg);font:14px/1.45 "Noto Sans","Segoe UI",system-ui,sans-serif;padding:28px}
  .wrap{max-width:560px;margin:0 auto}
  h1{font-size:18px;font-weight:600;margin:0 0 4px}
  .sub{color:var(--muted);font-size:12px;margin-bottom:18px}
  .card{background:var(--card);border:1px solid var(--stroke);border-radius:14px;padding:16px;
        backdrop-filter:blur(14px);margin-bottom:14px}
  .row{display:grid;grid-template-columns:150px 1fr;gap:10px;align-items:center;margin-bottom:12px}
  label{color:var(--muted);font-size:13px}
  input[type=text]{width:100%;padding:9px 11px;border-radius:9px;border:1px solid var(--stroke);
        background:rgba(0,0,0,.28);color:var(--fg);font:inherit}
  input[type=text]:focus{outline:none;border-color:var(--accent)}
  .btn{display:inline-flex;align-items:center;gap:6px;padding:8px 14px;border-radius:9px;
       border:1px solid var(--stroke);background:rgba(255,255,255,.08);color:var(--fg);cursor:pointer;font:inherit}
  .btn:hover{background:rgba(255,255,255,.14)}
  .btn.primary{background:var(--accent);border-color:transparent;color:#08111c;font-weight:600}
  .btn.danger:hover{border-color:var(--bad);color:#ffb4a8}
  .status{display:flex;align-items:center;gap:10px;font-size:15px;font-weight:600}
  .dot{width:10px;height:10px;border-radius:50%;background:var(--muted);box-shadow:0 0 12px currentColor}
  .dot.on{background:var(--ok);color:var(--ok)} .dot.off{background:var(--bad);color:var(--bad)}
  .foot{display:flex;gap:8px;justify-content:flex-end;margin-top:6px}
  .hint{color:var(--muted);font-size:12px;margin-top:8px}
  .kbd{font-family:ui-monospace,monospace;background:rgba(255,255,255,.08);padding:1px 6px;border-radius:5px}
</style></head>
<body><div class="wrap">
  <h1>Reklam engelleme</h1>
  <div class="sub">dnsguard · yerel DoH yönlendirici</div>

  <div class="card">
    <div class="status"><span id="dot" class="dot"></span><span id="status">…</span></div>
    <div class="foot" style="margin-top:14px">
      <button class="btn" id="btnTest">Test et</button>
      <button class="btn primary" id="btnToggle">Aç / Kapat</button>
    </div>
    <div class="hint" id="hint"></div>
  </div>

  <div class="card">
    <div class="row"><label>DoH adresi</label><input type="text" id="upstream" placeholder="https://dns.example.com/dns-query"></div>
    <div class="row"><label>Bootstrap DNS</label><input type="text" id="bootstrap" placeholder="1.1.1.1"></div>
    <div class="row"><label>Dinleme adresi</label><input type="text" id="listen" placeholder="127.0.0.1:5353"></div>
    <div class="row"><label>Panel adresi</label><input type="text" id="panel" placeholder="https://panel.example.com"></div>
    <div class="foot"><button class="btn primary" id="btnSave">Kaydet</button></div>
  </div>

  <div class="hint">Yönlendirme sistem geneldir; kapatınca internet normale döner.</div>
</div>
<script>
const $ = s => document.querySelector(s);
async function api(path, opts){ const r = await fetch(path, opts); return r.json(); }
async function refresh(){
  const s = await api('/api/state');
  const on = s.status === 'AÇIK';
  $('#status').textContent = s.status;
  $('#dot').className = 'dot ' + (on ? 'on' : 'off');
  $('#hint').textContent = s.error ? ('Son hata: ' + s.error) : '';
  const c = s.config || {};
  for (const k of ['upstream','bootstrap','listen','panel']) if (document.activeElement.id !== k) $('#'+k).value = c[k] || '';
}
$('#btnToggle').onclick = async () => { await api('/api/toggle', {method:'POST'}); refresh(); };
$('#btnTest').onclick = async () => { const r = await api('/api/test'); $('#hint').textContent = r.ok ? ('Proxy çalışıyor: ' + r.message) : ('Sorun: ' + r.message); };
$('#btnSave').onclick = async () => {
  const body = JSON.stringify({upstream:$('#upstream').value.trim(), bootstrap:$('#bootstrap').value.trim(),
    listen:$('#listen').value.trim(), panel:$('#panel').value.trim()});
  const r = await api('/api/config', {method:'POST', headers:{'Content-Type':'application/json'}, body});
  $('#hint').textContent = r.ok ? 'Kaydedildi' : ('Hata: ' + r.error);
  refresh();
};
refresh(); setInterval(refresh, 3000);
</script></body></html>`
