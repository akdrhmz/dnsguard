package main

// Qt6 ayar penceresi (Linux + Windows aynı kod).
// Ayrı süreçte açılır (tepsi etkilenmez), veriyi 127.0.0.1:5380 API'sinden okur.
// Sekmeler: Durum · Ayarlar · Son sorgular · Kara liste · Tanı

import (
	"fmt"
	"os"
	"strings"

	qt "github.com/mappu/miqt/qt6"
)

func runSettingsWindow() {
	if !apiAlive() {
		fmt.Fprintln(os.Stderr, "dnsguard çalışmıyor: önce uygulamayı başlatın")
		os.Exit(2)
	}

	qt.NewQApplication(os.Args)
	qt.QCoreApplication_SetApplicationName("dnsguard")
	qt.QGuiApplication_SetApplicationDisplayName("Reklam engelleme")
	qt.QApplication_SetStyleWithStyle("Fusion")

	dlg := qt.NewQDialog(nil)
	dlg.SetWindowTitle("Reklam engelleme — dnsguard")
	dlg.Resize(880, 620)

	// Sistem temasına göre açık/koyu modern stil.
	dark := qt.QGuiApplication_Palette().Window().Color().Lightness() < 128
	dlg.SetStyleSheet(uiStyleSheet(dark))

	root := qt.NewQVBoxLayout(dlg.QWidget)
	root.SetContentsMargins(12, 12, 12, 10)
	root.SetSpacing(8)

	tabs := qt.NewQTabWidget(dlg.QWidget)
	root.AddWidget(tabs.QWidget)

	// ---------- Sekme 1: Durum ----------
	wState := qt.NewQWidget(nil)
	ls := qt.NewQVBoxLayout(wState)
	ls.SetContentsMargins(14, 14, 14, 14)
	ls.SetSpacing(10)
	lbl := qt.NewQLabel3("Durum: …")
	ls.AddWidget(lbl.QWidget)
	lblStats := qt.NewQLabel3("")
	ls.AddWidget(lblStats.QWidget)
	row := qt.NewQHBoxLayout2()
	bOn := qt.NewQPushButton3("Aç")
	bOff := qt.NewQPushButton3("Kapat")
	bTest := qt.NewQPushButton3("Test et")
	bRestart := qt.NewQPushButton3("Yenile")
	for _, b := range []*qt.QPushButton{bOn, bOff, bTest, bRestart} {
		row.AddWidget(b.QWidget)
	}
	row.AddStretch()
	ls.AddLayout(row.QLayout)
	cbAuto := qt.NewQCheckBox3("Bilgisayar açılınca engelleme açık olsun")
	ls.AddWidget(cbAuto.QWidget)
	hint := qt.NewQLabel3("")
	hint.SetWordWrap(true)
	ls.AddWidget(hint.QWidget)
	ls.AddStretch()
	tabs.AddTab(wState, "Durum")

	// ---------- Sekme 2: Ayarlar ----------
	wCfg := qt.NewQWidget(nil)
	lc := qt.NewQVBoxLayout(wCfg)
	lc.SetContentsMargins(14, 14, 14, 14)
	form := qt.NewQFormLayout(wCfg)
	st, _ := apiGet("/api/state")
	cfg := mapObj(st, "config")
	eDoh := qt.NewQLineEdit(nil)
	eDoh.SetText(mapStr(cfg, "upstream"))
	eBoot := qt.NewQLineEdit(nil)
	eBoot.SetText(mapStr(cfg, "bootstrap"))
	eListen := qt.NewQLineEdit(nil)
	eListen.SetText(mapStr(cfg, "listen"))
	ePanel := qt.NewQLineEdit(nil)
	ePanel.SetText(mapStr(cfg, "panel"))
	cbAdapter := qt.NewQComboBox(nil)
	cbAdapter.AddItem("(otomatik: ilk etkin adaptör)")
	adResp, _ := apiGet("/api/adapters")
	if arr, ok := adResp["adapters"].([]any); ok {
		for _, a := range arr {
			if s, ok := a.(string); ok && s != "" {
				cbAdapter.AddItem(s)
			}
		}
	}
	if cur := mapStr(cfg, "adapter"); cur != "" {
		cbAdapter.SetCurrentText(cur)
	}
	form.AddRow3("DoH adresi:", eDoh.QWidget)
	form.AddRow3("Bootstrap DNS:", eBoot.QWidget)
	form.AddRow3("Dinleme adresi:", eListen.QWidget)
	form.AddRow3("AdGuard paneli adresi:", ePanel.QWidget)
	form.AddRow3("Ağ adaptörü:", cbAdapter.QWidget)
	lc.AddLayout(form.QLayout)

	cbLAN := qt.NewQCheckBox3("LAN modu (telefon/tablet gibi diğer cihazlara DNS hizmeti ver)")
	cbLAN.SetChecked(boolFromAny(cfg["lan"]))
	lc.AddWidget(cbLAN.QWidget)
	rowLAN := qt.NewQHBoxLayout2()
	rowLAN.AddWidget(qt.NewQLabel3("İzinli ağlar (CIDR, virgülle; boş = özel ağlar):").QWidget)
	eAllow := qt.NewQLineEdit(nil)
	eAllow.SetText(mapStr(cfg, "lan_allow"))
	rowLAN.AddWidget(eAllow.QWidget)
	lc.AddLayout(rowLAN.QLayout)
	hintLAN := qt.NewQLabel3("Linux LAN modu: güvenlik duvarında 53/udp+tcp iznini ayrıca açın (örn. ufw allow 53).")
	hintLAN.SetWordWrap(true)
	lc.AddWidget(hintLAN.QWidget)

	rowSave := qt.NewQHBoxLayout2()
	rowSave.AddStretch()
	bSave := qt.NewQPushButton3("Kaydet ve uygula")
	rowSave.AddWidget(bSave.QWidget)
	lc.AddLayout(rowSave.QLayout)
	lc.AddStretch()
	tabs.AddTab(wCfg, "Ayarlar")

	// ---------- Sekme 3: Son sorgular ----------
	wLog := qt.NewQWidget(nil)
	ll := qt.NewQVBoxLayout(wLog)
	ll.SetContentsMargins(14, 14, 14, 14)
	mono := qt.NewQFont2("monospace")
	txtLog := qt.NewQPlainTextEdit(nil)
	txtLog.SetReadOnly(true)
	txtLog.SetFont(mono)
	txtLog.SetLineWrapMode(qt.QPlainTextEdit__NoWrap)
	ll.AddWidget(txtLog.QWidget)
	rowLog := qt.NewQHBoxLayout2()
	rowLog.AddStretch()
	bClearLog := qt.NewQPushButton3("Listeyi temizle")
	rowLog.AddWidget(bClearLog.QWidget)
	ll.AddLayout(rowLog.QLayout)
	tabs.AddTab(wLog, "Son sorgular")

	// ---------- Sekme 4: Kara liste ----------
	wBlk := qt.NewQWidget(nil)
	lb := qt.NewQVBoxLayout(wBlk)
	lb.SetContentsMargins(14, 14, 14, 14)
	lblBlk := qt.NewQLabel3("Satır başına bir alan adı (kendisi + alt alan adları engellenir). # ile yorum.")
	lblBlk.SetWordWrap(true)
	lb.AddWidget(lblBlk.QWidget)
	txtBlk := qt.NewQPlainTextEdit(nil)
	txtBlk.SetFont(mono)
	lb.AddWidget(txtBlk.QWidget)
	rowBlk := qt.NewQHBoxLayout2()
	rowBlk.AddStretch()
	bSaveBlk := qt.NewQPushButton3("Kara listeyi kaydet")
	rowBlk.AddWidget(bSaveBlk.QWidget)
	lb.AddLayout(rowBlk.QLayout)
	tabs.AddTab(wBlk, "Kara liste")

	// ---------- Sekme 5: Tanı ----------
	wDiag := qt.NewQWidget(nil)
	ld := qt.NewQVBoxLayout(wDiag)
	ld.SetContentsMargins(14, 14, 14, 14)
	txtDiag := qt.NewQPlainTextEdit(nil)
	txtDiag.SetReadOnly(true)
	txtDiag.SetFont(mono)
	txtDiag.SetLineWrapMode(qt.QPlainTextEdit__NoWrap)
	ld.AddWidget(txtDiag.QWidget)
	rowDiag := qt.NewQHBoxLayout2()
	rowDiag.AddStretch()
	bDiag := qt.NewQPushButton3("Tanıyı yenile")
	rowDiag.AddWidget(bDiag.QWidget)
	ld.AddLayout(rowDiag.QLayout)
	tabs.AddTab(wDiag, "Tanı")

	// ---------- alt çubuk ----------
	bbar := qt.NewQHBoxLayout2()
	bbar.AddStretch()
	bClose := qt.NewQPushButton3("Kapat")
	bbar.AddWidget(bClose.QWidget)
	root.AddLayout(bbar.QLayout)

	linesOf := func(r map[string]any, key string) string {
		var out []string
		if arr, ok := r[key].([]any); ok {
			for _, l := range arr {
				if s, ok := l.(string); ok {
					out = append(out, s)
				}
			}
		}
		return strings.Join(out, "\n")
	}

	loadLog := func() {
		r, err := apiGet("/api/querylog")
		if err != nil {
			txtLog.SetPlainText("sorgu günlüğü alınamadı: " + err.Error())
			return
		}
		s := linesOf(r, "lines")
		if s == "" {
			s = "(henüz sorgu yok)"
		}
		txtLog.SetPlainText(s)
	}
	loadDiag := func() {
		r, err := apiGet("/api/diag")
		if err != nil {
			txtDiag.SetPlainText("tanı alınamadı: " + err.Error())
			return
		}
		txtDiag.SetPlainText(linesOf(r, "lines"))
	}
	loadBlk := func() {
		r, err := apiGet("/api/blocklist")
		if err != nil {
			return
		}
		txtBlk.SetPlainText(mapStr(r, "text"))
		lblBlk.SetText(fmt.Sprintf("Yerel kara liste (%v kural yüklü) — satır başına bir alan adı, # ile yorum.", r["count"]))
	}

	refresh := func() {
		s, err := apiGet("/api/state")
		if err != nil {
			lbl.SetText("Durum: bağlantı yok")
			return
		}
		on := boolFromAny(s["on"])
		txt := mapStr(s, "status")
		lbl.SetText("Durum: " + txt)
		switch {
		case txt == "AÇIK":
			lbl.SetStyleSheet("font-weight:600;color:#1e9e57;font-size:15px")
		case strings.Contains(txt, "sorunlu"):
			lbl.SetStyleSheet("font-weight:600;color:#a97400;font-size:15px")
		default:
			lbl.SetStyleSheet("font-weight:600;font-size:15px")
		}
		stats := mapObj(s, "stats")
		lblStats.SetText(fmt.Sprintf("Sorgu: %v · Engel: %v · Kara liste: %v kural · sürüm v%s",
			stats["queries"], stats["blocked"], s["blocklist"], mapStr(s, "version")))
		bOn.SetEnabled(!on)
		bOff.SetEnabled(on)
		cbAuto.SetChecked(boolFromAny(s["autostart"]))
		if e := mapStr(s, "error"); e != "" {
			hint.SetText("Son hata: " + e)
		}
	}

	bOn.OnClicked(func() { _, _ = apiPost("/api/on", nil); refresh() })
	bOff.OnClicked(func() { _, _ = apiPost("/api/off", nil); refresh() })
	bTest.OnClicked(func() {
		hint.SetText("Test ediliyor…")
		r, _ := apiGet("/api/test")
		up := mapObj(r, "upstream")
		fl := mapObj(r, "filter")
		hint.SetText(fmt.Sprintf("upstream: %s · filtre: %s",
			mapStr(up, "message"), mapStr(fl, "message")))
	})
	bRestart.OnClicked(func() {
		_, _ = apiPost("/api/restart", nil)
		hint.SetText("Proxy ve yönlendirme yenilendi.")
		refresh()
	})
	cbAuto.OnClicked(func() {
		_, _ = apiPost("/api/autostart", map[string]any{"on": cbAuto.IsChecked()})
		hint.SetText("Açılış ayarı güncellendi.")
	})
	bSave.OnClicked(func() {
		adapter := cbAdapter.CurrentText()
		if adapter == "(otomatik: ilk etkin adaptör)" {
			adapter = ""
		}
		body := map[string]any{
			"upstream":  eDoh.Text(),
			"bootstrap": eBoot.Text(),
			"listen":    eListen.Text(),
			"panel":     ePanel.Text(),
			"adapter":   adapter,
			"lan":       cbLAN.IsChecked(),
			"lan_allow": eAllow.Text(),
		}
		r, err := apiPost("/api/config", body)
		if err != nil || !boolFromAny(r["ok"]) {
			hint.SetText("Kaydedilemedi: " + mapStr(r, "error"))
			return
		}
		hint.SetText("Kaydedildi ve uygulandı.")
		refresh()
	})
	bClearLog.OnClicked(func() {
		_, _ = apiPost("/api/querylog", nil)
		loadLog()
	})
	bSaveBlk.OnClicked(func() {
		r, err := apiPost("/api/blocklist", map[string]any{"text": txtBlk.ToPlainText()})
		if err != nil || !boolFromAny(r["ok"]) {
			lblBlk.SetText("Kaydedilemedi: " + mapStr(r, "error"))
			return
		}
		lblBlk.SetText(fmt.Sprintf("Kara liste kaydedildi (%v kural yüklü).", r["count"]))
	})
	bDiag.OnClicked(loadDiag)
	bClose.OnClicked(func() { dlg.QWidget.Close() })

	tabs.OnCurrentChanged(func(idx int) {
		switch idx {
		case 2:
			loadLog()
		case 3:
			loadBlk()
		case 4:
			loadDiag()
		}
	})

	refresh()
	loadBlk()

	t := qt.NewQTimer()
	t.OnTimeout(func() {
		refresh()
		if tabs.CurrentIndex() == 2 {
			loadLog()
		}
	})
	t.Start(3000)

	dlg.Show()
	dlg.Raise()
	dlg.ActivateWindow()
	qt.QApplication_Exec()
}

func boolFromAny(v any) bool {
	b, _ := v.(bool)
	return b
}

// uiStyleSheet: Fusion üstüne sade, modern görünüm (açık/koyu).
func uiStyleSheet(dark bool) string {
	bg, panel, text, border, muted, input, accent := "#f4f5f7", "#ffffff", "#1b1f24", "#d9dde3", "#5c6672", "#fbfbfc", "#2563eb"
	if dark {
		bg, panel, text, border, muted, input, accent = "#16181c", "#1f2227", "#e7e9ec", "#333941", "#97a0ab", "#15171a", "#3b82f6"
	}
	return fmt.Sprintf(`
QDialog { background: %[1]s; }
QLabel { color: %[3]s; background: transparent; }
QTabWidget::pane { border: 1px solid %[4]s; border-radius: 10px; top: -1px; background: %[2]s; }
QTabBar::tab { background: transparent; color: %[5]s; padding: 7px 16px; margin-right: 2px;
  border: 1px solid transparent; border-top-left-radius: 8px; border-top-right-radius: 8px; font-weight: 600; }
QTabBar::tab:selected { background: %[2]s; color: %[3]s; border: 1px solid %[4]s; border-bottom-color: %[2]s; }
QTabBar::tab:hover { color: %[3]s; }
QPushButton { background: %[2]s; color: %[3]s; border: 1px solid %[4]s; border-radius: 8px; padding: 6px 16px; font-weight: 600; }
QPushButton:hover { border-color: %[7]s; }
QPushButton:pressed { background: %[7]s; color: #ffffff; }
QPushButton:disabled { color: %[5]s; }
QPushButton:default { background: %[7]s; color: #ffffff; border-color: %[7]s; }
QPushButton:default:hover { border-color: %[3]s; }
QLineEdit, QPlainTextEdit { background: %[6]s; color: %[3]s; border: 1px solid %[4]s; border-radius: 6px;
  padding: 4px 6px; selection-background-color: %[7]s; selection-color: #ffffff; }
QLineEdit:focus, QPlainTextEdit:focus { border-color: %[7]s; }
QCheckBox { color: %[3]s; spacing: 8px; }
`, bg, panel, text, border, muted, input, accent)
}
