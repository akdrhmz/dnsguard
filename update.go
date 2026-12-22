package main

// Kendi kendini güncelleme: GitHub releases (private repo) üzerinden.
// Token sırası: GITHUB_TOKEN/DNSGUARD_TOKEN ortam değişkeni, sonra ~/.git-credentials.

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/getlantern/systray"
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
		return "dnsguard-windows-amd64.zip"
	}
	return "dnsguard-linux-amd64"
}

func fetchRelease() (*release, string, error) {
	tok := githubToken()
	var rel release
	if err := httpJSON(relAPI, tok, &rel); err != nil {
		return nil, tok, err
	}
	return &rel, tok, nil
}

// parseSemver: "v0.5.1" veya "0.5.1-rc1+meta" biçimindeki sürümü ayrıştırır.
func parseSemver(v string) (nums [3]int, pre string, ok bool) {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" {
		return nums, "", false
	}
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '-'); i >= 0 {
		pre = s[i+1:]
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return nums, "", false
	}
	for idx, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nums, "", false
		}
		nums[idx] = n
	}
	return nums, pre, true
}

// isNewerVersion: candidate sürümü current sürümünden gerçekten daha büyükse true döner.
// Eski yayınlar (ör. kurulu 0.5.0 iken GitHub'da v0.4.1) hiçbir zaman güncelleme sayılmaz.
func isNewerVersion(candidate, current string) bool {
	cNums, cPre, cOK := parseSemver(candidate)
	curNums, curPre, curOK := parseSemver(current)
	if !cOK || !curOK {
		return false
	}
	for i := 0; i < 3; i++ {
		if cNums[i] != curNums[i] {
			return cNums[i] > curNums[i]
		}
	}
	// Aynı major.minor.patch: kararlı sürüm (pre == "") ön-sürümden büyüktür.
	if cPre == "" && curPre != "" {
		return true
	}
	if cPre != "" && curPre == "" {
		return false
	}
	return cPre > curPre
}

// checkUpdate: en son sürüm etiketi ve gerçekten kurulu sürümden yeni mi.
func checkUpdate() (latest string, newer bool, err error) {
	rel, _, err := fetchRelease()
	if err != nil {
		return "", false, err
	}
	latest = rel.Tag
	newer = isNewerVersion(rel.Tag, Version)
	return latest, newer, nil
}

// parseSHA256Sums: "SHA256SUMS" metninden ilgili dosyanın beklenen 64 haneli hex özetini bulur.
func parseSHA256Sums(text, targetName string) string {
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[1], "*")
		if len(sum) == 64 && filepath.Base(name) == targetName {
			return sum
		}
	}
	return ""
}

func verifyFileSHA256(path, expectedHex string) error {
	if expectedHex == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, expectedHex) {
		return fmt.Errorf("SHA256 doğrulaması başarısız (beklenen %.12s…, gelen %.12s…)", expectedHex, got)
	}
	return nil
}

func fetchExpectedSHA256(rel *release, tok, asset string) string {
	var sumURL string
	for _, a := range rel.Assets {
		if a.Name == "SHA256SUMS" {
			sumURL = a.URL
			break
		}
	}
	if sumURL == "" {
		return ""
	}
	req, err := http.NewRequest(http.MethodGet, sumURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Accept", "application/octet-stream")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	c := &http.Client{Timeout: 20 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return ""
	}
	return parseSHA256Sums(string(body), asset)
}

// selfUpdate: yeni sürümü indirip SHA256 doğruladıktan sonra çalışan ikilinin yerine koyar.
func selfUpdate() (string, error) {
	rel, tok, err := fetchRelease()
	if err != nil {
		return "", err
	}
	if !isNewerVersion(rel.Tag, Version) {
		return fmt.Sprintf("zaten güncel: v%s (en son yayın: %s)", Version, rel.Tag), nil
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
	expectedSHA := fetchExpectedSHA256(rel, tok, want)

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

	if runtime.GOOS == "windows" {
		// Windows: sürüm bir zip (dnsguard.exe + Qt6 DLL'leri + platform eklentileri).
		zipPath := filepath.Join(filepath.Dir(exe), "dnsguard-guncelle.zip")
		f, err := os.OpenFile(zipPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return "", err
		}
		n, err := io.Copy(f, io.LimitReader(resp.Body, 200<<20))
		cerr := f.Close()
		if err != nil {
			_ = os.Remove(zipPath)
			return "", err
		}
		if cerr != nil {
			return "", cerr
		}
		if n < 1<<20 {
			_ = os.Remove(zipPath)
			return "", fmt.Errorf("indirilen dosya çok küçük (%d bayt)", n)
		}
		if err := verifyFileSHA256(zipPath, expectedSHA); err != nil {
			_ = os.Remove(zipPath)
			return "", err
		}
		files, err := installZipUpdate(zipPath, filepath.Dir(exe))
		_ = os.Remove(zipPath)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("v%s → %s kuruldu (%d dosya); yeniden başlatılıyor", Version, rel.Tag, files), nil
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
	if err := verifyFileSHA256(tmp, expectedSHA); err != nil {
		_ = os.Remove(tmp)
		return "", err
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

// installZipUpdate: zip'i çıkarır ve hedef dizindeki dosyaların yerine koyar.
// Çalışan exe/DLL'ler Windows'ta değiştirilemez ama yeniden adlandırılabilir:
// önce hedef ".eski" yapılır, sonra yeni dosya yerine taşınır.
func installZipUpdate(zipPath, dir string) (int, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, fmt.Errorf("zip açılamadı: %w", err)
	}
	defer zr.Close()
	stage, err := os.MkdirTemp(dir, ".guncelle-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(stage)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rel := filepath.Clean(filepath.FromSlash(f.Name))
		if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		out := filepath.Join(stage, rel)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return 0, err
		}
		rc, err := f.Open()
		if err != nil {
			return 0, err
		}
		w, err := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			_ = rc.Close()
			return 0, err
		}
		_, cpErr := io.Copy(w, rc)
		_ = rc.Close()
		cErr := w.Close()
		if cpErr != nil {
			return 0, cpErr
		}
		if cErr != nil {
			return 0, cErr
		}
	}
	count := 0
	err = filepath.Walk(stage, func(p string, info os.FileInfo, werr error) error {
		if werr != nil {
			return werr
		}
		if info.IsDir() {
			return nil
		}
		r, _ := filepath.Rel(stage, p)
		dst := filepath.Join(dir, r)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		_ = os.Remove(dst + ".eski")
		if _, err := os.Stat(dst); err == nil {
			if err := os.Rename(dst, dst+".eski"); err != nil {
				return fmt.Errorf("%s değiştirilemedi: %w", r, err)
			}
		}
		if err := os.Rename(p, dst); err != nil {
			return fmt.Errorf("%s taşınamadı: %w", r, err)
		}
		count++
		return nil
	})
	return count, err
}

// cleanupOldUpdateFilesIn: güncelleme sonrası Windows/Linux'ta kalan "*.eski" artıklarını temizler.
func cleanupOldUpdateFilesIn(dir string) {
	if dir == "" {
		return
	}
	for _, sub := range []string{"", "platforms", "styles"} {
		target := dir
		if sub != "" {
			target = filepath.Join(dir, sub)
		}
		entries, err := os.ReadDir(target)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".eski") {
				_ = os.Remove(filepath.Join(target, e.Name()))
			}
		}
	}
}

func cleanupOldUpdateFiles() {
	if exe, err := os.Executable(); err == nil {
		cleanupOldUpdateFilesIn(filepath.Dir(exe))
	}
}

// restartAfterUpdate: güncelleme sonrası yeni ikiliyi devreye alır.
//   - Windows: Görev Zamanlayıcı görevi yeniden başlatılır (yeni süreç görev altında
//     açılır; görev çocuk süreçleri kendi kapanınca sonlanır, bu yüzden bu yol şart).
//   - Linux: systemd kullanıcı servisi varsa devir systemd'ye bırakılır; yoksa yeni
//     süreç başlatılıp bu kopya kapatılır.
func restartAfterUpdate() {
	if platformHandoverRestart() {
		go func() { time.Sleep(1200 * time.Millisecond); systray.Quit(); os.Exit(0) }()
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := command(exe)
	cmd.Env = append(os.Environ(), "DNSGUARD_RESTART=1")
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return
	}
	go func() {
		time.Sleep(400 * time.Millisecond)
		systray.Quit()
		os.Exit(0)
	}()
}
