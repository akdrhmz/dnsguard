//go:build linux

package main

// Qt (Qt6) ayar penceresi — KDE/Plasma temasını devralır.
// Ayrı süreçte açılır (tepsi etkilenmez), veriyi 127.0.0.1:5380 API'sinden okur.

import (
	"fmt"
	"os"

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

	dlg := qt.NewQDialog(nil)
	dlg.SetWindowTitle("Reklam engelleme — ayarlar")
	dlg.SetMinimumWidth(500)

	root := qt.NewQVBoxLayout(dlg.QWidget)
	root.SetContentsMargins(16, 16, 16, 12)
	root.SetSpacing(12)

	// --- durum ---
	grpState := qt.NewQGroupBox(dlg.QWidget)
	grpState.SetTitle("Durum")
	gs := qt.NewQVBoxLayout(grpState.QWidget)
	lbl := qt.NewQLabel3("Durum: …")
	gs.AddWidget(lbl.QWidget)

	row := qt.NewQHBoxLayout2()
	bOn := qt.NewQPushButton3("Aç")
	bOff := qt.NewQPushButton3("Kapat")
	bTest := qt.NewQPushButton3("Test et")
	for _, b := range []*qt.QPushButton{bOn, bOff, bTest} {
		row.AddWidget(b.QWidget)
	}
	row.AddStretch()
	gs.AddLayout(row.QLayout)
	root.AddWidget(grpState.QWidget)

	// --- ayarlar ---
	grpCfg := qt.NewQGroupBox(dlg.QWidget)
	grpCfg.SetTitle("Ayarlar")
	form := qt.NewQFormLayout(grpCfg.QWidget)

	st, _ := apiGet("/api/state")
	cfg := mapObj(st, "config")
	eDoh := qt.NewQLineEdit(grpCfg.QWidget)
	eDoh.SetText(mapStr(cfg, "upstream"))
	eBoot := qt.NewQLineEdit(grpCfg.QWidget)
	eBoot.SetText(mapStr(cfg, "bootstrap"))
	eListen := qt.NewQLineEdit(grpCfg.QWidget)
	eListen.SetText(mapStr(cfg, "listen"))
	ePanel := qt.NewQLineEdit(grpCfg.QWidget)
	ePanel.SetText(mapStr(cfg, "panel"))

	form.AddRow3("DoH adresi:", eDoh.QWidget)
	form.AddRow3("Bootstrap DNS:", eBoot.QWidget)
	form.AddRow3("Dinleme adresi:", eListen.QWidget)
	form.AddRow3("Panel adresi:", ePanel.QWidget)

	cb := qt.NewQCheckBox3("Bilgisayar açılınca engelleme açık olsun")
	cb.SetChecked(boolVal(st["autostart"]))
	form.AddRowWithWidget(cb.QWidget)
	root.AddWidget(grpCfg.QWidget)

	hint := qt.NewQLabel3("")
	hint.SetWordWrap(true)
	root.AddWidget(hint.QWidget)

	// --- düğmeler ---
	bbar := qt.NewQHBoxLayout2()
	bbar.AddStretch()
	bSave := qt.NewQPushButton3("Kaydet")
	bSave.SetDefault(true)
	bClose := qt.NewQPushButton3("Kapat")
	bbar.AddWidget(bSave.QWidget)
	bbar.AddWidget(bClose.QWidget)
	root.AddLayout(bbar.QLayout)

	refresh := func() {
		s, err := apiGet("/api/state")
		if err != nil {
			lbl.SetText("Durum: bağlantı yok")
			return
		}
		on := boolVal(s["on"])
		txt := mapStr(s, "status")
		lbl.SetText("Durum: " + txt)
		switch {
		case txt == "AÇIK":
			lbl.SetStyleSheet("font-weight:600;color:#1e9e57")
		case contains(txt, "sorunlu"):
			lbl.SetStyleSheet("font-weight:600;color:#a97400")
		default:
			lbl.SetStyleSheet("font-weight:600")
		}
		bOn.SetEnabled(!on)
		bOff.SetEnabled(on)
	}

	bOn.OnClicked(func() { _, _ = apiPost("/api/on", nil); refresh() })
	bOff.OnClicked(func() { _, _ = apiPost("/api/off", nil); refresh() })
	bTest.OnClicked(func() {
		r, _ := apiGet("/api/test")
		up := mapObj(r, "upstream")
		fl := mapObj(r, "filter")
		hint.SetText(fmt.Sprintf("upstream: %s · filtre: %s",
			mapStr(up, "message"), mapStr(fl, "message")))
	})
	bSave.OnClicked(func() {
		body := map[string]any{
			"upstream":  eDoh.Text(),
			"bootstrap": eBoot.Text(),
			"listen":    eListen.Text(),
			"panel":     ePanel.Text(),
		}
		r, err := apiPost("/api/config", body)
		if err != nil || !boolVal(r["ok"]) {
			hint.SetText("Kaydedilemedi: " + mapStr(r, "error"))
			return
		}
		hint.SetText("Kaydedildi.")
		refresh()
	})
	cb.OnClicked(func() {
		_, _ = apiPost("/api/autostart", map[string]any{"on": cb.IsChecked()})
		hint.SetText("Açılış ayarı güncellendi.")
	})
	bClose.OnClicked(func() { dlg.QWidget.Close() })

	refresh()
	t := qt.NewQTimer()
	t.OnTimeout(refresh)
	t.Start(2000)

	dlg.Show()
	qt.QApplication_Exec()
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func boolVal(v any) bool {
	b, _ := v.(bool)
	return b
}
