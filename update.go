package main

// Kendi kendini güncelleme: GitHub releases (private repo) üzerinden.
// Token sırası: GITHUB_TOKEN/DNSGUARD_TOKEN ortam değişkeni, sonra ~/.git-credentials.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const relAPI = "https://api.github.com/repos/akdrhmz/dnsguard/releases/latest"

type release struct {
	Tag    string `json:"tag_name"`
	Name   string `json:"name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"url"` // API varlık adresi (özel depoda browser_download_url 404 verir)
		Size int64  `json:"size"`
	} `json:"assets"`
}

func githubToken() string {
	for _, k := range []string{"DNSGUARD_TOKEN", "GITHUB_TOKEN", "GH_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	home, _ := os.UserHomeDir()
	if os.Geteuid() == 0 {
		// sudo ile çalışırken token kullanıcının evinde durur (/root değil)
		if u := os.Getenv("SUDO_USER"); u != "" {
			home = filepath.Join("/home", u)
		}
	}
	b, err := os.ReadFile(filepath.Join(home, ".git-credentials"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, "github.com") {
			continue
		}
		// https://user:token@github.com
		at := strings.LastIndex(line, "@")
		if at < 0 {
			continue
		}
		cred := strings.TrimPrefix(line[:at], "https://")
		if i := strings.Index(cred, ":"); i >= 0 {
			return cred[i+1:]
		}
	}
	return ""
}

func httpJSON(url, token string, out any) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	c := &http.Client{Timeout: 20 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("github %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func assetName() string {
	if runtime.GOOS == "windows" {
		return "dnsguard.exe"
	}
	return "dnsguard-linux"
}

func fetchRelease() (*release, string, error) {
	tok := githubToken()
	var rel release
	if err := httpJSON(relAPI, tok, &rel); err != nil {
		return nil, tok, err
	}
	return &rel, tok, nil
}

// checkUpdate: en son sürüm etiketi ve bizimki.
func checkUpdate() (latest string, newer bool, err error) {
	rel, _, err := fetchRelease()
	if err != nil {
		return "", false, err
	}
	latest = rel.Tag
	newer = strings.TrimPrefix(rel.Tag, "v") != Version
	return latest, newer, nil
}

// selfUpdate: yeni sürümü indirip çalışan ikilinin yerine koyar (Linux'ta atomik rename).
func selfUpdate() (string, error) {
	rel, tok, err := fetchRelease()
	if err != nil {
		return "", err
	}
	if strings.TrimPrefix(rel.Tag, "v") == Version {
		return "zaten güncel: v" + Version, nil
	}
	want := assetName()
	var url string
	for _, a := range rel.Assets {
		if a.Name == want {
			url = a.URL
			break
		}
	}
	if url == "" {
		return "", fmt.Errorf("%s: %s varlığı yok", rel.Tag, want)
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/octet-stream")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	c := &http.Client{Timeout: 5 * time.Minute}
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("indirme: %s", resp.Status)
	}

	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	tmp := exe + ".yeni"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, 200<<20))
	cerr := f.Close()
	if err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if cerr != nil {
		return "", cerr
	}
	if n < 1<<20 {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("indirilen dosya çok küçük (%d bayt)", n)
	}
	if err := os.Rename(tmp, exe); err != nil {
		// çalışan dosya değiştirilemiyorsa: eski adı kenara al, yenisini koy
		_ = os.Rename(exe, exe+".eski")
		if err2 := os.Rename(tmp, exe); err2 != nil {
			_ = os.Remove(tmp)
			return "", fmt.Errorf("değiştirme: %v / %v", err, err2)
		}
	}
	return fmt.Sprintf("v%s → %s kuruldu (%d bayt); yeniden başlatınca etkin", Version, rel.Tag, n), nil
}
