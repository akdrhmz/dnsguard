package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	settingsURL    = "http://127.0.0.1:5380/"
	apiTokenHeader = "X-Dnsguard-Token"
)

func apiTokenPath() string {
	return filepath.Join(configDir(), "api.token")
}

func initAPIToken() string {
	var raw [24]byte
	_, _ = rand.Read(raw[:])
	tok := hex.EncodeToString(raw[:])
	_ = os.MkdirAll(configDir(), 0o700)
	_ = os.WriteFile(apiTokenPath(), []byte(tok+"\n"), 0o600)
	return tok
}

func readAPIToken() string {
	b, err := os.ReadFile(apiTokenPath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// guardLocalAPI: yerel 127.0.0.1:5380 API'sini tarayıcı CSRF/CORS ve DNS-rebinding
// saldırılarına karşı korur (Origin reddi, Host kısıtı ve 0600 oturum belirteci).
func guardLocalAPI(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			http.Error(w, "tarayıcı kaynaklı istek reddedildi", http.StatusForbidden)
			return
		}
		host := strings.ToLower(strings.TrimSpace(r.Host))
		if host != "" && host != "127.0.0.1:5380" && host != "localhost:5380" {
			http.Error(w, "geçersiz Host", http.StatusForbidden)
			return
		}
		if token != "" {
			got := strings.TrimSpace(r.Header.Get(apiTokenHeader))
			if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				http.Error(w, "yetkisiz istek", http.StatusUnauthorized)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func newSettingsMux(app *App) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		app.TriggerAsyncRefresh()
		st := app.StateText()
		running, enabled := app.RuntimeFlags()
		cfg := app.Config()
		netCnt, netAt, netReason := app.NetworkStatus()
		lastNet := ""
		if !netAt.IsZero() {
			lastNet = netAt.Format(time.RFC3339)
		}
		pauseUntil := ""
		if pu := app.PauseUntil(); !pu.IsZero() {
			pauseUntil = pu.Format(time.RFC3339)
		}
		writeJSON(w, map[string]any{
			"version":             Version,
			"status":              st,
			"on":                  app.IsOn(),
			"running":             running,
			"enabled":             enabled,
			"paused":              app.IsPaused(),
			"pause_remaining_sec": app.PauseRemaining(),
			"pause_until":         pauseUntil,
			"proto":               upstreamProto(cfg.Upstream),
			"network_changes":     netCnt,
			"last_network_change": lastNet,
			"last_network_reason": netReason,
			"config":              cfg,
			"autostart":           platformAutostart(),
			"stats":               app.GetStats(),
			"error":               app.LastError(),
			"os":                  runtime.GOOS,
			"blocklist":           app.BlocklistCount(),
			"whitelist":           app.WhitelistCount(),
			"cache":               app.CacheSize(),
			"uptime_sec":          int64(time.Since(app.since).Seconds()),
		})
	})

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST gerekli", http.StatusMethodNotAllowed)
			return
		}
		// Mevcut yapılandırmayı temel al: JSON'da gönderilmeyen alanlar (örn. AutoOn) silinmesin.
		in := app.Config()
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if in.Listen == "" {
			in.Listen = defaultConfig().Listen
		}
		err := app.SetConfig(in)
		writeJSON(w, map[string]any{"ok": err == nil, "error": errString(err)})
	})

	mux.HandleFunc("/api/on", func(w http.ResponseWriter, r *http.Request) {
		err := app.Enable()
		writeJSON(w, map[string]any{"ok": err == nil, "status": app.StateText(), "error": errString(err)})
	})

	mux.HandleFunc("/api/off", func(w http.ResponseWriter, r *http.Request) {
		err := app.Disable()
		writeJSON(w, map[string]any{"ok": err == nil, "status": app.StateText(), "error": errString(err)})
	})

	mux.HandleFunc("/api/toggle", func(w http.ResponseWriter, r *http.Request) {
		var err error
		if app.IsOn() {
			err = app.Disable()
		} else {
			err = app.Enable()
		}
		writeJSON(w, map[string]any{"ok": err == nil, "status": app.StateText(), "error": errString(err)})
	})

	mux.HandleFunc("/api/restart", func(w http.ResponseWriter, r *http.Request) {
		err := app.Restart()
		writeJSON(w, map[string]any{"ok": err == nil, "status": app.StateText(), "error": errString(err)})
	})

	// Geçici duraklatma (5 dk / 15 dk / 1 saat vb.)
	mux.HandleFunc("/api/pause", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST gerekli", http.StatusMethodNotAllowed)
			return
		}
		var in struct {
			Minutes int `json:"minutes"`
			Seconds int `json:"seconds"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		var d time.Duration
		switch {
		case in.Seconds > 0:
			d = time.Duration(in.Seconds) * time.Second
		case in.Minutes > 0:
			d = time.Duration(in.Minutes) * time.Minute
		default:
			d = 5 * time.Minute
		}
		err := app.Pause(d)
		writeJSON(w, map[string]any{
			"ok":                  err == nil,
			"paused":              app.IsPaused(),
			"pause_remaining_sec": app.PauseRemaining(),
			"status":              app.StateText(),
			"error":               errString(err),
		})
	})

	mux.HandleFunc("/api/resume", func(w http.ResponseWriter, r *http.Request) {
		app.Resume()
		writeJSON(w, map[string]any{
			"ok":     true,
			"paused": app.IsPaused(),
			"status": app.StateText(),
		})
	})

	// Ağ / VPN / Tailscale değişimlerinde Split-DNS ve upstream IP önbelleğini elle yenileme.
	mux.HandleFunc("/api/splitdns/refresh", func(w http.ResponseWriter, r *http.Request) {
		app.RefreshSplitDNS("elle yenileme")
		netCnt, _, _ := app.NetworkStatus()
		writeJSON(w, map[string]any{
			"ok":              true,
			"network_changes": netCnt,
			"cache":           app.CacheSize(),
		})
	})

	mux.HandleFunc("/api/autostart", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		err := platformSetAutostart(in.On)
		if err == nil {
			err = app.SetAutoOn(in.On)
		}
		writeJSON(w, map[string]any{"ok": err == nil, "on": platformAutostart(), "auto_on": app.Config().AutoOn, "error": errString(err)})
	})

	mux.HandleFunc("/api/test", func(w http.ResponseWriter, r *http.Request) {
		upOK, upMsg := app.Test()
		blocked, blockMsg := app.ProbeBlocked()
		writeJSON(w, map[string]any{
			"ok":       upOK,
			"message":  upMsg,
			"upstream": map[string]any{"ok": upOK, "message": upMsg},
			"filter":   map[string]any{"ok": blocked, "message": blockMsg},
		})
	})

	mux.HandleFunc("/api/diag", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"lines": app.Diag()})
	})

	// Son sorgular (en yeni başta). POST ile temizlenir.
	mux.HandleFunc("/api/querylog", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			app.ClearQueryLog()
			writeJSON(w, map[string]any{"ok": true})
			return
		}
		ents := app.QueryLog()
		lines := make([]string, 0, len(ents))
		for _, e := range ents {
			lines = append(lines, formatQueryLine(e))
		}
		writeJSON(w, map[string]any{"entries": ents, "lines": lines})
	})

	// Yerel kara liste (kural.txt) okuma/yazma.
	mux.HandleFunc("/api/blocklist", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var in struct {
				Text string `json:"text"`
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			err := app.SaveBlocklist(in.Text)
			writeJSON(w, map[string]any{"ok": err == nil, "count": app.BlocklistCount(), "error": errString(err)})
			return
		}
		writeJSON(w, map[string]any{
			"path":  blocklistPath(),
			"text":  app.BlocklistText(),
			"count": app.BlocklistCount(),
		})
	})

	mux.HandleFunc("/api/cache/clear", func(w http.ResponseWriter, r *http.Request) {
		app.ClearCache()
		writeJSON(w, map[string]any{"ok": true, "cache": app.CacheSize()})
	})

	mux.HandleFunc("/api/blocklist/add", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST gerekli", http.StatusMethodNotAllowed)
			return
		}
		var in struct {
			Domain string `json:"domain"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		cnt, err := app.AddBlockRule(in.Domain)
		writeJSON(w, map[string]any{
			"ok":        err == nil,
			"count":     cnt,
			"whitelist": app.WhitelistCount(),
			"error":     errString(err),
		})
	})

	// Yerel izin listesi (izin.txt) okuma/yazma.
	mux.HandleFunc("/api/whitelist", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var in struct {
				Text string `json:"text"`
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			err := app.SaveWhitelist(in.Text)
			writeJSON(w, map[string]any{"ok": err == nil, "count": app.WhitelistCount(), "error": errString(err)})
			return
		}
		writeJSON(w, map[string]any{
			"path":  whitelistPath(),
			"text":  app.WhitelistText(),
			"count": app.WhitelistCount(),
		})
	})

	mux.HandleFunc("/api/whitelist/add", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST gerekli", http.StatusMethodNotAllowed)
			return
		}
		var in struct {
			Domain string `json:"domain"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		cnt, err := app.AddWhitelistRule(in.Domain)
		writeJSON(w, map[string]any{
			"ok":        err == nil,
			"count":     cnt,
			"blocklist": app.BlocklistCount(),
			"error":     errString(err),
		})
	})

	// Ayar penceresi: DNS'i değiştirilebilecek adaptör listesi.
	mux.HandleFunc("/api/adapters", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"adapters": listAdapters()})
	})

	// Tek sorgu tanısı: --query komutu ve ayar penceresi için.
	mux.HandleFunc("/api/query", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		typ := r.URL.Query().Get("type")
		if typ == "" {
			typ = "A"
		}
		writeJSON(w, app.ExplainQuery(name, typ))
	})

	// Hakkında sekmesi: sürüm güncelleme kontrolü.
	mux.HandleFunc("/api/update/check", func(w http.ResponseWriter, r *http.Request) {
		latest, newer, err := checkUpdate()
		writeJSON(w, map[string]any{
			"ok":      err == nil,
			"current": Version,
			"latest":  latest,
			"newer":   newer,
			"error":   errString(err),
		})
	})

	return mux
}

// startSettingsServer: yerel JSON köprüsü (yalnız 127.0.0.1). Ayar pencereleri
// (Qt) ve CLI komutları çalışan süreçle bu korumalı API üzerinden konuşur.
func startSettingsServer(app *App) {
	tok := initAPIToken()
	handler := guardLocalAPI(tok, newSettingsMux(app))
	go func() {
		if err := http.ListenAndServe("127.0.0.1:5380", handler); err != nil {
			app.setErr("ayar sunucusu: " + err.Error())
		}
	}()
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

// apiAlive: bir dnsguard örneği 5380'de cevap veriyor mu?
func apiAlive() bool {
	req, err := http.NewRequest(http.MethodGet, settingsURL+"api/state", nil)
	if err != nil {
		return false
	}
	if tok := readAPIToken(); tok != "" {
		req.Header.Set(apiTokenHeader, tok)
	}
	c := http.Client{Timeout: 800 * time.Millisecond}
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == 200
}

func apiPost(path string, body any) (map[string]any, error) {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(http.MethodPost, settingsURL+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tok := readAPIToken(); tok != "" {
		req.Header.Set(apiTokenHeader, tok)
	}
	c := http.Client{Timeout: 20 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out, nil
}

func apiGet(path string) (map[string]any, error) {
	req, err := http.NewRequest(http.MethodGet, settingsURL+path, nil)
	if err != nil {
		return nil, err
	}
	if tok := readAPIToken(); tok != "" {
		req.Header.Set(apiTokenHeader, tok)
	}
	c := http.Client{Timeout: 20 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out, nil
}

// startDaemon: tepsi olmadan arka planda çalışan örnek başlatır.
func startDaemon() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := command(exe, "--daemon")
	detach(cmd)
	return cmd.Start()
}
