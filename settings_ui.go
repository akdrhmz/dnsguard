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

func runSettingsWindow() {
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
	lblSub := qt.NewQLabel3("Yerel DoH DNS & Reklam Engelleme · v" + Version)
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

	// En Çok Engellenen Alan Adları Kartı
	topCard := qt.NewQFrame(wState)
	topCard.SetStyleSheet(fmt.Sprintf("QFrame { background: %s; border: 1px solid %s; border-radius: 10px; }", th.cardAlt, th.border))
	topLay := qt.NewQVBoxLayout(topCard.QWidget)
	topLay.SetContentsMargins(14, 11, 14, 11)
	topLay.SetSpacing(6)
	lblTopHdr := qt.NewQLabel3("En Çok Engellenen Alan Adları")
	lblTopHdr.SetStyleSheet(fmt.Sprintf("font-size: 12px; font-weight: 700; color: %s; border: none; background: transparent;", th.text))
	topLay.AddWidget(lblTopHdr.QWidget)
	txtTop := qt.NewQPlainTextEdit(nil)
	txtTop.SetReadOnly(true)
	txtTop.SetFont(mono)
	txtTop.SetLineWrapMode(qt.QPlainTextEdit__NoWrap)
	txtTop.SetMinimumHeight(130)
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

	grpDoH := qt.NewQGroupBox3("DoH ve DNS Yönlendirme")
	formDoH := qt.NewQFormLayout(grpDoH.QWidget)
	formDoH.SetContentsMargins(14, 16, 14, 14)
	formDoH.SetSpacing(9)

	eDoh := qt.NewQLineEdit(nil)
	eDoh.SetPlaceholderText("https://dns.example.com/dns-query")
	eDoh.SetText(mapStr(cfgInit, "upstream"))

	eBoot := qt.NewQLineEdit(nil)
	eBoot.SetPlaceholderText("192.168.1.1, 1.1.1.1 veya https://1.1.1.1/dns-query")
	eBoot.SetText(mapStr(cfgInit, "bootstrap"))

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

	formDoH.AddRow3("DoH adresi:", eDoh.QWidget)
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
	// Sekme 3: Son Sorgular (Arama + Sadece Engellenenler Filtresi)
	// =========================================================================
	wLog := qt.NewQWidget(nil)
	ll := qt.NewQVBoxLayout(wLog)
	ll.SetContentsMargins(16, 14, 16, 14)
	ll.SetSpacing(8)

	rowFilter := qt.NewQHBoxLayout2()
	rowFilter.SetSpacing(8)
	eLogFilter := qt.NewQLineEdit(nil)
	eLogFilter.SetPlaceholderText("Alan adı veya kaynak ara (örn. google, yerel, tailscale, kural)…")
	cbOnlyBlocked := qt.NewQCheckBox3("Sadece engellenenler")
	lblLogCount := qt.NewQLabel3("")
	lblLogCount.SetStyleSheet(fmt.Sprintf("font-size: 12px; color: %s;", th.muted))
	bRefreshLog := qt.NewQPushButton3("Yenile")
	bClearLog := qt.NewQPushButton3("Temizle")
	rowFilter.AddWidget(eLogFilter.QWidget)
	rowFilter.AddWidget(cbOnlyBlocked.QWidget)
	rowFilter.AddWidget(lblLogCount.QWidget)
	rowFilter.AddWidget(bRefreshLog.QWidget)
	rowFilter.AddWidget(bClearLog.QWidget)
	ll.AddLayout(rowFilter.QLayout)

	txtLog := qt.NewQPlainTextEdit(nil)
	txtLog.SetReadOnly(true)
	txtLog.SetFont(mono)
	txtLog.SetLineWrapMode(qt.QPlainTextEdit__NoWrap)
	ll.AddWidget(txtLog.QWidget)
	tabs.AddTab(wLog, "Son Sorgular")

	// =========================================================================
	// Sekme 4: Kara Liste (Hızlı Ekleme + Tam Düzenleyici)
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

	var cachedLogLines []string
	renderLog := func() {
		q := strings.ToLower(strings.TrimSpace(eLogFilter.Text()))
		onlyBlk := cbOnlyBlocked.IsChecked()
		var filtered []string
		for _, ln := range cachedLogLines {
			if onlyBlk && !strings.Contains(ln, "ENGELLİ") {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(ln), q) {
				continue
			}
			filtered = append(filtered, ln)
		}
		lblLogCount.SetText(fmt.Sprintf("%d / %d kayıt", len(filtered), len(cachedLogLines)))
		if len(filtered) == 0 {
			if len(cachedLogLines) == 0 {
				txtLog.SetPlainText("(henüz sorgu yok)")
			} else {
				txtLog.SetPlainText("(filtreyle eşleşen sorgu yok)")
			}
			return
		}
		txtLog.SetPlainText(strings.Join(filtered, "\n"))
	}

	loadLog := func() {
		r, err := apiGet("/api/querylog")
		if err != nil {
			txtLog.SetPlainText("sorgu günlüğü alınamadı: " + err.Error())
			return
		}
		cachedLogLines = linesOf(r, "lines")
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
		txt := mapStr(s, "status")
		ver := mapStr(s, "version")
		lblSub.SetText("Yerel DoH DNS & Reklam Engelleme · v" + ver)

		switch {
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
		upSec := int64(numVal(s["uptime_sec"]))
		cacheCnt := int64(numVal(s["cache"]))
		blkCnt := int64(numVal(s["blocklist"]))

		vQueries.SetText(fmt.Sprintf("%d", qCnt))
		sQueries.SetText("çalışma süresi: " + formatUptime(upSec))
		vBlocked.SetText(fmt.Sprintf("%d", bCnt))
		ratio := 0.0
		if qCnt > 0 {
			ratio = float64(bCnt) * 100.0 / float64(qCnt)
		}
		vRatio.SetText(fmt.Sprintf("%%%.1f", ratio))
		vRules.SetText(fmt.Sprintf("%d / %d", cacheCnt, blkCnt))
		sBlocked.SetText("reklam ve izleyici")
		sRatio.SetText("engelleme oranı")
		sRules.SetText("önbellek · kara liste")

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

	bOn.OnClicked(doEnable)
	bOff.OnClicked(doDisable)
	bQuickToggle.OnClicked(func() {
		if s, err := apiGet("/api/state"); err == nil && boolFromAny(s["on"]) {
			doDisable()
		} else {
			doEnable()
		}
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
		adapter := cbAdapter.CurrentText()
		if adapter == "(otomatik: ilk etkin adaptör)" {
			adapter = ""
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
	cbOnlyBlocked.OnClicked(renderLog)
	bRefreshLog.OnClicked(loadLog)
	bClearLog.OnClicked(func() {
		_, _ = apiPost("/api/querylog", nil)
		loadLog()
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
`, th.bg, th.card, th.text, th.border, th.muted, th.input, th.accent, th.cardAlt)
}
