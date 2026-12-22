package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/getlantern/systray"
)

var (
	curApp *App
	miSt   *systray.MenuItem
	miTog  *systray.MenuItem
	// trayNote: son test/tanı sonucu — menü başlığı ve ipucunda görünür
	trayNote string
)

var (
	colGreen = color.RGBA{38, 166, 91, 255}
	colAmber = color.RGBA{230, 160, 30, 255}
	colGrey  = color.RGBA{150, 150, 150, 255}
)

// iconBytes: Python sürümündeki simge — renkli daire içinde beyaz kalkan.
func iconBytes(c color.RGBA) []byte {
	const s = 64
	img := image.NewRGBA(image.Rect(0, 0, s, s))
	// daire
	cx, cy, r := 32.0, 32.0, 28.0
	for y := 0; y < s; y++ {
		for x := 0; x < s; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			if dx*dx+dy*dy <= r*r {
				img.Set(x, y, c)
			}
		}
	}
	white := color.RGBA{255, 255, 255, 255}
	// kalkan gövdesi (27,26)-(37,44)
	for y := 26; y <= 44; y++ {
		for x := 27; x <= 37; x++ {
			img.Set(x, y, white)
		}
	}
	// kalkan başı (24,18)-(40,34) dairesi
	hx, hy, hr := 32.0, 26.0, 8.0
	for y := 18; y <= 34; y++ {
		for x := 24; x <= 40; x++ {
			dx, dy := float64(x)-hx, float64(y)-hy
			if dx*dx+dy*dy <= hr*hr {
				img.Set(x, y, white)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return platformIcon(buf.Bytes())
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
	case "--settings", "--panel":
		runSettings()
	case "--settings-ui":
		runSettingsWindow()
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

func runSettings() {
	if !apiAlive() {
		_ = startDaemon()
		if !waitAPI(10 * time.Second) {
			fmt.Println("ayar penceresi açılamadı: dnsguard çalışmıyor")
			return
		}
	}
	spawnSettingsUI()
}

// spawnSettingsUI: native ayar penceresini (Linux Qt / Windows Win32) ayrı süreçte açar.
func spawnSettingsUI() {
	exe, err := os.Executable()
	if err != nil {
		fmt.Println("ayar penceresi açılamadı:", err)
		return
	}
	cmd := command(exe, "--settings-ui")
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
		if r.Source == "doh" {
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
	if app.Config().AutoOn && !app.IsOn() {
		go app.AutoEnable()
	}
	select {}
}

// ---- tepsi ----

func refreshTray(app *App) {
	st := app.refresh()
	c := colGrey
	switch {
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
	systray.SetIcon(iconBytes(c))
	s := app.GetStats()
	tip := fmt.Sprintf("Reklam engelleme: %s · %d sorgu / %d engel", st, s.Queries, s.Blocked)
	if trayNote != "" {
		tip += "\n" + trayNote
	}
	systray.SetTooltip(tip)
}

func runTray() {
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
		miTest := systray.AddMenuItem("Test et", "Proxy ve filtre çalışıyor mu")
		miClearCache := systray.AddMenuItem("Önbelleği temizle", "Yerel DNS önbelleğini boşalt")
		miRestart := systray.AddMenuItem("Yeniden başlat", "Proxy'i ve yönlendirmeyi tazele")
		systray.AddSeparator()
		miPanel := systray.AddMenuItem("AdGuard paneli", "AdGuard panelini aç")
		miSettings := systray.AddMenuItem("Ayarlar…", "Ayar penceresini aç")
		miDiag := systray.AddMenuItem("Tanı bilgisi", "Durum özeti")
		miAbout := systray.AddMenuItem("Hakkında — v"+Version, "Sürüm, kaynak ve iletişim")
		miUpd := systray.AddMenuItem("Güncelle", "Yeni sürümü indir ve kur")
		miUpd.Hide()
		systray.AddSeparator()
		miQuit := systray.AddMenuItem("Çıkış (engelleme açık kalır)", "Uygulamayı kapat")

		go app.watchdog()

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
				spawnSettingsUI()
			case <-miDiag.ClickedCh:
				go func() {
					miSt.SetTitle("Durum: tanı alınıyor…")
					st := strings.Join(app.Diag(), "\n")
					trayNote = strings.ReplaceAll(strings.SplitN(st, "\n", 3)[0], "sürüm         : ", "v")
					notify("dnsguard tanı", st[:min(len(st), 300)])
					refreshTray(app)
				}()
			case <-miAbout.ClickedCh:
				openBrowser("https://github.com/akdrhmz/dnsguard")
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
