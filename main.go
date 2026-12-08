package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"github.com/getlantern/systray"
	"github.com/miekg/dns"
)

type App struct {
	mu      sync.Mutex
	cfg     Config
	doh     *dohClient
	udp     *dns.Server
	tcp     *dns.Server
	running bool
	enabled bool
	lastErr string

	miStatus *systray.MenuItem
	miToggle *systray.MenuItem
}

func NewApp() *App {
	cfg := loadConfig()
	return &App{cfg: cfg, doh: newDoHClient(cfg.Upstream, cfg.Bootstrap)}
}

func (a *App) handle(w dns.ResponseWriter, r *dns.Msg) {
	resp, err := a.doh.exchange(r)
	if err != nil {
		a.mu.Lock()
		a.lastErr = err.Error()
		a.mu.Unlock()
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeServerFailure)
		_ = w.WriteMsg(m)
		return
	}
	resp.Id = r.Id
	_ = w.WriteMsg(resp)
}

func (a *App) startServer() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running {
		return nil
	}
	a.udp = &dns.Server{Addr: a.cfg.Listen, Net: "udp", Handler: dns.HandlerFunc(a.handle)}
	a.tcp = &dns.Server{Addr: a.cfg.Listen, Net: "tcp", Handler: dns.HandlerFunc(a.handle)}
	go func() {
		if err := a.udp.ListenAndServe(); err != nil {
			log.Printf("udp: %v", err)
		}
	}()
	go func() {
		if err := a.tcp.ListenAndServe(); err != nil {
			log.Printf("tcp: %v", err)
		}
	}()
	time.Sleep(300 * time.Millisecond)
	a.running = true
	return nil
}

func (a *App) stopServer() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.udp != nil {
		_ = a.udp.Shutdown()
	}
	if a.tcp != nil {
		_ = a.tcp.Shutdown()
	}
	a.running = false
}

func (a *App) Test() (bool, string) {
	m := new(dns.Msg)
	m.SetQuestion("example.com.", dns.TypeA)
	resp, err := a.doh.exchange(m)
	if err != nil {
		return false, err.Error()
	}
	if len(resp.Answer) == 0 {
		return false, "cevap boş"
	}
	return true, fmt.Sprintf("%d kayıt", len(resp.Answer))
}

func (a *App) Enable() error {
	if a.cfg.Upstream == "" {
		return fmt.Errorf("önce ayarlardan DoH adresi girin")
	}
	if err := a.startServer(); err != nil {
		return err
	}
	if ok, msg := a.Test(); !ok {
		return fmt.Errorf("proxy cevap vermiyor: %s", msg)
	}
	if err := platformEnable(a.cfg); err != nil {
		return err
	}
	a.mu.Lock()
	a.enabled = true
	a.mu.Unlock()
	return nil
}

func (a *App) Disable() error {
	err := platformDisable(a.cfg)
	a.mu.Lock()
	a.enabled = false
	a.mu.Unlock()
	return err
}

func (a *App) statusText() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case !a.running:
		return "KAPALI (proxy durdu)"
	case a.enabled:
		return "AÇIK"
	default:
		return "KAPALI"
	}
}

// ---- tepsi ----

func onReady() {
	app := NewApp()
	systray.SetTitle("dnsguard")
	systray.SetTooltip("DNS reklam engelleme")

	app.miStatus = systray.AddMenuItem("Durum: …", "Güncel durum")
	app.miStatus.Disable()
	app.miToggle = systray.AddMenuItem("Aç", "Engellemeyi aç/kapat")
	systray.AddSeparator()
	miSettings := systray.AddMenuItem("Ayarlar…", "Ayar penceresini aç")
	miTest := systray.AddMenuItem("Test et", "Proxy yanıt veriyor mu")
	miPanel := systray.AddMenuItem("Panel", "AdGuard panelini aç")
	systray.AddSeparator()
	miQuit := systray.AddMenuItem("Çıkış", "Uygulamayı kapat")

	go func() {
		startSettingsServer(app)
	}()

	refresh := func() {
		app.miStatus.SetTitle("Durum: " + app.statusText())
		if app.enabled {
			app.miToggle.SetTitle("Kapat")
		} else {
			app.miToggle.SetTitle("Aç")
		}
	}

	go func() {
		for range time.Tick(3 * time.Second) {
			refresh()
		}
	}()

	if app.cfg.AutoOn {
		if err := app.Enable(); err != nil {
			log.Printf("auto enable: %v", err)
		}
	}

	for {
		select {
		case <-app.miToggle.ClickedCh:
			if app.enabled {
				_ = app.Disable()
			} else {
				_ = app.Enable()
			}
			refresh()
		case <-miSettings.ClickedCh:
			openBrowser(settingsURL)
		case <-miTest.ClickedCh:
			ok, msg := app.Test()
			if ok {
				notify("dnsguard", "Proxy çalışıyor: "+msg)
			} else {
				notify("dnsguard", "Sorun: "+msg)
			}
		case <-miPanel.ClickedCh:
			if app.cfg.Panel != "" {
				openBrowser(app.cfg.Panel)
			}
		case <-miQuit.ClickedCh:
			systray.Quit()
			return
		}
	}
}

func onExit() {
	log.Println("çıkılıyor")
}

// ---- ayar arayüzü ----

const settingsURL = "http://127.0.0.1:5380/"

func startSettingsServer(app *App) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(settingsHTML))
	})
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"status":  app.statusText(),
			"enabled": app.enabled,
			"config":  app.cfg,
			"error":   app.lastErr,
		})
	})
	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST gerekli", http.StatusMethodNotAllowed)
			return
		}
		var in Config
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		wasEnabled := app.enabled
		if wasEnabled {
			_ = app.Disable()
		}
		app.stopServer()
		app.cfg = in
		app.doh = newDoHClient(in.Upstream, in.Bootstrap)
		if err := saveConfig(in); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		var errMsg string
		if wasEnabled {
			if err := app.Enable(); err != nil {
				errMsg = err.Error()
			}
		}
		writeJSON(w, map[string]any{"ok": errMsg == "", "error": errMsg})
	})
	mux.HandleFunc("/api/toggle", func(w http.ResponseWriter, r *http.Request) {
		var err error
		if app.enabled {
			err = app.Disable()
		} else {
			err = app.Enable()
		}
		writeJSON(w, map[string]any{"ok": err == nil, "status": app.statusText(), "error": errString(err)})
	})
	mux.HandleFunc("/api/test", func(w http.ResponseWriter, r *http.Request) {
		ok, msg := app.Test()
		writeJSON(w, map[string]any{"ok": ok, "message": msg})
	})

	if runtime.GOOS == "linux" {
		_ = exec.Command("true").Run()
	}
	log.Printf("ayar arayüzü: %s", settingsURL)
	if err := http.ListenAndServe("127.0.0.1:5380", mux); err != nil {
		log.Printf("ayar sunucusu: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func main() {
	systray.Run(onReady, onExit)
}
