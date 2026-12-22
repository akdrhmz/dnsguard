package main

// Qt6 ayar penceresi (Linux + Windows aynı kod).
// Ayrı süreçte açılır (tepsi etkilenmez), veriyi 127.0.0.1:5380 API'sinden okur.
// Sekmeler: Genel Bakış · Ayarlar · Son Sorgular · Kara Liste · Tanı & Test

import (
	"fmt"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"

	qt "github.com/mappu/miqt/qt6"
)

type uiTheme struct {
	bg          string
	card        string
	cardAlt     string
	text        string
	muted       string
	border      string
	input       string
	accent      string
	accentHover string
	green       string
	greenBg     string
	amber       string
	amberBg     string
	red         string
	redBg       string
}

func getTheme(dark bool) uiTheme {
	if dark {
		return uiTheme{
			bg:          "#111318",
			card:        "#1a1d24",
			cardAlt:     "#151820",
			text:        "#f1f5f9",
			muted:       "#94a3b8",
			border:      "#2c3240",
			input:       "#12151b",
			accent:      "#3b82f6",
			accentHover: "#2563eb",
			green:       "#22c55e",
			greenBg:     "#132e20",
			amber:       "#f59e0b",
			amberBg:     "#33240a",
			red:         "#ef4444",
			redBg:       "#38161a",
		}
	}
	return uiTheme{
		bg:          "#f1f5f9",
		card:        "#ffffff",
		cardAlt:     "#f8fafc",
		text:        "#0f172a",
		muted:       "#64748b",
		border:      "#dbe2ea",
		input:       "#ffffff",
		accent:      "#2563eb",
		accentHover: "#1d4ed8",
		green:       "#15803d",
		greenBg:     "#dcfce7",
		amber:       "#b45309",
		amberBg:     "#fef3c7",
		red:         "#dc2626",
		redBg:       "#fee2e2",
	}
}

func makeStatCard(th uiTheme, title, initialVal, sub string, valColor string) (*qt.QFrame, *qt.QLabel, *qt.QLabel) {
	frame := qt.NewQFrame(nil)
	frame.SetStyleSheet(fmt.Sprintf(
		"QFrame { background: %s; border: 1px solid %s; border-radius: 10px; }",
		th.cardAlt, th.border,
	))
	lay := qt.NewQVBoxLayout(frame.QWidget)
	lay.SetContentsMargins(14, 11, 14, 11)
	lay.SetSpacing(3)

	lTitle := qt.NewQLabel3(title)
	lTitle.SetStyleSheet(fmt.Sprintf("font-size: 11px; font-weight: 600; color: %s; border: none; background: transparent;", th.muted))
	lay.AddWidget(lTitle.QWidget)

	lVal := qt.NewQLabel3(initialVal)
	c := th.text
	if valColor != "" {
		c = valColor
	}
	lVal.SetStyleSheet(fmt.Sprintf("font-size: 22px; font-weight: 700; color: %s; border: none; background: transparent;", c))
	lay.AddWidget(lVal.QWidget)

	lSub := qt.NewQLabel3(sub)
	lSub.SetStyleSheet(fmt.Sprintf("font-size: 11px; color: %s; border: none; background: transparent;", th.muted))
	lay.AddWidget(lSub.QWidget)

	return frame, lVal, lSub
}

func formatUptime(sec int64) string {
	if sec < 60 {
		return fmt.Sprintf("%d sn", sec)
	}
	m := sec / 60
	if m < 60 {
		return fmt.Sprintf("%d dk", m)
	}
	h := m / 60
	if h < 24 {
		return fmt.Sprintf("%d sa %d dk", h, m%60)
	}
	d := h / 24
	return fmt.Sprintf("%d gün %d sa", d, h%24)
}

func runSettingsWindow(initialTab string) {
	if !apiAlive() {
		fmt.Fprintln(os.Stderr, "dnsguard çalışmıyor: önce uygulamayı başlatın")
		os.Exit(2)
	}

	platformEnsureDesktopIcon()

	qt.NewQApplication(os.Args)
	qt.QCoreApplication_SetApplicationName("dnsguard")
	qt.QGuiApplication_SetApplicationDisplayName("dnsguard")
	qt.QGuiApplication_SetDesktopFileName("dnsguard")
	qt.QApplication_SetStyleWithStyle("Fusion")
	if runtime.GOOS == "windows" {
		uiFont := qt.NewQFont2("Segoe UI")
		uiFont.SetPointSizeF(9.5)
		qt.QApplication_SetFont(uiFont)
	}

	appPix := qt.NewQPixmap()
	hasAppPix := appPix.LoadFromDataWithData(iconPNG(colGreen, 128))
	var appIcon *qt.QIcon
	if hasAppPix {
		appIcon = qt.NewQIcon2(appPix)
		qt.QGuiApplication_SetWindowIcon(appIcon)
	}

	dlg := qt.NewQDialog(nil)
	dlg.SetWindowTitle("DNS Reklam Engelleme")
	if appIcon != nil {
		dlg.SetWindowIcon(appIcon)
	}
	dlg.Resize(940, 660)

	dark := qt.QGuiApplication_Palette().Window().Color().Lightness() < 128
	if prefDark, ok := platformPreferDark(); ok {
		dark = prefDark
	}
	th := getTheme(dark)
	dlg.SetStyleSheet(uiStyleSheet(th))

	monoName := "monospace"
	if runtime.GOOS == "windows" {
		monoName = "Consolas"
	}
	mono := qt.NewQFont2(monoName)
	mono.SetStyleHint(qt.QFont__Monospace)
	primaryBtnStyle := fmt.Sprintf(
		"QPushButton { background: %s; color: #ffffff; border: 1px solid %s; border-radius: 8px; padding: 7px 16px; font-weight: 600; }"+
			"QPushButton:hover { background: %s; border-color: %s; }"+
			"QPushButton:disabled { background: %s; color: %s; border-color: %s; }",
		th.accent, th.accent, th.accentHover, th.accentHover, th.cardAlt, th.muted, th.border,
	)
	greenBtnStyle := fmt.Sprintf(
		"QPushButton { background: %s; color: #ffffff; border: 1px solid %s; border-radius: 8px; padding: 7px 18px; font-weight: 700; }"+
			"QPushButton:hover { opacity: 0.92; border-color: %s; }"+
			"QPushButton:disabled { background: %s; color: %s; border-color: %s; }",
		th.green, th.green, th.text, th.cardAlt, th.muted, th.border,
	)
	dangerBtnStyle := fmt.Sprintf(
		"QPushButton { background: %s; color: %s; border: 1px solid %s; border-radius: 8px; padding: 7px 16px; font-weight: 600; }"+
			"QPushButton:hover { background: %s; color: #ffffff; }"+
			"QPushButton:disabled { background: %s; color: %s; border-color: %s; }",
		th.redBg, th.red, th.red, th.red, th.cardAlt, th.muted, th.border,
	)
	amberBtnStyle := fmt.Sprintf(
		"QPushButton { background: %s; color: %s; border: 1px solid %s; border-radius: 8px; padding: 5px 12px; font-weight: 600; }"+
			"QPushButton:hover { background: %s; color: #ffffff; }"+
			"QPushButton:disabled { background: %s; color: %s; border-color: %s; }",
		th.amberBg, th.amber, th.amber, th.amber, th.cardAlt, th.muted, th.border,
	)

	root := qt.NewQVBoxLayout(dlg.QWidget)
	root.SetContentsMargins(14, 12, 14, 12)
	root.SetSpacing(10)

	// ---------- Üst Başlık Çubuğu ----------
	hdrFrame := qt.NewQFrame(dlg.QWidget)
	hdrFrame.SetStyleSheet(fmt.Sprintf(
		"QFrame { background: %s; border: 1px solid %s; border-radius: 12px; }",
		th.card, th.border,
	))
	hdrLay := qt.NewQHBoxLayout(hdrFrame.QWidget)
	hdrLay.SetContentsMargins(16, 12, 16, 12)
	hdrLay.SetSpacing(12)

	if hasAppPix {
		lblLogo := qt.NewQLabel2()
		lblLogo.SetPixmap(appPix.Scaled3(38, 38, qt.KeepAspectRatio, qt.SmoothTransformation))
		lblLogo.SetStyleSheet("border: none; background: transparent;")
		hdrLay.AddWidget(lblLogo.QWidget)
	}

	titleCol := qt.NewQVBoxLayout2()
	titleCol.SetSpacing(2)
	lblTitle := qt.NewQLabel3("dnsguard")
	lblTitle.SetStyleSheet(fmt.Sprintf("font-size: 18px; font-weight: 700; color: %s; border: none; background: transparent;", th.text))
	lblSub := qt.NewQLabel3("Yerel DoH / DoT DNS & Reklam Engelleme · v" + Version)
	lblSub.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s; border: none; background: transparent;", th.muted))
	titleCol.AddWidget(lblTitle.QWidget)
	titleCol.AddWidget(lblSub.QWidget)
	hdrLay.AddLayout(titleCol.QLayout)
	hdrLay.AddStretch()

	lblBadge := qt.NewQLabel3("● Kontrol ediliyor…")
	lblBadge.SetStyleSheet(fmt.Sprintf(
		"font-size: 12px; font-weight: 700; color: %s; background: %s; border: 1px solid %s; border-radius: 14px; padding: 5px 14px;",
		th.muted, th.cardAlt, th.border,
	))
	hdrLay.AddWidget(lblBadge.QWidget)

	bQuickToggle := qt.NewQPushButton3("Aç / Kapat")
	bQuickToggle.SetMinimumWidth(110)
	bQuickToggle.SetStyleSheet(primaryBtnStyle)
	hdrLay.AddWidget(bQuickToggle.QWidget)
	root.AddWidget(hdrFrame.QWidget)

	// ---------- Sekmeler ----------
	tabs := qt.NewQTabWidget(dlg.QWidget)
	root.AddWidget(tabs.QWidget)

	// =========================================================================
	// Sekme 1: Genel Bakış (Durum)
	// =========================================================================
	wState := qt.NewQWidget(nil)
	ls := qt.NewQVBoxLayout(wState)
	ls.SetContentsMargins(16, 16, 16, 16)
	ls.SetSpacing(12)

	// 4 İstatistik Kartı
	cardsRow := qt.NewQHBoxLayout2()
	cardsRow.SetSpacing(10)
	cQueries, vQueries, sQueries := makeStatCard(th, "TOPLAM SORGU", "0", "çalışma süresi: —", "")
	cBlocked, vBlocked, sBlocked := makeStatCard(th, "ENGELLENEN", "0", "reklam ve izleyici", th.red)
	cRatio, vRatio, sRatio := makeStatCard(th, "ENGEL ORANI", "%0", "tüm sorgular içinde", th.accent)
	cRules, vRules, sRules := makeStatCard(th, "ÖNBELLEK / KURAL", "0 / 0", "önbellek · kara liste", th.green)
	for _, card := range []*qt.QFrame{cQueries, cBlocked, cRatio, cRules} {
		cardsRow.AddWidget(card.QWidget)
	}
	ls.AddLayout(cardsRow.QLayout)

	// Hızlı İşlemler Kartı
	actCard := qt.NewQFrame(wState)
	actCard.SetStyleSheet(fmt.Sprintf("QFrame { background: %s; border: 1px solid %s; border-radius: 10px; }", th.cardAlt, th.border))
	actLay := qt.NewQVBoxLayout(actCard.QWidget)
	actLay.SetContentsMargins(14, 12, 14, 12)
	actLay.SetSpacing(10)

	actRow := qt.NewQHBoxLayout2()
	actRow.SetSpacing(8)
	bOn := qt.NewQPushButton3("Korumayı Aç")
	bOn.SetStyleSheet(greenBtnStyle)
	bOff := qt.NewQPushButton3("Kapat")
	bOff.SetStyleSheet(dangerBtnStyle)
	bTest := qt.NewQPushButton3("Bağlantı Testi")
	bClearCache := qt.NewQPushButton3("Önbelleği Temizle")
	bRestart := qt.NewQPushButton3("Yeniden Başlat")
	bOpenPanel := qt.NewQPushButton3("AdGuard Paneli")
	for _, b := range []*qt.QPushButton{bOn, bOff, bTest, bClearCache, bRestart, bOpenPanel} {
		actRow.AddWidget(b.QWidget)
	}
	actRow.AddStretch()
	actLay.AddLayout(actRow.QLayout)

	// Geçici Duraklatma & Split-DNS Yenileme Satırı
	pauseRow := qt.NewQHBoxLayout2()
	pauseRow.SetSpacing(6)
	lblPause := qt.NewQLabel3("Geçici duraklat:")
	lblPause.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s; border: none; background: transparent;", th.muted))
	bPause5 := qt.NewQPushButton3("5 dk")
	bPause5.SetStyleSheet(amberBtnStyle)
	bPause15 := qt.NewQPushButton3("15 dk")
	bPause15.SetStyleSheet(amberBtnStyle)
	bPause60 := qt.NewQPushButton3("1 saat")
	bPause60.SetStyleSheet(amberBtnStyle)
	bResume := qt.NewQPushButton3("Devam Et")
	bResume.SetStyleSheet(greenBtnStyle)
	bResume.SetVisible(false)
	bRefreshSplit := qt.NewQPushButton3("Split-DNS Yenile")
	pauseRow.AddWidget(lblPause.QWidget)
	pauseRow.AddWidget(bPause5.QWidget)
	pauseRow.AddWidget(bPause15.QWidget)
	pauseRow.AddWidget(bPause60.QWidget)
	pauseRow.AddWidget(bResume.QWidget)
	pauseRow.AddStretch()
	pauseRow.AddWidget(bRefreshSplit.QWidget)
	actLay.AddLayout(pauseRow.QLayout)

	cbAuto := qt.NewQCheckBox3("Bilgisayar açılınca reklam engelleme otomatik başlasın")
	actLay.AddWidget(cbAuto.QWidget)

	hint := qt.NewQLabel3("Hazır.")
	hint.SetWordWrap(true)
	hint.SetStyleSheet(fmt.Sprintf(
		"font-size: 12px; color: %s; background: %s; border: 1px solid %s; border-radius: 6px; padding: 7px 10px;",
		th.muted, th.card, th.border,
	))
	actLay.AddWidget(hint.QWidget)
	ls.AddWidget(actCard.QWidget)

	// En Çok Engellenen Alan Adları + Saatlik / Günlük Özet Kartı
	topCard := qt.NewQFrame(wState)
	topCard.SetStyleSheet(fmt.Sprintf("QFrame { background: %s; border: 1px solid %s; border-radius: 10px; }", th.cardAlt, th.border))
	topLay := qt.NewQVBoxLayout(topCard.QWidget)
	topLay.SetContentsMargins(14, 11, 14, 11)
	topLay.SetSpacing(6)
	topHdrRow := qt.NewQHBoxLayout2()
	lblTopHdr := qt.NewQLabel3("En Çok Engellenen Alan Adları")
	lblTopHdr.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 700; color: %s; border: none; background: transparent;", th.text))
	lblRateSummary := qt.NewQLabel3("Son 1 saat: —  ·  Son 24 saat: —")
	lblRateSummary.SetStyleSheet(fmt.Sprintf("font-size: 11px; font-weight: 600; color: %s; border: none; background: transparent;", th.muted))
	topHdrRow.AddWidget(lblTopHdr.QWidget)
	topHdrRow.AddStretch()
	topHdrRow.AddWidget(lblRateSummary.QWidget)
	topLay.AddLayout(topHdrRow.QLayout)
	txtTop := qt.NewQPlainTextEdit(nil)
	txtTop.SetReadOnly(true)
	txtTop.SetFont(mono)
	txtTop.SetLineWrapMode(qt.QPlainTextEdit__NoWrap)
	txtTop.SetMinimumHeight(125)
	topLay.AddWidget(txtTop.QWidget)
	ls.AddWidget(topCard.QWidget)

	tabs.AddTab(wState, "Genel Bakış")

	// =========================================================================
	// Sekme 2: Ayarlar
	// =========================================================================
	wCfg := qt.NewQWidget(nil)
	lc := qt.NewQVBoxLayout(wCfg)
	lc.SetContentsMargins(16, 16, 16, 16)
	lc.SetSpacing(12)

	stInit, _ := apiGet("/api/state")
	cfgInit := mapObj(stInit, "config")
	curOS := mapStr(stInit, "os")

	grpDoH := qt.NewQGroupBox3("DoH / DoT Sağlayıcı ve DNS Yönlendirme")
	formDoH := qt.NewQFormLayout(grpDoH.QWidget)
	formDoH.SetContentsMargins(14, 16, 14, 14)
	formDoH.SetSpacing(9)

	presets := upstreamPresets()
	cbPreset := qt.NewQComboBox(nil)
	for _, p := range presets {
		cbPreset.AddItem(p.Label)
	}
	lblPresetNote := qt.NewQLabel3("Kendi AdGuard Home / DoH / DoT adresinizi girebilir veya hazır bir sağlayıcı seçebilirsiniz.")
	lblPresetNote.SetWordWrap(true)
	lblPresetNote.SetStyleSheet(fmt.Sprintf("font-size: 11px; color: %s;", th.muted))

	eDoh := qt.NewQLineEdit(nil)
	eDoh.SetPlaceholderText("https://dns.example.com/dns-query veya tls://dns.example.com")
	initUpstream := mapStr(cfgInit, "upstream")
	eDoh.SetText(initUpstream)

	// Mevcut upstream adresine uyan hazır profil varsa seçili getir.
	for i, p := range presets {
		if i == 0 || p.Upstream == "" {
			continue
		}
		if strings.EqualFold(initUpstream, p.Upstream) ||
			(strings.Contains(p.Upstream, "nextdns.io") && strings.Contains(strings.ToLower(initUpstream), "nextdns.io") &&
				upstreamProto(initUpstream) == upstreamProto(p.Upstream)) {
			cbPreset.SetCurrentIndex(i)
			lblPresetNote.SetText(p.Note)
			break
		}
	}

	eBoot := qt.NewQLineEdit(nil)
	eBoot.SetPlaceholderText("192.168.1.1, 1.1.1.1 veya https://1.1.1.1/dns-query")
	eBoot.SetText(mapStr(cfgInit, "bootstrap"))

	cbPreset.OnCurrentIndexChanged(func(idx int) {
		if idx <= 0 || idx >= len(presets) {
			lblPresetNote.SetText("Kendi AdGuard Home / DoH / DoT adresinizi girebilir veya hazır bir sağlayıcı seçebilirsiniz.")
			return
		}
		p := presets[idx]
		eDoh.SetText(p.Upstream)
		if p.Bootstrap != "" {
			eBoot.SetText(p.Bootstrap)
		}
		if p.Note != "" {
			lblPresetNote.SetText(p.Note)
		}
	})

	eLocalDomains := qt.NewQLineEdit(nil)
	eLocalDomains.SetPlaceholderText("örn. kurum.local, sirket.dc (*.local, *.lan, *.dc ve *.ts.net yerleşik desteklenir)")
	eLocalDomains.SetText(mapStr(cfgInit, "local_domains"))

	eListen := qt.NewQLineEdit(nil)
	if curOS == "windows" {
		eListen.SetPlaceholderText("127.0.0.1:53")
	} else {
		eListen.SetPlaceholderText("127.0.0.1:5399")
	}
	eListen.SetText(mapStr(cfgInit, "listen"))

	ePanel := qt.NewQLineEdit(nil)
	ePanel.SetPlaceholderText("https://adguard.example.com (isteğe bağlı)")
	ePanel.SetText(mapStr(cfgInit, "panel"))

	formDoH.AddRow3("Sağlayıcı profili:", cbPreset.QWidget)
	formDoH.AddRow3("", lblPresetNote.QWidget)
	formDoH.AddRow3("Upstream (DoH/DoT):", eDoh.QWidget)
	formDoH.AddRow3("Bootstrap DNS:", eBoot.QWidget)
	formDoH.AddRow3("Yerel / iç alanlar:", eLocalDomains.QWidget)
	formDoH.AddRow3("Dinleme adresi:", eListen.QWidget)
	formDoH.AddRow3("AdGuard paneli:", ePanel.QWidget)
	lc.AddWidget(grpDoH.QWidget)

	grpNet := qt.NewQGroupBox3("Ağ ve LAN Paylaşımı")
	layNet := qt.NewQVBoxLayout(grpNet.QWidget)
	layNet.SetContentsMargins(14, 16, 14, 14)
	layNet.SetSpacing(9)

	cbAdapter := qt.NewQComboBox(nil)
	reloadAdapters := func(keep string) {
		cbAdapter.Clear()
		cbAdapter.AddItem("(otomatik: ilk etkin fiziksel adaptör)")
		adResp, _ := apiGet("/api/adapters")
		if arr, ok := adResp["adapters"].([]any); ok {
			for _, a := range arr {
				if s, ok := a.(string); ok && s != "" {
					cbAdapter.AddItem(s)
				}
			}
		}
		if keep != "" {
			cbAdapter.SetCurrentText(keep)
		}
	}
	reloadAdapters(mapStr(cfgInit, "adapter"))
	if curOS == "windows" {
		rowAd := qt.NewQHBoxLayout2()
		rowAd.SetSpacing(8)
		rowAd.AddWidget(qt.NewQLabel3("Ağ adaptörü:").QWidget)
		rowAd.AddWidget(cbAdapter.QWidget)
		bReloadAd := qt.NewQPushButton3("Yenile")
		bReloadAd.OnClicked(func() {
			cur := ""
			if cbAdapter.CurrentIndex() > 0 {
				cur = cbAdapter.CurrentText()
			}
			reloadAdapters(cur)
		})
		rowAd.AddWidget(bReloadAd.QWidget)
		layNet.AddLayout(rowAd.QLayout)

		lblWinNote := qt.NewQLabel3("Windows: seçilen etkin adaptörün IPv4/IPv6 DNS'i otomatik 127.0.0.1 / ::1 yapılır; Tailscale/WSL/VMware gibi sanal adaptörler otomatik atlanır ve yerel iç alan adları önceki DHCP DNS'ine yönlendirilir.")
		lblWinNote.SetWordWrap(true)
		lblWinNote.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s;", th.muted))
		layNet.AddWidget(lblWinNote.QWidget)
	} else {
		lblLinNote := qt.NewQLabel3("Linux: nftables tüm arayüzlerdeki IPv4 ve IPv6 DNS trafiğini otomatik yönlendirir; bootstrap ve split-DNS paketleri döngü olmadan muaf tutulur.")
		lblLinNote.SetWordWrap(true)
		lblLinNote.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s;", th.muted))
		layNet.AddWidget(lblLinNote.QWidget)
	}

	cbLAN := qt.NewQCheckBox3("LAN modu (aynı ağdaki telefon/tablet cihazlara DNS hizmeti ver)")
	cbLAN.SetChecked(boolFromAny(cfgInit["lan"]))
	layNet.AddWidget(cbLAN.QWidget)

	rowLAN := qt.NewQHBoxLayout2()
	rowLAN.AddWidget(qt.NewQLabel3("İzinli ağlar (CIDR):").QWidget)
	eAllow := qt.NewQLineEdit(nil)
	eAllow.SetPlaceholderText("boş bırakılırsa özel ağlar (192.168/16, 10/8, 172.16/12, 100.64/10)")
	eAllow.SetText(mapStr(cfgInit, "lan_allow"))
	rowLAN.AddWidget(eAllow.QWidget)
	layNet.AddLayout(rowLAN.QLayout)
	lc.AddWidget(grpNet.QWidget)

	rowSave := qt.NewQHBoxLayout2()
	lblSaveMsg := qt.NewQLabel3("")
	lblSaveMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.muted))
	rowSave.AddWidget(lblSaveMsg.QWidget)
	rowSave.AddStretch()
	bSave := qt.NewQPushButton3("Kaydet ve Uygula")
	bSave.SetStyleSheet(primaryBtnStyle)
	rowSave.AddWidget(bSave.QWidget)
	lc.AddLayout(rowSave.QLayout)
	lc.AddStretch()
	tabs.AddTab(wCfg, "Ayarlar")

	// =========================================================================
	// Sekme 3: Son Sorgular (Etkileşimli Tablo + Filtreler + Hızlı Whitelist/Kara Liste)
	// =========================================================================
	wLog := qt.NewQWidget(nil)
	ll := qt.NewQVBoxLayout(wLog)
	ll.SetContentsMargins(16, 14, 16, 14)
	ll.SetSpacing(8)

	rowFilter := qt.NewQHBoxLayout2()
	rowFilter.SetSpacing(8)
	eLogFilter := qt.NewQLineEdit(nil)
	eLogFilter.SetPlaceholderText("Alan adı ara (örn. google, doubleclick, banka)…")

	cbLogStatus := qt.NewQComboBox(nil)
	for _, opt := range []string{"Tüm durumlar", "Engellenenler", "Geçenler", "İzinli (Whitelist)", "Hatalar"} {
		cbLogStatus.AddItem(opt)
	}
	cbLogSource := qt.NewQComboBox(nil)
	for _, opt := range []string{"Tüm kaynaklar", "doh", "dot", "kural", "izin", "yerel", "tailscale", "önbellek", "duraklatıldı", "hata"} {
		cbLogSource.AddItem(opt)
	}

	lblLogCount := qt.NewQLabel3("")
	lblLogCount.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s;", th.muted))
	bRefreshLog := qt.NewQPushButton3("Yenile")
	bClearLog := qt.NewQPushButton3("Temizle")
	rowFilter.AddWidget(eLogFilter.QWidget)
	rowFilter.AddWidget(cbLogStatus.QWidget)
	rowFilter.AddWidget(cbLogSource.QWidget)
	rowFilter.AddWidget(lblLogCount.QWidget)
	rowFilter.AddWidget(bRefreshLog.QWidget)
	rowFilter.AddWidget(bClearLog.QWidget)
	ll.AddLayout(rowFilter.QLayout)

	tblLog := qt.NewQTableWidget3(0, 6)
	tblLog.SetHorizontalHeaderLabels([]string{"Saat", "Durum", "Tip", "Alan Adı", "Kaynak", "Süre"})
	tblLog.SetEditTriggers(qt.QAbstractItemView__NoEditTriggers)
	tblLog.SetSelectionBehavior(qt.QAbstractItemView__SelectRows)
	tblLog.SetSelectionMode(qt.QAbstractItemView__SingleSelection)
	tblLog.SetAlternatingRowColors(true)
	tblLog.SetShowGrid(false)
	tblLog.VerticalHeader().SetVisible(false)
	hdrLog := tblLog.HorizontalHeader()
	hdrLog.SetSectionResizeMode(qt.QHeaderView__Interactive)
	hdrLog.SetSectionResizeMode2(3, qt.QHeaderView__Stretch)
	tblLog.SetColumnWidth(0, 74)
	tblLog.SetColumnWidth(1, 88)
	tblLog.SetColumnWidth(2, 54)
	tblLog.SetColumnWidth(4, 118)
	tblLog.SetColumnWidth(5, 68)
	ll.AddWidget(tblLog.QWidget)

	// Seçili sorgu için hızlı Whitelist / Kara Liste çubuğu
	actLogFrame := qt.NewQFrame(wLog)
	actLogFrame.SetStyleSheet(fmt.Sprintf(
		"QFrame { background: %s; border: 1px solid %s; border-radius: 10px; }",
		th.cardAlt, th.border,
	))
	actLogLay := qt.NewQVBoxLayout(actLogFrame.QWidget)
	actLogLay.SetContentsMargins(12, 9, 12, 9)
	actLogLay.SetSpacing(6)

	rowLogAct := qt.NewQHBoxLayout2()
	rowLogAct.SetSpacing(8)
	lblLogSel := qt.NewQLabel3("Seçili alan:")
	lblLogSel.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s; border: none;", th.muted))
	eLogSel := qt.NewQLineEdit(nil)
	eLogSel.SetPlaceholderText("Tablodan bir satıra tıklayın veya alan adı yazın…")
	bLogAllow := qt.NewQPushButton3("✓ İzin Ver (Whitelist)")
	bLogAllow.SetStyleSheet(greenBtnStyle)
	bLogBlock := qt.NewQPushButton3("✕ Engelle")
	bLogBlock.SetStyleSheet(dangerBtnStyle)
	rowLogAct.AddWidget(lblLogSel.QWidget)
	rowLogAct.AddWidget(eLogSel.QWidget)
	rowLogAct.AddWidget(bLogAllow.QWidget)
	rowLogAct.AddWidget(bLogBlock.QWidget)
	actLogLay.AddLayout(rowLogAct.QLayout)

	lblLogActMsg := qt.NewQLabel3("Bir satır seçip tek tıkla İzin Listesi'ne (AdGuard filtresini atlar) veya Kara Liste'ye ekleyebilirsiniz.")
	lblLogActMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s; border: none;", th.muted))
	actLogLay.AddWidget(lblLogActMsg.QWidget)
	ll.AddWidget(actLogFrame.QWidget)
	tabs.AddTab(wLog, "Son Sorgular")

	// =========================================================================
	// Sekme 4: İzin Listesi / Whitelist (Hızlı Ekleme + Tam Düzenleyici)
	// =========================================================================
	wWlt := qt.NewQWidget(nil)
	lw := qt.NewQVBoxLayout(wWlt)
	lw.SetContentsMargins(16, 14, 16, 14)
	lw.SetSpacing(9)

	rowQuickWlt := qt.NewQHBoxLayout2()
	rowQuickWlt.SetSpacing(8)
	eQuickWlt := qt.NewQLineEdit(nil)
	eQuickWlt.SetPlaceholderText("Hızlı izin ver: alan adı (örn. banka.com, analytics.example.com)")
	bQuickWlt := qt.NewQPushButton3("İzin Listesine Ekle")
	bQuickWlt.SetStyleSheet(greenBtnStyle)
	rowQuickWlt.AddWidget(eQuickWlt.QWidget)
	rowQuickWlt.AddWidget(bQuickWlt.QWidget)
	lw.AddLayout(rowQuickWlt.QLayout)

	lblWlt := qt.NewQLabel3("Satır başına bir alan adı (kendisi + tüm alt alan adları). Hem yerel kara listeyi hem AdGuard filtresini atlayarak filtresiz şifreli DNS ile çözülür.")
	lblWlt.SetWordWrap(true)
	lblWlt.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s;", th.muted))
	lw.AddWidget(lblWlt.QWidget)

	txtWlt := qt.NewQPlainTextEdit(nil)
	txtWlt.SetFont(mono)
	lw.AddWidget(txtWlt.QWidget)

	rowWlt := qt.NewQHBoxLayout2()
	lblWltMsg := qt.NewQLabel3("")
	lblWltMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.muted))
	rowWlt.AddWidget(lblWltMsg.QWidget)
	rowWlt.AddStretch()
	bSaveWlt := qt.NewQPushButton3("İzin Listesini Kaydet")
	bSaveWlt.SetStyleSheet(greenBtnStyle)
	rowWlt.AddWidget(bSaveWlt.QWidget)
	lw.AddLayout(rowWlt.QLayout)
	tabs.AddTab(wWlt, "İzin Listesi")

	// =========================================================================
	// Sekme 5: Kara Liste (Hızlı Ekleme + Tam Düzenleyici)
	// =========================================================================
	wBlk := qt.NewQWidget(nil)
	lb := qt.NewQVBoxLayout(wBlk)
	lb.SetContentsMargins(16, 14, 16, 14)
	lb.SetSpacing(9)

	rowQuickBlk := qt.NewQHBoxLayout2()
	rowQuickBlk.SetSpacing(8)
	eQuickBlk := qt.NewQLineEdit(nil)
	eQuickBlk.SetPlaceholderText("Hızlı ekle: engellenecek alan adı (örn. ads.example.com)")
	bQuickBlk := qt.NewQPushButton3("Listeye Ekle")
	bQuickBlk.SetStyleSheet(primaryBtnStyle)
	rowQuickBlk.AddWidget(eQuickBlk.QWidget)
	rowQuickBlk.AddWidget(bQuickBlk.QWidget)
	lb.AddLayout(rowQuickBlk.QLayout)

	lblBlk := qt.NewQLabel3("Satır başına bir alan adı (kendisi + tüm alt alan adları engellenir). # ile yorum.")
	lblBlk.SetWordWrap(true)
	lblBlk.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s;", th.muted))
	lb.AddWidget(lblBlk.QWidget)

	txtBlk := qt.NewQPlainTextEdit(nil)
	txtBlk.SetFont(mono)
	lb.AddWidget(txtBlk.QWidget)

	rowBlk := qt.NewQHBoxLayout2()
	lblBlkMsg := qt.NewQLabel3("")
	lblBlkMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.muted))
	rowBlk.AddWidget(lblBlkMsg.QWidget)
	rowBlk.AddStretch()
	bSaveBlk := qt.NewQPushButton3("Kara Listeyi Kaydet")
	bSaveBlk.SetStyleSheet(primaryBtnStyle)
	rowBlk.AddWidget(bSaveBlk.QWidget)
	lb.AddLayout(rowBlk.QLayout)
	tabs.AddTab(wBlk, "Kara Liste")

	// =========================================================================
	// Sekme 5: Tanı & Hızlı Sorgu Testi
	// =========================================================================
	wDiag := qt.NewQWidget(nil)
	ld := qt.NewQVBoxLayout(wDiag)
	ld.SetContentsMargins(16, 14, 16, 14)
	ld.SetSpacing(10)

	grpQuery := qt.NewQGroupBox3("Hızlı Alan Adı Sorgula")
	layQ := qt.NewQVBoxLayout(grpQuery.QWidget)
	layQ.SetContentsMargins(12, 14, 12, 12)
	layQ.SetSpacing(8)
	rowQ := qt.NewQHBoxLayout2()
	rowQ.SetSpacing(8)
	eQuery := qt.NewQLineEdit(nil)
	eQuery.SetPlaceholderText("doubleclick.net, google.com, sunucu.kurum.dc…")
	cbQType := qt.NewQComboBox(nil)
	for _, qtName := range []string{"A", "AAAA", "TXT", "CNAME", "MX"} {
		cbQType.AddItem(qtName)
	}
	bRunQuery := qt.NewQPushButton3("Sorgula")
	bRunQuery.SetStyleSheet(primaryBtnStyle)
	rowQ.AddWidget(eQuery.QWidget)
	rowQ.AddWidget(cbQType.QWidget)
	rowQ.AddWidget(bRunQuery.QWidget)
	layQ.AddLayout(rowQ.QLayout)

	lblQRes := qt.NewQLabel3("Bir alan adı yazıp Sorgula'ya tıklayın.")
	lblQRes.SetWordWrap(true)
	lblQRes.SetFont(mono)
	lblQRes.SetStyleSheet(fmt.Sprintf(
		"font-size: 12px; color: %s; background: %s; border: 1px solid %s; border-radius: 6px; padding: 7px 10px;",
		th.text, th.input, th.border,
	))
	layQ.AddWidget(lblQRes.QWidget)
	ld.AddWidget(grpQuery.QWidget)

	txtDiag := qt.NewQPlainTextEdit(nil)
	txtDiag.SetReadOnly(true)
	txtDiag.SetFont(mono)
	txtDiag.SetLineWrapMode(qt.QPlainTextEdit__NoWrap)
	ld.AddWidget(txtDiag.QWidget)

	rowDiag := qt.NewQHBoxLayout2()
	lblDiagMsg := qt.NewQLabel3("")
	lblDiagMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s;", th.muted))
	rowDiag.AddWidget(lblDiagMsg.QWidget)
	rowDiag.AddStretch()
	bCopyDiag := qt.NewQPushButton3("Tanıyı Kopyala")
	bDiag := qt.NewQPushButton3("Tanıyı Yenile")
	rowDiag.AddWidget(bCopyDiag.QWidget)
	rowDiag.AddWidget(bDiag.QWidget)
	ld.AddLayout(rowDiag.QLayout)
	tabs.AddTab(wDiag, "Tanı && Test")

	// =========================================================================
	// Sekme 7: Hakkında
	// =========================================================================
	wAbout := qt.NewQWidget(nil)
	la := qt.NewQVBoxLayout(wAbout)
	la.SetContentsMargins(20, 18, 20, 18)
	la.SetSpacing(12)

	aboutHero := qt.NewQFrame(wAbout)
	aboutHero.SetStyleSheet(fmt.Sprintf(
		"QFrame { background: %s; border: 1px solid %s; border-radius: 12px; }",
		th.cardAlt, th.border,
	))
	heroLay := qt.NewQHBoxLayout(aboutHero.QWidget)
	heroLay.SetContentsMargins(18, 16, 18, 16)
	heroLay.SetSpacing(14)

	if hasAppPix {
		lblAboutLogo := qt.NewQLabel2()
		lblAboutLogo.SetPixmap(appPix.Scaled3(56, 56, qt.KeepAspectRatio, qt.SmoothTransformation))
		lblAboutLogo.SetStyleSheet("border: none; background: transparent;")
		heroLay.AddWidget(lblAboutLogo.QWidget)
	}

	heroCol := qt.NewQVBoxLayout2()
	heroCol.SetSpacing(4)
	lblAboutName := qt.NewQLabel3("dnsguard  v" + Version)
	lblAboutName.SetStyleSheet(fmt.Sprintf("font-size: 20px; font-weight: 700; color: %s; border: none; background: transparent;", th.text))
	lblAboutDesc := qt.NewQLabel3("Yerel DoH / DoT DNS proxy ve reklam engelleyici. Sistem DNS ayarlarını bozmadan tüm sorguları şifreli yukarı akış üzerinden filtreler; Tailscale ve yerel ağlar için Split-DNS, yerel izin/kara liste ve geçici duraklatma desteği sunar.")
	lblAboutDesc.SetWordWrap(true)
	lblAboutDesc.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s; border: none; background: transparent;", th.muted))
	heroCol.AddWidget(lblAboutName.QWidget)
	heroCol.AddWidget(lblAboutDesc.QWidget)
	heroLay.AddLayout(heroCol.QLayout)
	la.AddWidget(aboutHero.QWidget)

	grpInfo := qt.NewQGroupBox3("Uygulama ve Ortam Bilgileri")
	formInfo := qt.NewQFormLayout(grpInfo.QWidget)
	formInfo.SetContentsMargins(14, 16, 14, 14)
	formInfo.SetSpacing(8)
	lblInfoVer := qt.NewQLabel3("v" + Version)
	lblInfoOS := qt.NewQLabel3(fmt.Sprintf("%s / %s", runtime.GOOS, runtime.GOARCH))
	lblInfoCfg := qt.NewQLabel3(configPath())
	lblInfoCfg.SetTextInteractionFlags(qt.TextSelectableByMouse)
	lblInfoRules := qt.NewQLabel3(blocklistPath() + "  ·  " + whitelistPath())
	lblInfoRules.SetWordWrap(true)
	lblInfoRules.SetTextInteractionFlags(qt.TextSelectableByMouse)
	lblInfoRepo := qt.NewQLabel3("https://github.com/akdrhmz/dnsguard")
	lblInfoRepo.SetTextInteractionFlags(qt.TextSelectableByMouse)
	formInfo.AddRow3("Sürüm:", lblInfoVer.QWidget)
	formInfo.AddRow3("Platform:", lblInfoOS.QWidget)
	formInfo.AddRow3("Yapılandırma:", lblInfoCfg.QWidget)
	formInfo.AddRow3("Kural dosyaları:", lblInfoRules.QWidget)
	formInfo.AddRow3("Kaynak kodu:", lblInfoRepo.QWidget)
	la.AddWidget(grpInfo.QWidget)

	aboutActRow := qt.NewQHBoxLayout2()
	aboutActRow.SetSpacing(8)
	bCheckUpd := qt.NewQPushButton3("Güncellemeleri Denetle")
	bCheckUpd.SetStyleSheet(primaryBtnStyle)
	bOpenRepo := qt.NewQPushButton3("GitHub Deposunu Aç")
	bOpenCfgDir := qt.NewQPushButton3("Ayar Klasörünü Aç")
	aboutActRow.AddWidget(bCheckUpd.QWidget)
	aboutActRow.AddWidget(bOpenCfgDir.QWidget)
	aboutActRow.AddWidget(bOpenRepo.QWidget)
	aboutActRow.AddStretch()
	la.AddLayout(aboutActRow.QLayout)

	lblUpdStatus := qt.NewQLabel3("")
	lblUpdStatus.SetWordWrap(true)
	lblUpdStatus.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s;", th.muted))
	la.AddWidget(lblUpdStatus.QWidget)

	bCheckUpd.OnClicked(func() {
		lblUpdStatus.SetText("GitHub Releases denetleniyor…")
		lblUpdStatus.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s;", th.accent))
		r, err := apiGet("/api/update/check")
		if err != nil || !boolFromAny(r["ok"]) {
			msg := mapStr(r, "error")
			if err != nil {
				msg = err.Error()
			}
			lblUpdStatus.SetText("Denetlenemedi: " + msg)
			lblUpdStatus.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s;", th.red))
			return
		}
		if boolFromAny(r["newer"]) {
			lblUpdStatus.SetText(fmt.Sprintf("Yeni sürüm hazır: %s (kurulu: v%s) — güncellemek için: dnsguard --update", mapStr(r, "latest"), mapStr(r, "current")))
			lblUpdStatus.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.amber))
		} else {
			lblUpdStatus.SetText(fmt.Sprintf("✓ Güncel sürüm kullanıyorsunuz (v%s).", mapStr(r, "current")))
			lblUpdStatus.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.green))
		}
	})
	bOpenCfgDir.OnClicked(func() {
		openBrowser(configDir())
	})
	bOpenRepo.OnClicked(func() {
		openBrowser("https://github.com/akdrhmz/dnsguard")
	})

	la.AddStretch()
	tabs.AddTab(wAbout, "Hakkında")

	// ---------- Alt Çubuk ----------
	bbar := qt.NewQHBoxLayout2()
	lblFooter := qt.NewQLabel3("Yerel API: 127.0.0.1:5380 · Yapılandırma: " + configPath())
	lblFooter.SetStyleSheet(fmt.Sprintf("font-size: 11px; color: %s;", th.muted))
	bbar.AddWidget(lblFooter.QWidget)
	bbar.AddStretch()
	bClose := qt.NewQPushButton3("Pencereyi Kapat")
	bbar.AddWidget(bClose.QWidget)
	root.AddLayout(bbar.QLayout)

	// ---------- Veri Yükleme ve Yardımcılar ----------
	linesOf := func(r map[string]any, key string) []string {
		var out []string
		if arr, ok := r[key].([]any); ok {
			for _, l := range arr {
				if s, ok := l.(string); ok {
					out = append(out, s)
				}
			}
		}
		return out
	}

	type uiLogEntry struct {
		TimeStr string
		Name    string
		Type    string
		Blocked bool
		Source  string
		Ms      int64
	}
	var cachedLogEntries []uiLogEntry
	var shownLogDomains []string

	colRedBrush := qt.NewQBrush3(qt.NewQColor6(th.red))
	colGreenBrush := qt.NewQBrush3(qt.NewQColor6(th.green))
	colAccentBrush := qt.NewQBrush3(qt.NewQColor6(th.accent))
	colAmberBrush := qt.NewQBrush3(qt.NewQColor6(th.amber))
	colMutedBrush := qt.NewQBrush3(qt.NewQColor6(th.muted))

	renderLog := func() {
		q := strings.ToLower(strings.TrimSpace(eLogFilter.Text()))
		stIdx := cbLogStatus.CurrentIndex() // 0:Tümü, 1:Engelli, 2:Geçenler, 3:İzinli, 4:Hatalar
		srcSel := ""
		if cbLogSource.CurrentIndex() > 0 {
			srcSel = cbLogSource.CurrentText()
		}

		var filtered []uiLogEntry
		for _, e := range cachedLogEntries {
			isWlt := strings.HasPrefix(e.Source, "izin")
			isErr := e.Source == "hata"
			switch stIdx {
			case 1:
				if !e.Blocked {
					continue
				}
			case 2:
				if e.Blocked || isErr {
					continue
				}
			case 3:
				if !isWlt {
					continue
				}
			case 4:
				if !isErr {
					continue
				}
			}
			if srcSel != "" {
				if srcSel == "izin" {
					if !isWlt {
						continue
					}
				} else if e.Source != srcSel {
					continue
				}
			}
			if q != "" {
				hay := strings.ToLower(e.Name + " " + e.Source + " " + e.Type)
				if !strings.Contains(hay, q) {
					continue
				}
			}
			filtered = append(filtered, e)
		}

		lblLogCount.SetText(fmt.Sprintf("%d / %d kayıt", len(filtered), len(cachedLogEntries)))
		tblLog.SetRowCount(len(filtered))
		shownLogDomains = make([]string, len(filtered))
		for i, e := range filtered {
			shownLogDomains[i] = e.Name
			statusTxt := "GEÇTİ"
			statusBrush := colGreenBrush
			switch {
			case e.Blocked:
				statusTxt = "ENGELLİ"
				statusBrush = colRedBrush
			case strings.HasPrefix(e.Source, "izin"):
				statusTxt = "İZİN"
				statusBrush = colAccentBrush
			case e.Source == "duraklatıldı":
				statusTxt = "DURAKLAT"
				statusBrush = colAmberBrush
			case e.Source == "hata":
				statusTxt = "HATA"
				statusBrush = colAmberBrush
			}

			itTime := qt.NewQTableWidgetItem2(e.TimeStr)
			itTime.SetForeground(colMutedBrush)
			itStatus := qt.NewQTableWidgetItem2(statusTxt)
			itStatus.SetForeground(statusBrush)
			itType := qt.NewQTableWidgetItem2(e.Type)
			itName := qt.NewQTableWidgetItem2(e.Name)
			itName.SetFont(mono)
			itSrc := qt.NewQTableWidgetItem2(e.Source)
			itSrc.SetForeground(colMutedBrush)
			itMs := qt.NewQTableWidgetItem2(fmt.Sprintf("%d ms", e.Ms))
			itMs.SetForeground(colMutedBrush)

			tblLog.SetItem(i, 0, itTime)
			tblLog.SetItem(i, 1, itStatus)
			tblLog.SetItem(i, 2, itType)
			tblLog.SetItem(i, 3, itName)
			tblLog.SetItem(i, 4, itSrc)
			tblLog.SetItem(i, 5, itMs)
		}
	}

	loadLog := func() {
		r, err := apiGet("/api/querylog")
		if err != nil {
			lblLogCount.SetText("hata")
			return
		}
		var out []uiLogEntry
		if arr, ok := r["entries"].([]any); ok {
			for _, raw := range arr {
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				tStr := mapStr(m, "time")
				if ts, err := time.Parse(time.RFC3339Nano, tStr); err == nil {
					tStr = ts.Local().Format("15:04:05")
				} else if len(tStr) >= 19 {
					tStr = tStr[11:19]
				}
				out = append(out, uiLogEntry{
					TimeStr: tStr,
					Name:    strings.TrimSuffix(mapStr(m, "name"), "."),
					Type:    mapStr(m, "type"),
					Blocked: boolFromAny(m["blocked"]),
					Source:  mapStr(m, "source"),
					Ms:      int64(numVal(m["ms"])),
				})
			}
		}
		cachedLogEntries = out
		renderLog()
	}

	loadDiag := func() {
		r, err := apiGet("/api/diag")
		if err != nil {
			txtDiag.SetPlainText("tanı alınamadı: " + err.Error())
			return
		}
		txtDiag.SetPlainText(strings.Join(linesOf(r, "lines"), "\n"))
	}

	loadWlt := func() {
		r, err := apiGet("/api/whitelist")
		if err != nil {
			return
		}
		txtWlt.SetPlainText(mapStr(r, "text"))
		lblWlt.SetText(fmt.Sprintf("Yerel izin listesi (%v kural yüklü) — hem yerel kara listeyi hem AdGuard filtresini atlayarak filtresiz şifreli DNS ile çözülür.", r["count"]))
	}

	loadBlk := func() {
		r, err := apiGet("/api/blocklist")
		if err != nil {
			return
		}
		txtBlk.SetPlainText(mapStr(r, "text"))
		lblBlk.SetText(fmt.Sprintf("Yerel kara liste (%v kural yüklü) — satır başına bir alan adı, # ile yorum.", r["count"]))
	}

	setHint := func(msg, color, bg string) {
		if color == "" {
			color = th.muted
		}
		if bg == "" {
			bg = th.card
		}
		hint.SetText(msg)
		hint.SetStyleSheet(fmt.Sprintf(
			"font-size: 12px; color: %s; background: %s; border: 1px solid %s; border-radius: 6px; padding: 7px 10px;",
			color, bg, th.border,
		))
	}

	var curPanelURL string
	refresh := func() {
		s, err := apiGet("/api/state")
		if err != nil {
			lblBadge.SetText("● BAĞLANTI YOK")
			lblBadge.SetStyleSheet(fmt.Sprintf(
				"font-size: 12px; font-weight: 700; color: %s; background: %s; border: 1px solid %s; border-radius: 14px; padding: 5px 14px;",
				th.red, th.redBg, th.red,
			))
			return
		}
		on := boolFromAny(s["on"])
		paused := boolFromAny(s["paused"])
		pauseRem := int64(numVal(s["pause_remaining_sec"]))
		txt := mapStr(s, "status")
		ver := mapStr(s, "version")
		proto := strings.ToUpper(mapStr(s, "proto"))
		if proto == "" {
			proto = "DOH"
		}
		lblSub.SetText(fmt.Sprintf("Yerel %s DNS & Reklam Engelleme · v%s", proto, ver))

		switch {
		case paused:
			lblBadge.SetText("● DURAKLATILDI (" + formatCountdown(pauseRem) + ")")
			lblBadge.SetStyleSheet(fmt.Sprintf(
				"font-size: 12px; font-weight: 700; color: %s; background: %s; border: 1px solid %s; border-radius: 14px; padding: 5px 14px;",
				th.amber, th.amberBg, th.amber,
			))
			bQuickToggle.SetText("Devam Et")
			bQuickToggle.SetStyleSheet(greenBtnStyle)
		case txt == "AÇIK":
			lblBadge.SetText("● KORUMA AÇIK")
			lblBadge.SetStyleSheet(fmt.Sprintf(
				"font-size: 12px; font-weight: 700; color: %s; background: %s; border: 1px solid %s; border-radius: 14px; padding: 5px 14px;",
				th.green, th.greenBg, th.green,
			))
			bQuickToggle.SetText("Kapat")
			bQuickToggle.SetStyleSheet(dangerBtnStyle)
		case strings.Contains(txt, "sorunlu"):
			lblBadge.SetText("● PROXY SORUNLU")
			lblBadge.SetStyleSheet(fmt.Sprintf(
				"font-size: 12px; font-weight: 700; color: %s; background: %s; border: 1px solid %s; border-radius: 14px; padding: 5px 14px;",
				th.amber, th.amberBg, th.amber,
			))
			bQuickToggle.SetText("Kapat")
			bQuickToggle.SetStyleSheet(dangerBtnStyle)
		default:
			lblBadge.SetText("● KAPALI")
			lblBadge.SetStyleSheet(fmt.Sprintf(
				"font-size: 12px; font-weight: 700; color: %s; background: %s; border: 1px solid %s; border-radius: 14px; padding: 5px 14px;",
				th.muted, th.cardAlt, th.border,
			))
			bQuickToggle.SetText("Korumayı Aç")
			bQuickToggle.SetStyleSheet(greenBtnStyle)
		}

		stats := mapObj(s, "stats")
		qCnt := int64(numVal(stats["queries"]))
		bCnt := int64(numVal(stats["blocked"]))
		hQ := int64(numVal(stats["hour_queries"]))
		hB := int64(numVal(stats["hour_blocked"]))
		dQ := int64(numVal(stats["day_queries"]))
		dB := int64(numVal(stats["day_blocked"]))
		upSec := int64(numVal(s["uptime_sec"]))
		cacheCnt := int64(numVal(s["cache"]))
		blkCnt := int64(numVal(s["blocklist"]))
		wltCnt := int64(numVal(s["whitelist"]))

		vQueries.SetText(fmt.Sprintf("%d", qCnt))
		sQueries.SetText(fmt.Sprintf("1sa: %d · süre: %s", hQ, formatUptime(upSec)))
		vBlocked.SetText(fmt.Sprintf("%d", bCnt))
		sBlocked.SetText(fmt.Sprintf("1sa: %d · 24sa: %d", hB, dB))
		ratio := 0.0
		if qCnt > 0 {
			ratio = float64(bCnt) * 100.0 / float64(qCnt)
		}
		hRatio := 0.0
		if hQ > 0 {
			hRatio = float64(hB) * 100.0 / float64(hQ)
		}
		dRatio := 0.0
		if dQ > 0 {
			dRatio = float64(dB) * 100.0 / float64(dQ)
		}
		vRatio.SetText(fmt.Sprintf("%%%.1f", ratio))
		sRatio.SetText(fmt.Sprintf("1sa: %%%.1f · 24sa: %%%.1f", hRatio, dRatio))
		vRules.SetText(fmt.Sprintf("%d / %d·%d", cacheCnt, blkCnt, wltCnt))
		sRules.SetText("önbellek · kara / izin")
		lblRateSummary.SetText(fmt.Sprintf("Son 1 saat: %d/%d (%%%.1f)  ·  Son 24 saat: %d/%d (%%%.1f)", hB, hQ, hRatio, dB, dQ, dRatio))

		// Top engellenenler
		if topArr, ok := stats["top"].([]any); ok && len(topArr) > 0 {
			maxC := 1
			type kvRow struct {
				name  string
				count int
			}
			var rows []kvRow
			for _, item := range topArr {
				if m, ok := item.(map[string]any); ok {
					cnt := int(numVal(m["count"]))
					if cnt > maxC {
						maxC = cnt
					}
					rows = append(rows, kvRow{name: mapStr(m, "name"), count: cnt})
				}
			}
			var sb strings.Builder
			for i, r := range rows {
				bars := (r.count * 12) / maxC
				if bars < 1 {
					bars = 1
				}
				fmt.Fprintf(&sb, "%2d. %-38s %5d  %s\n", i+1, r.name, r.count, strings.Repeat("█", bars))
			}
			txtTop.SetPlainText(strings.TrimRight(sb.String(), "\n"))
		} else {
			txtTop.SetPlainText("(henüz engellenen alan adı yok)")
		}

		bOn.SetEnabled(!on)
		bOff.SetEnabled(on)
		bPause5.SetEnabled(on)
		bPause15.SetEnabled(on)
		bPause60.SetEnabled(on)
		bResume.SetVisible(paused)
		cbAuto.SetChecked(boolFromAny(s["autostart"]))

		cfgNow := mapObj(s, "config")
		curPanelURL = strings.TrimSpace(mapStr(cfgNow, "panel"))
		bOpenPanel.SetEnabled(curPanelURL != "")

		if e := mapStr(s, "error"); e != "" {
			setHint("Son hata: "+e, th.red, th.redBg)
		}
	}

	// ---------- Olaylar ----------
	doEnable := func() {
		setHint("Koruma açılıyor…", th.accent, th.card)
		r, err := apiPost("/api/on", nil)
		if err != nil {
			setHint("Açılamadı: "+err.Error(), th.red, th.redBg)
		} else if e := mapStr(r, "error"); e != "" {
			setHint("Açılamadı: "+e, th.red, th.redBg)
		} else {
			setHint("✓ Reklam engelleme etkinleştirildi.", th.green, th.greenBg)
		}
		refresh()
	}
	doDisable := func() {
		r, err := apiPost("/api/off", nil)
		if err != nil {
			setHint("Kapatılamadı: "+err.Error(), th.red, th.redBg)
		} else if e := mapStr(r, "error"); e != "" {
			setHint("Kısmi hata: "+e, th.amber, th.amberBg)
		} else {
			setHint("Koruma kapatıldı (yönlendirme kaldırıldı).", th.muted, th.card)
		}
		refresh()
	}

	doPause := func(mins int) {
		r, err := apiPost("/api/pause", map[string]any{"minutes": mins})
		if err != nil || !boolFromAny(r["ok"]) {
			errMsg := mapStr(r, "error")
			if err != nil {
				errMsg = err.Error()
			}
			setHint("Duraklatılamadı: "+errMsg, th.red, th.redBg)
		} else {
			setHint(fmt.Sprintf("⏸ Koruma %d dakika duraklatıldı (süre bitince otomatik açılır).", mins), th.amber, th.amberBg)
		}
		refresh()
	}
	doResume := func() {
		_, _ = apiPost("/api/resume", nil)
		setHint("✓ Duraklatma bitti — koruma yeniden etkin.", th.green, th.greenBg)
		refresh()
	}

	bOn.OnClicked(doEnable)
	bOff.OnClicked(doDisable)
	bPause5.OnClicked(func() { doPause(5) })
	bPause15.OnClicked(func() { doPause(15) })
	bPause60.OnClicked(func() { doPause(60) })
	bResume.OnClicked(doResume)
	bRefreshSplit.OnClicked(func() {
		_, _ = apiPost("/api/splitdns/refresh", nil)
		setHint("✓ Split-DNS ve upstream IP önbelleği yenilendi.", th.green, th.greenBg)
		refresh()
	})
	bQuickToggle.OnClicked(func() {
		if s, err := apiGet("/api/state"); err == nil {
			if boolFromAny(s["paused"]) {
				doResume()
				return
			}
			if boolFromAny(s["on"]) {
				doDisable()
				return
			}
		}
		doEnable()
	})
	bTest.OnClicked(func() {
		setHint("Bağlantı ve filtre test ediliyor…", th.accent, th.card)
		r, err := apiGet("/api/test")
		if err != nil {
			setHint("Test başarısız: "+err.Error(), th.red, th.redBg)
			return
		}
		up := mapObj(r, "upstream")
		fl := mapObj(r, "filter")
		msg := fmt.Sprintf("Upstream: %s  ·  Filtre: %s", mapStr(up, "message"), mapStr(fl, "message"))
		if boolFromAny(up["ok"]) && boolFromAny(fl["ok"]) {
			setHint("✓ "+msg, th.green, th.greenBg)
		} else if boolFromAny(up["ok"]) {
			setHint("⚠ "+msg, th.amber, th.amberBg)
		} else {
			setHint("✗ "+msg, th.red, th.redBg)
		}
	})
	bClearCache.OnClicked(func() {
		_, _ = apiPost("/api/cache/clear", nil)
		setHint("✓ DNS önbelleği temizlendi.", th.green, th.greenBg)
		refresh()
	})
	bRestart.OnClicked(func() {
		setHint("Proxy ve yönlendirme yenileniyor…", th.accent, th.card)
		r, err := apiPost("/api/restart", nil)
		if err != nil || !boolFromAny(r["ok"]) {
			setHint("Yenilenemedi: "+mapStr(r, "error"), th.red, th.redBg)
		} else {
			setHint("✓ Proxy ve yönlendirme yenilendi.", th.green, th.greenBg)
		}
		refresh()
	})
	bOpenPanel.OnClicked(func() {
		if curPanelURL != "" {
			openBrowser(curPanelURL)
		}
	})
	cbAuto.OnClicked(func() {
		_, _ = apiPost("/api/autostart", map[string]any{"on": cbAuto.IsChecked()})
		setHint("✓ Açılış tercihi güncellendi.", th.green, th.greenBg)
	})

	bSave.OnClicked(func() {
		adapter := ""
		if cbAdapter.CurrentIndex() > 0 {
			adapter = cbAdapter.CurrentText()
		}
		body := map[string]any{
			"upstream":      strings.TrimSpace(eDoh.Text()),
			"bootstrap":     strings.TrimSpace(eBoot.Text()),
			"local_domains": strings.TrimSpace(eLocalDomains.Text()),
			"listen":        strings.TrimSpace(eListen.Text()),
			"panel":         strings.TrimSpace(ePanel.Text()),
			"adapter":       adapter,
			"lan":           cbLAN.IsChecked(),
			"lan_allow":     strings.TrimSpace(eAllow.Text()),
		}
		r, err := apiPost("/api/config", body)
		if err != nil || !boolFromAny(r["ok"]) {
			errMsg := mapStr(r, "error")
			if err != nil {
				errMsg = err.Error()
			}
			lblSaveMsg.SetText("✗ Kaydedilemedi: " + errMsg)
			lblSaveMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.red))
			return
		}
		lblSaveMsg.SetText("✓ Kaydedildi ve uygulandı.")
		lblSaveMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.green))
		refresh()
	})

	eLogFilter.OnTextChanged(func(_ string) { renderLog() })
	cbLogStatus.OnCurrentIndexChanged(func(_ int) { renderLog() })
	cbLogSource.OnCurrentIndexChanged(func(_ int) { renderLog() })
	bRefreshLog.OnClicked(loadLog)
	bClearLog.OnClicked(func() {
		_, _ = apiPost("/api/querylog", nil)
		eLogSel.SetText("")
		loadLog()
	})
	tblLog.OnCellClicked(func(row, _ int) {
		if row >= 0 && row < len(shownLogDomains) {
			eLogSel.SetText(shownLogDomains[row])
		}
	})
	bLogAllow.OnClicked(func() {
		d := strings.TrimSpace(eLogSel.Text())
		if d == "" {
			lblLogActMsg.SetText("Önce tablodan bir satır seçin veya alan adı yazın.")
			lblLogActMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s; border: none;", th.amber))
			return
		}
		r, err := apiPost("/api/whitelist/add", map[string]any{"domain": d})
		if err != nil || !boolFromAny(r["ok"]) {
			lblLogActMsg.SetText("✗ İzin verilemedi: " + mapStr(r, "error"))
			lblLogActMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s; border: none;", th.red))
			return
		}
		lblLogActMsg.SetText(fmt.Sprintf("✓ %s izin listesine eklendi (önbellek temizlendi; toplam %v izin).", d, r["count"]))
		lblLogActMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s; border: none;", th.green))
		loadWlt()
		loadBlk()
		refresh()
	})
	bLogBlock.OnClicked(func() {
		d := strings.TrimSpace(eLogSel.Text())
		if d == "" {
			lblLogActMsg.SetText("Önce tablodan bir satır seçin veya alan adı yazın.")
			lblLogActMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s; border: none;", th.amber))
			return
		}
		r, err := apiPost("/api/blocklist/add", map[string]any{"domain": d})
		if err != nil || !boolFromAny(r["ok"]) {
			lblLogActMsg.SetText("✗ Engellenemedi: " + mapStr(r, "error"))
			lblLogActMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s; border: none;", th.red))
			return
		}
		lblLogActMsg.SetText(fmt.Sprintf("✓ %s kara listeye eklendi (önbellek temizlendi; toplam %v kural).", d, r["count"]))
		lblLogActMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s; border: none;", th.red))
		loadBlk()
		loadWlt()
		refresh()
	})

	doQuickAddWlt := func() {
		d := strings.TrimSpace(eQuickWlt.Text())
		if d == "" {
			return
		}
		r, err := apiPost("/api/whitelist/add", map[string]any{"domain": d})
		if err != nil || !boolFromAny(r["ok"]) {
			lblWltMsg.SetText("✗ Eklenemedi: " + mapStr(r, "error"))
			lblWltMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.red))
			return
		}
		eQuickWlt.SetText("")
		lblWltMsg.SetText(fmt.Sprintf("✓ İzin verildi (%v kural yüklü, önbellek temizlendi).", r["count"]))
		lblWltMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.green))
		loadWlt()
		loadBlk()
		refresh()
	}
	bQuickWlt.OnClicked(doQuickAddWlt)
	eQuickWlt.OnReturnPressed(doQuickAddWlt)

	bSaveWlt.OnClicked(func() {
		r, err := apiPost("/api/whitelist", map[string]any{"text": txtWlt.ToPlainText()})
		if err != nil || !boolFromAny(r["ok"]) {
			lblWltMsg.SetText("✗ Kaydedilemedi: " + mapStr(r, "error"))
			lblWltMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.red))
			return
		}
		lblWlt.SetText(fmt.Sprintf("Yerel izin listesi (%v kural yüklü) — hem yerel kara listeyi hem AdGuard filtresini atlayarak filtresiz şifreli DNS ile çözülür.", r["count"]))
		lblWltMsg.SetText("✓ İzin listesi kaydedildi ve önbellek temizlendi.")
		lblWltMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.green))
		refresh()
	})

	doQuickAddBlk := func() {
		d := strings.TrimSpace(eQuickBlk.Text())
		if d == "" {
			return
		}
		r, err := apiPost("/api/blocklist/add", map[string]any{"domain": d})
		if err != nil || !boolFromAny(r["ok"]) {
			lblBlkMsg.SetText("✗ Eklenemedi: " + mapStr(r, "error"))
			lblBlkMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.red))
			return
		}
		eQuickBlk.SetText("")
		lblBlkMsg.SetText(fmt.Sprintf("✓ Eklendi (%v kural yüklü).", r["count"]))
		lblBlkMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.green))
		loadBlk()
		loadWlt()
		refresh()
	}
	bQuickBlk.OnClicked(doQuickAddBlk)
	eQuickBlk.OnReturnPressed(doQuickAddBlk)

	bSaveBlk.OnClicked(func() {
		r, err := apiPost("/api/blocklist", map[string]any{"text": txtBlk.ToPlainText()})
		if err != nil || !boolFromAny(r["ok"]) {
			lblBlkMsg.SetText("✗ Kaydedilemedi: " + mapStr(r, "error"))
			lblBlkMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.red))
			return
		}
		lblBlk.SetText(fmt.Sprintf("Yerel kara liste (%v kural yüklü) — satır başına bir alan adı, # ile yorum.", r["count"]))
		lblBlkMsg.SetText("✓ Kara liste kaydedildi ve önbellek temizlendi.")
		lblBlkMsg.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 600; color: %s;", th.green))
		refresh()
	})

	doQueryTest := func() {
		name := strings.TrimSpace(eQuery.Text())
		if name == "" {
			return
		}
		qtyp := cbQType.CurrentText()
		lblQRes.SetText("Sorgulanıyor…")
		r, err := apiGet("/api/query?name=" + url.QueryEscape(name) + "&type=" + url.QueryEscape(qtyp))
		if err != nil {
			lblQRes.SetText("Hata: " + err.Error())
			return
		}
		src := mapStr(r, "source")
		rcode := mapStr(r, "rcode")
		ms := int64(numVal(r["ms"]))
		addrs := strList(r["addresses"])
		errStr := mapStr(r, "error")
		flag := "GEÇTİ"
		if boolFromAny(r["blocked"]) {
			flag = "ENGELLİ"
		} else if strings.HasPrefix(src, "izin") {
			flag = "İZİN"
		}
		if errStr != "" {
			lblQRes.SetText(fmt.Sprintf("✗ %s (%s) → HATA: %s", name, qtyp, errStr))
			return
		}
		addrText := "-"
		if len(addrs) > 0 {
			addrText = strings.Join(addrs, ", ")
		}
		lblQRes.SetText(fmt.Sprintf("%s  |  %s (%s)  |  kaynak: %s (%d ms)  |  yanıt: %s  |  kayıt: %s",
			flag, name, qtyp, src, ms, rcode, addrText))
	}
	bRunQuery.OnClicked(doQueryTest)
	eQuery.OnReturnPressed(doQueryTest)

	bDiag.OnClicked(func() {
		loadDiag()
		lblDiagMsg.SetText("Tanı güncellendi.")
	})
	bCopyDiag.OnClicked(func() {
		if cb := qt.QGuiApplication_Clipboard(); cb != nil {
			cb.SetText(txtDiag.ToPlainText())
			lblDiagMsg.SetText("✓ Tanı çıktısı panoya kopyalandı.")
		}
	})
	bClose.OnClicked(func() { dlg.QWidget.Close() })

	tabs.OnCurrentChanged(func(idx int) {
		switch idx {
		case 2:
			loadLog()
		case 3:
			loadWlt()
		case 4:
			loadBlk()
		case 5:
			loadDiag()
		}
	})

	refresh()
	loadWlt()
	loadBlk()

	switch strings.ToLower(strings.TrimSpace(initialTab)) {
	case "settings", "ayarlar":
		tabs.SetCurrentIndex(1)
	case "log", "sorgular":
		tabs.SetCurrentIndex(2)
	case "whitelist", "izin":
		tabs.SetCurrentIndex(3)
	case "blocklist", "kara":
		tabs.SetCurrentIndex(4)
	case "diag", "tani":
		tabs.SetCurrentIndex(5)
	case "about", "hakkinda":
		tabs.SetCurrentIndex(6)
	}

	t := qt.NewQTimer()
	t.OnTimeout(func() {
		refresh()
		if tabs.CurrentIndex() == 2 {
			loadLog()
		}
	})
	t.Start(3000)

	dlg.Show()
	platformApplyWindowTheme(dlg.WinId(), dark)
	dlg.Raise()
	dlg.ActivateWindow()
	qt.QApplication_Exec()
}

func boolFromAny(v any) bool {
	b, _ := v.(bool)
	return b
}

// uiStyleSheet: Fusion üstüne modern, yüksek kontrastlı açık/koyu tema.
func uiStyleSheet(th uiTheme) string {
	return fmt.Sprintf(`
QDialog { background: %[1]s; }
QLabel { color: %[3]s; background: transparent; }
QGroupBox {
  background: %[8]s;
  border: 1px solid %[4]s;
  border-radius: 10px;
  margin-top: 12px;
  padding-top: 8px;
  font-weight: 700;
  color: %[3]s;
}
QGroupBox::title {
  subcontrol-origin: margin;
  subcontrol-position: top left;
  left: 12px;
  padding: 0 6px;
  color: %[5]s;
}
QTabWidget::pane {
  border: 1px solid %[4]s;
  border-radius: 12px;
  top: -1px;
  background: %[2]s;
}
QTabBar::tab {
  background: transparent;
  color: %[5]s;
  padding: 8px 18px;
  margin-right: 4px;
  border: 1px solid transparent;
  border-top-left-radius: 9px;
  border-top-right-radius: 9px;
  font-weight: 600;
}
QTabBar::tab:selected {
  background: %[2]s;
  color: %[3]s;
  border: 1px solid %[4]s;
  border-bottom-color: %[2]s;
}
QTabBar::tab:hover:!selected {
  color: %[3]s;
  background: %[8]s;
}
QPushButton {
  background: %[2]s;
  color: %[3]s;
  border: 1px solid %[4]s;
  border-radius: 8px;
  padding: 7px 14px;
  font-weight: 600;
}
QPushButton:hover {
  border-color: %[7]s;
  background: %[8]s;
}
QPushButton:pressed {
  background: %[7]s;
  color: #ffffff;
}
QPushButton:disabled {
  color: %[5]s;
  background: %[8]s;
}
QLineEdit, QPlainTextEdit, QComboBox {
  background: %[6]s;
  color: %[3]s;
  border: 1px solid %[4]s;
  border-radius: 7px;
  padding: 6px 9px;
  selection-background-color: %[7]s;
  selection-color: #ffffff;
}
QLineEdit:focus, QPlainTextEdit:focus, QComboBox:focus {
  border-color: %[7]s;
}
QComboBox::drop-down {
  border: none;
  width: 24px;
}
QCheckBox {
  color: %[3]s;
  spacing: 8px;
  font-weight: 500;
}
QTableWidget {
  background: %[6]s;
  alternate-background-color: %[8]s;
  color: %[3]s;
  border: 1px solid %[4]s;
  border-radius: 8px;
  selection-background-color: %[7]s;
  selection-color: #ffffff;
  outline: 0;
}
QTableWidget::item {
  padding: 5px 8px;
}
QHeaderView::section {
  background: %[8]s;
  color: %[5]s;
  border: none;
  border-bottom: 1px solid %[4]s;
  padding: 6px 8px;
  font-weight: 700;
  font-size: 11px;
}
`, th.bg, th.card, th.text, th.border, th.muted, th.input, th.accent, th.cardAlt)
}
