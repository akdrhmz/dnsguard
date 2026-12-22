package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/getlantern/systray"
)

var (
	curApp   *App
	miSt     *systray.MenuItem
	miTog    *systray.MenuItem
	miPause  *systray.MenuItem
	miResume *systray.MenuItem
	// trayNote: son test/tanı sonucu — menü başlığı ve ipucunda görünür
	trayNote string
)

var (
	colGreen = color.RGBA{38, 166, 91, 255}
	colAmber = color.RGBA{230, 160, 30, 255}
	colGrey  = color.RGBA{150, 150, 150, 255}
)

// inShield: [-1, 1] normalize koordinatlarda kalkan silüeti.
func inShield(nx, ny float64) bool {
	ax := math.Abs(nx)
	if ax > 0.42 || ny > 0.50 {
		return false
	}
	// Üstte hafif kavisli kalkan tacı
	topY := -0.42 - 0.07*(1-(ax/0.42)*(ax/0.42))
	if ny < topY {
		return false
	}
	if ny <= 0.02 {
		halfW := 0.42 - 0.04*(ny+0.49)/0.51
		return ax <= halfW
	}
	// Alt yarıda sivrilen kalkan eğrisi
	t := (ny - 0.02) / 0.48
	halfW := 0.38 * (1 - t*t)
	return ax <= halfW
}

// iconPNG: 4x4 süper-örnekleme ile keskin kenarlı renkli daire + beyaz kalkan PNG'si üretir.
func iconPNG(c color.RGBA, size int) []byte {
	if size < 16 {
		size = 64
	}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	// Kenar kontrastı için hafif koyu çerçeve tonu
	ring := color.RGBA{
		R: uint8(float64(c.R) * 0.80),
		G: uint8(float64(c.G) * 0.80),
		B: uint8(float64(c.B) * 0.80),
		A: 255,
	}
	const samples = 4
	const invSamples = 1.0 / float64(samples)
	const total = float64(samples * samples)
	half := float64(size) / 2.0
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var sr, sg, sb, sa float64
			for sy := 0; sy < samples; sy++ {
				ny := ((float64(y) + (float64(sy)+0.5)*invSamples) - half) / half
				for sx := 0; sx < samples; sx++ {
					nx := ((float64(x) + (float64(sx)+0.5)*invSamples) - half) / half
					r2 := nx*nx + ny*ny
					if r2 > 0.90*0.90 {
						continue
					}
					var col color.RGBA
					switch {
					case inShield(nx, ny):
						col = color.RGBA{255, 255, 255, 255}
					case r2 > 0.83*0.83:
						col = ring
					default:
						col = c
					}
					sr += float64(col.R)
					sg += float64(col.G)
					sb += float64(col.B)
					sa += float64(col.A)
				}
			}
			if sa > 0 {
				img.SetRGBA(x, y, color.RGBA{
					R: uint8(math.Round(sr / (sa / 255.0))),
					G: uint8(math.Round(sg / (sa / 255.0))),
					B: uint8(math.Round(sb / (sa / 255.0))),
					A: uint8(math.Round(sa / total)),
				})
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// wrapPNGAsICO: PNG verisini tek girdili ICO kabına sarar (Windows Vista+ destekler).
func wrapPNGAsICO(pngData []byte) []byte {
	w, h := 64, 64
	if len(pngData) >= 24 && pngData[0] == 0x89 && pngData[1] == 'P' && pngData[2] == 'N' && pngData[3] == 'G' {
		w = int(binary.BigEndian.Uint32(pngData[16:20]))
		h = int(binary.BigEndian.Uint32(pngData[20:24]))
	}
	// ICO standardında 256 px için 0 yazılır.
	bw, bh := byte(w), byte(h)
	if w >= 256 {
		bw = 0
	}
	if h >= 256 {
		bh = 0
	}
	ico := make([]byte, 0, 22+len(pngData))
	ico = append(ico, 0, 0, 1, 0, 1, 0) // ICONDIR: reserved 0, type 1 (icon), count 1
	ico = append(ico, bw, bh, 0, 0)
	ico = binary.LittleEndian.AppendUint16(ico, 1)  // planes
	ico = binary.LittleEndian.AppendUint16(ico, 32) // bitCount
	ico = binary.LittleEndian.AppendUint32(ico, uint32(len(pngData)))
	ico = binary.LittleEndian.AppendUint32(ico, 22) // veri ofseti: ICONDIR(6) + ICONDIRENTRY(16)
	return append(ico, pngData...)
}

// iconBytes: sistem tepsisi simgesi (Linux PNG, Windows ICO).
func iconBytes(c color.RGBA) []byte {
	return platformIcon(iconPNG(c, 64))
}

func main() {
	arg := ""
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}
	// CLI komutları cmd/PowerShell'den çağrılınca çıktı görünsün (Windows GUI derlemesi).
	// Tepsi/daemon modunda konsola bağlanılmaz: pencere açılmaz.
	if arg != "" && arg != "--daemon" && arg != "--serve" {
		attachConsole()
	}
	switch arg {
	case "--version", "-v":
		fmt.Println("dnsguard " + Version)
	case "--notify-test":
		notify("dnsguard", "bildirim testi: bu bir masaüstü bildirimi")
		fmt.Println("bildirim gönderildi (notify-send/kdialog/zenity)")
	case "--update":
		runUpdate()
	case "--check-update":
		runCheckUpdate()
	case "--status":
		printStatus()
	case "--diag":
		printDiag()
	case "--on":
		runOn()
	case "--off":
		runOff()
	case "--toggle":
		runToggle()
	case "--pause":
		runPause(os.Args[2:])
	case "--resume":
		runResume()
	case "--settings", "--panel":
		runSettings("")
	case "--about":
		runSettings("about")
	case "--settings-ui":
		tab := ""
		for _, a := range os.Args[2:] {
			if strings.HasPrefix(a, "--tab=") {
				tab = strings.TrimPrefix(a, "--tab=")
			}
		}
		runSettingsWindow(tab)
	case "--query":
		runQuery(os.Args[2:])
	case "--daemon", "--serve":
		if release, err := acquireLock(); err != nil {
			fmt.Println(err)
			return
		} else {
			defer release()
		}
		runDaemon()
	default:
		if release, err := acquireLock(); err != nil {
			fmt.Println(err)
			return
		} else {
			defer release()
		}
		runTray()
	}
}

func waitAPI(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if apiAlive() {
			return true
		}
		time.Sleep(300 * time.Millisecond)
	}
	return apiAlive()
}

func printStatus() {
	if apiAlive() {
		if st, err := apiGet("/api/state"); err == nil {
			fmt.Printf("proxy: %s | engelleme: %s | upstream: %s | sürüm: %s\n",
				pf(mapStr(st, "status")), boolStr(st["on"], "açık", "kapalı"),
				mapStr(mapObj(st, "config"), "upstream"), mapStr(st, "version"))
			return
		}
	}
	app := NewApp()
	en, _ := platformEnabled(app.Config())
	fmt.Printf("proxy: kapalı | engelleme: %s (yönlendirme) | upstream: %s | sürüm: %s\n",
		boolStr(en, "açık", "kapalı"), pf(app.Config().Upstream), Version)
}

func printDiag() {
	if apiAlive() {
		if st, err := apiGet("/api/diag"); err == nil {
			if lines, ok := st["lines"].([]any); ok {
				for _, l := range lines {
					fmt.Println(l)
				}
				return
			}
		}
	}
	for _, l := range NewApp().Diag() {
		fmt.Println(l)
	}
}

func runOn() {
	if !apiAlive() {
		_ = startDaemon()
		if !waitAPI(10 * time.Second) {
			fmt.Println("arka plan başlatılamadı")
			return
		}
	}
	if st, err := apiPost("/api/on", nil); err == nil {
		if e := mapStr(st, "error"); e != "" {
			fmt.Println("başarısız:", e)
			return
		}
		fmt.Println("açık —", mapStr(st, "status"))
		return
	}
	fmt.Println("API'ye ulaşılamadı")
}

func runOff() {
	if apiAlive() {
		if st, err := apiPost("/api/off", nil); err == nil {
			if e := mapStr(st, "error"); e != "" {
				fmt.Println("kısmi:", e)
			}
			fmt.Println("kapalı")
			return
		}
	}
	_ = platformDisable(loadConfig())
	fmt.Println("kapalı")
}

func runToggle() {
	if !apiAlive() {
		runOn()
		return
	}
	if st, err := apiGet("/api/state"); err == nil {
		if on, _ := st["on"].(bool); on {
			runOff()
		} else {
			runOn()
		}
	}
}

func runPause(args []string) {
	mins := 5
	if len(args) > 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(args[0])); err == nil && n > 0 {
			mins = n
		}
	}
	if !apiAlive() {
		fmt.Println("dnsguard çalışmıyor")
		return
	}
	st, err := apiPost("/api/pause", map[string]any{"minutes": mins})
	if err != nil {
		fmt.Println("duraklatılamadı:", err)
		return
	}
	if e := mapStr(st, "error"); e != "" {
		fmt.Println("duraklatılamadı:", e)
		return
	}
	fmt.Printf("duraklatıldı (%d dk) — %s\n", mins, mapStr(st, "status"))
}

func runResume() {
	if !apiAlive() {
		fmt.Println("dnsguard çalışmıyor")
		return
	}
	st, err := apiPost("/api/resume", nil)
	if err != nil {
		fmt.Println("devam edilemedi:", err)
		return
	}
	fmt.Println("devam ediyor —", mapStr(st, "status"))
}

func runSettings(initialTab string) {
	if !apiAlive() {
		_ = startDaemon()
		if !waitAPI(10 * time.Second) {
			fmt.Println("ayar penceresi açılamadı: dnsguard çalışmıyor")
			return
		}
	}
	spawnSettingsUI(initialTab)
}

// spawnSettingsUI: native ayar penceresini (Qt6) ayrı süreçte açar.
func spawnSettingsUI(initialTab string) {
	exe, err := os.Executable()
	if err != nil {
		fmt.Println("ayar penceresi açılamadı:", err)
		return
	}
	args := []string{"--settings-ui"}
	if initialTab != "" {
		args = append(args, "--tab="+initialTab)
	}
	cmd := command(exe, args...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		fmt.Println("ayar penceresi açılamadı:", err)
		return
	}
	// çocuk süreci bekle: aksi hâlde her açılışta zombi süreç birikir
	go func() { _ = cmd.Wait() }()
}

// runQuery: dnsguard --query example.com [A|AAAA|TXT] — çalışan örneğe sorar.
func runQuery(args []string) {
	if len(args) == 0 {
		fmt.Println("kullanım: dnsguard --query <alan.adı> [A|AAAA|TXT]")
		return
	}
	name := args[0]
	typ := "A"
	if len(args) > 1 {
		typ = strings.ToUpper(args[1])
	}
	if !apiAlive() {
		// çalışan örnek yok: doğrudan bu süreçte bak (upstream + yerel kural)
		res := NewApp().ExplainQuery(name, typ)
		printQueryResult(res)
		return
	}
	st, err := apiGet("/api/query?name=" + url.QueryEscape(name) + "&type=" + url.QueryEscape(typ))
	if err != nil {
		fmt.Println("sorgu hatası:", err)
		return
	}
	printQueryResult(ExplainQueryResult{
		Name:      mapStr(st, "name"),
		Type:      mapStr(st, "type"),
		Source:    mapStr(st, "source"),
		Blocked:   asBool(st["blocked"]),
		Rcode:     mapStr(st, "rcode"),
		Ms:        int64(numVal(st["ms"])),
		Error:     mapStr(st, "error"),
		Addresses: strList(st["addresses"]),
	})
}

func printQueryResult(r ExplainQueryResult) {
	fmt.Printf("sorgu : %s (%s)\n", r.Name, r.Type)
	switch r.Source {
	case "kural":
		fmt.Println("kaynak: yerel kara liste (kural.txt) → ENGELLİ")
	default:
		fmt.Printf("kaynak: %s", r.Source)
		if r.Source == "doh" || r.Source == "dot" {
			fmt.Printf(" (%d ms)", r.Ms)
		}
		fmt.Println()
	}
	if r.Error != "" {
		fmt.Println("hata  :", r.Error)
	}
	if r.Rcode != "" {
		fmt.Println("yanıt :", r.Rcode)
	}
	if len(r.Addresses) > 0 {
		fmt.Println("kayıt :", strings.Join(r.Addresses, ", "))
	}
	if r.Blocked {
		fmt.Println("sonuç : ENGELLİ (0.0.0.0 / ::)")
	}
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func numVal(v any) float64 {
	f, _ := v.(float64)
	return f
}

func strList(v any) []string {
	arr, _ := v.([]any)
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func runDaemon() {
	app := NewApp()
	curApp = app
	if err := app.startServer(); err != nil {
		fmt.Println("proxy:", err)
	}
	startSettingsServer(app)
	go app.watchdog()
	go app.networkWatcher()
	if app.Config().AutoOn && !app.IsOn() {
		go app.AutoEnable()
	}
	select {}
}

// ---- tepsi ----

func refreshTray(app *App) {
	st := app.refresh()
	paused := app.IsPaused()
	c := colGrey
	switch {
	case paused:
		c = colAmber
	case st == "AÇIK":
		c = colGreen
	case strings.Contains(st, "sorunlu"):
		c = colAmber
	}
	if miSt != nil {
		miSt.SetTitle("Durum: " + st)
	}
	if miTog != nil {
		if app.IsOn() {
			miTog.SetTitle("Kapat")
		} else {
			miTog.SetTitle("Aç")
		}
	}
	if miPause != nil {
		if app.IsOn() {
			miPause.Enable()
		} else {
			miPause.Disable()
		}
	}
	if miResume != nil {
		if paused {
			miResume.SetTitle("Duraklatmayı bitir (" + formatCountdown(app.PauseRemaining()) + ")")
			miResume.Show()
		} else {
			miResume.Hide()
		}
	}
	systray.SetIcon(iconBytes(c))
	s := app.GetStats()
	tip := fmt.Sprintf("Reklam engelleme: %s · %d sorgu / %d engel", st, s.Queries, s.Blocked)
	if s.HourQueries > 0 {
		hPct := float64(s.HourBlocked) * 100 / float64(s.HourQueries)
		dPct := 0.0
		if s.DayQueries > 0 {
			dPct = float64(s.DayBlocked) * 100 / float64(s.DayQueries)
		}
		tip += fmt.Sprintf("\nSon 1sa: %%%.1f (%d/%d) · 24sa: %%%.1f", hPct, s.HourBlocked, s.HourQueries, dPct)
	}
	if trayNote != "" {
		tip += "\n" + trayNote
	}
	systray.SetTooltip(tip)
}

func runTray() {
	cleanupOldUpdateFiles()
	platformEnsureDesktopIcon()
	systray.Run(func() {
		app := NewApp()
		curApp = app

		systray.SetTitle("")
		systray.SetIcon(iconBytes(colGrey))
		systray.SetTooltip("dnsguard — DNS reklam engelleme")

		startSettingsServer(app)

		miSt = systray.AddMenuItem("Durum: …", "Güncel durum")
		miSt.Disable()
		miTog = systray.AddMenuItem("Aç", "Engellemeyi aç/kapat")
		miResume = systray.AddMenuItem("Duraklatmayı bitir", "Korumaya hemen dön")
		miResume.Hide()
		miPause = systray.AddMenuItem("Geçici duraklat", "Korumayı belirli süre duraklat")
		miPause5 := miPause.AddSubMenuItem("5 dakika duraklat", "5 dk sonra otomatik devam et")
		miPause15 := miPause.AddSubMenuItem("15 dakika duraklat", "15 dk sonra otomatik devam et")
		miPause60 := miPause.AddSubMenuItem("1 saat duraklat", "1 saat sonra otomatik devam et")
		miTest := systray.AddMenuItem("Test et", "Proxy ve filtre çalışıyor mu")
		miClearCache := systray.AddMenuItem("Önbelleği temizle", "Yerel DNS önbelleğini boşalt")
		miRefreshSplit := systray.AddMenuItem("Split-DNS / ağı yenile", "VPN ve Tailscale geçişi sonrası önbelleği tazele")
		miRestart := systray.AddMenuItem("Yeniden başlat", "Proxy'i ve yönlendirmeyi tazele")
		systray.AddSeparator()
		miPanel := systray.AddMenuItem("AdGuard paneli", "AdGuard panelini aç")
		miSettings := systray.AddMenuItem("Ayarlar…", "Ayar penceresini aç")
		miDiag := systray.AddMenuItem("Tanı bilgisi", "Durum özeti")
		miAbout := systray.AddMenuItem("Hakkında — v"+Version, "Sürüm, kaynak ve iletişim")
		miUpd := systray.AddMenuItem("Güncelle", "Yeni sürümü indir ve kur")
		miUpd.Hide()
		systray.AddSeparator()
		miQuit := systray.AddMenuItem("Çıkış (korumayı kapatıp çık)", "DNS yönlendirmesini kapatıp uygulamadan çık")

		go app.watchdog()
		go app.networkWatcher()

		// Otomatik güncelleme: açılıştan 90 sn sonra, sonra günde bir kez kontrol.
		// Yeni sürüm varsa sessizce indirilir, kurulur ve uygulama kendini yeniler.
		go func() {
			time.Sleep(90 * time.Second)
			for {
				if latest, newer, err := checkUpdate(); err == nil && newer {
					miUpd.SetTitle("Güncelle — " + latest)
					miUpd.Show()
					trayNote = "yeni sürüm " + latest + " indiriliyor…"
					refreshTray(app)
					out, err := selfUpdate()
					if err != nil {
						notify("dnsguard güncelleme", "otomatik güncelleme başarısız: "+err.Error())
					} else {
						trayNote = out + " · yeniden başlatılıyor"
						notify("dnsguard güncelleme", out+" — yeniden başlatılıyor")
						refreshTray(app)
						time.Sleep(1200 * time.Millisecond)
						restartAfterUpdate()
						return
					}
				}
				time.Sleep(24 * time.Hour)
			}
		}()

		if app.Config().AutoOn {
			go func() {
				time.Sleep(800 * time.Millisecond)
				if !app.IsOn() {
					app.AutoEnable()
				}
				refreshTray(app)
			}()
		}

		go func() {
			for range time.Tick(5 * time.Second) {
				refreshTray(app)
			}
		}()
		refreshTray(app)

		for {
			select {
			case <-miTog.ClickedCh:
				if app.IsOn() {
					_ = app.Disable()
				} else {
					_ = app.Enable()
				}
				refreshTray(app)
			case <-miPause5.ClickedCh:
				if err := app.Pause(5 * time.Minute); err != nil {
					notify("dnsguard", err.Error())
				} else {
					trayNote = "5 dk duraklatıldı"
					notify("dnsguard", "Koruma 5 dakika duraklatıldı")
				}
				refreshTray(app)
			case <-miPause15.ClickedCh:
				if err := app.Pause(15 * time.Minute); err != nil {
					notify("dnsguard", err.Error())
				} else {
					trayNote = "15 dk duraklatıldı"
					notify("dnsguard", "Koruma 15 dakika duraklatıldı")
				}
				refreshTray(app)
			case <-miPause60.ClickedCh:
				if err := app.Pause(time.Hour); err != nil {
					notify("dnsguard", err.Error())
				} else {
					trayNote = "1 saat duraklatıldı"
					notify("dnsguard", "Koruma 1 saat duraklatıldı")
				}
				refreshTray(app)
			case <-miResume.ClickedCh:
				app.Resume()
				trayNote = "Koruma yeniden etkin"
				notify("dnsguard", "Duraklatma bitti — koruma yeniden etkin")
				refreshTray(app)
			case <-miRefreshSplit.ClickedCh:
				go func() {
					app.RefreshSplitDNS("tepsi menüsü")
					trayNote = "Split-DNS ve önbellek yenilendi"
					notify("dnsguard", "Split-DNS ve upstream IP önbelleği yenilendi")
					refreshTray(app)
				}()
			case <-miTest.ClickedCh:
				go func() {
					miSt.SetTitle("Durum: test ediliyor…")
					upOK, upMsg := app.Test()
					blocked, blockMsg := app.ProbeBlocked()
					trayNote = fmt.Sprintf("upstream: %s (%s) · filtre: %s (%s)",
						boolStr(upOK, "ok", "sorun"), upMsg, boolStr(blocked, "engelli", "yok"), blockMsg)
					notify("dnsguard", trayNote)
					refreshTray(app)
				}()
			case <-miClearCache.ClickedCh:
				app.ClearCache()
				trayNote = "DNS önbelleği temizlendi"
				notify("dnsguard", "DNS önbelleği temizlendi")
				refreshTray(app)
			case <-miRestart.ClickedCh:
				go func() {
					miSt.SetTitle("Durum: yeniden başlatılıyor…")
					if err := app.Restart(); err != nil {
						notify("dnsguard", "yeniden başlatma: "+err.Error())
					} else {
						notify("dnsguard", "yeniden başlatıldı · "+app.StateText())
					}
					refreshTray(app)
				}()
			case <-miPanel.ClickedCh:
				if p := app.Config().Panel; p != "" {
					openBrowser(p)
				}
			case <-miSettings.ClickedCh:
				spawnSettingsUI("")
			case <-miDiag.ClickedCh:
				go func() {
					miSt.SetTitle("Durum: tanı alınıyor…")
					st := strings.Join(app.Diag(), "\n")
					trayNote = strings.ReplaceAll(strings.SplitN(st, "\n", 3)[0], "sürüm         : ", "v")
					notify("dnsguard tanı", st[:min(len(st), 300)])
					refreshTray(app)
				}()
			case <-miAbout.ClickedCh:
				spawnSettingsUI("about")
			case <-miUpd.ClickedCh:
				go func() {
					miSt.SetTitle("Durum: güncelleniyor…")
					out, err := selfUpdate()
					if err != nil {
						notify("dnsguard güncelleme", err.Error())
					} else {
						miUpd.Hide()
						trayNote = out
						notify("dnsguard güncelleme", out+" — yeniden başlatılıyor")
						refreshTray(app)
						time.Sleep(1200 * time.Millisecond)
						restartAfterUpdate()
						return
					}
					refreshTray(app)
				}()
			case <-miQuit.ClickedCh:
				// Proxy bu süreçte çalıştığı için çıkmadan önce DNS yönlendirmesini
				// temizle (aksi halde Windows/Linux bağlantısız kalır).
				if app.IsOn() {
					_ = app.Disable()
				}
				systray.Quit()
				return
			}
		}
	}, func() {})
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---- JSON yardımcıları ----

func mapStr(m map[string]any, k string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[k].(string); ok {
		return v
	}
	return ""
}

func mapObj(m map[string]any, k string) map[string]any {
	if m == nil {
		return nil
	}
	if v, ok := m[k].(map[string]any); ok {
		return v
	}
	return nil
}

func boolStr(v any, t, f string) string {
	if b, ok := v.(bool); ok && b {
		return t
	}
	return f
}

// ---- güncelleme ----

func runCheckUpdate() {
	latest, newer, err := checkUpdate()
	if err != nil {
		fmt.Println("kontrol edilemedi:", err)
		return
	}
	if newer {
		fmt.Printf("yeni sürüm var: %s (kurulu: v%s) — güncellemek için: dnsguard --update\n", latest, Version)
		return
	}
	fmt.Printf("güncel: v%s (en son: %s)\n", Version, latest)
}

func runUpdate() {
	msg, err := selfUpdate()
	if err != nil {
		fmt.Println("güncelleme hatası:", err)
		os.Exit(1)
	}
	fmt.Println(msg)
	if strings.Contains(msg, "kuruldu") {
		// çalışan kopya eski ikiliyi kullanmaya devam eder: yeniden başlat.
		// root (sudo) ile çalıştıysa kullanıcı servisini runuser ile tazele.
		restarted := false
		if os.Geteuid() == 0 {
			if u := os.Getenv("SUDO_USER"); u != "" {
				if err := exec.Command("runuser", "-u", u, "--", "systemctl", "--user", "restart", "dnsguard").Run(); err == nil {
					restarted = true
				}
			}
		}
		if !restarted {
			for _, unit := range []string{"dnsguard", "app-dnsguard@autostart.service"} {
				if err := exec.Command("systemctl", "--user", "restart", unit).Run(); err == nil {
					restarted = true
					break
				}
			}
		}
		if restarted {
			fmt.Println("servis yeniden başlatıldı")
		} else {
			fmt.Println("not: çalışan örneği elle yeniden başlatın")
		}
	}
}
