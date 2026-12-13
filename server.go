package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"
)

const settingsURL = "http://127.0.0.1:5380/"

func startSettingsServer(app *App) {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(strings.ReplaceAll(settingsHTML, "{{VER}}", Version)))
	})

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		st := app.refresh()
		writeJSON(w, map[string]any{
			"version":   Version,
			"status":    st,
			"on":        app.IsOn(),
			"running":   app.running,
			"enabled":   app.enabled,
			"config":    app.Config(),
			"autostart": platformAutostart(),
			"stats":     app.GetStats(),
			"error":     app.LastError(),
			"os":        runtime.GOOS,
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
			"ok":      upOK,
			"message": upMsg,
			"upstream": map[string]any{"ok": upOK, "message": upMsg},
			"filter":   map[string]any{"ok": blocked, "message": blockMsg},
		})
	})

	mux.HandleFunc("/api/diag", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"lines": app.Diag()})
	})

	go func() {
		if err := http.ListenAndServe("127.0.0.1:5380", mux); err != nil {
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
	c := http.Client{Timeout: 800 * time.Millisecond}
	resp, err := c.Get(settingsURL + "api/state")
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
	c := http.Client{Timeout: 20 * time.Second}
	resp, err := c.Get(settingsURL + path)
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
