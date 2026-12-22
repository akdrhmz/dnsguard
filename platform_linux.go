//go:build linux

package main

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func redirectPort(listen string) string {
	i := strings.LastIndex(listen, ":")
	if i < 0 {
		return "53"
	}
	return listen[i+1:]
}

func writeNftFileSafe(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Symlink saldırısını engellemek için O_NOFOLLOW ile aç.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(content)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

func platformEnable(cfg Config) error {
	port := redirectPort(cfg.Listen)
	uid := os.Getuid()
	var sb strings.Builder
	sb.WriteString("table inet dnsguard {\n")
	sb.WriteString("  chain out {\n")
	sb.WriteString("    type nat hook output priority -100; policy accept;\n")
	sb.WriteString("    meta skuid 0 return\n")
	if uid != 0 {
		// dnsguard kullanıcı UID'si ile çalışır: kendi bootstrap ve split-DNS
		// sorguları DSCP CS1 (0x20) ile işaretlenir; yalnız bunlar muaf tutulur.
		fmt.Fprintf(&sb, "    meta skuid %d ip dscp cs1 return\n", uid)
		fmt.Fprintf(&sb, "    meta skuid %d ip6 dscp cs1 return\n", uid)
	}
	fmt.Fprintf(&sb, "    udp dport 53 redirect to :%s\n", port)
	fmt.Fprintf(&sb, "    tcp dport 53 redirect to :%s\n", port)
	sb.WriteString("  }\n")
	sb.WriteString("}\n")
	rules := []byte(sb.String())

	// Önce kullanıcıya özel 0700 dizindeki kural dosyasını dene; eski sudoers
	// kurulumlarında geriye dönük uyumluluk için O_NOFOLLOW korumalı /tmp yedeğine düş.
	userPath := filepath.Join(configDir(), "redirect.nft")
	candidates := []string{userPath, "/tmp/dnsguard-redirect.nft"}
	_ = exec.Command("sudo", "-n", "nft", "delete", "table", "inet", "dnsguard").Run()
	var lastErr error
	for _, p := range candidates {
		if err := writeNftFileSafe(p, rules); err != nil {
			lastErr = err
			continue
		}
		out, err := exec.Command("sudo", "-n", "nft", "-f", p).CombinedOutput()
		if err == nil {
			return nil
		}
		lastErr = fmt.Errorf("nft: %v %s", err, strings.TrimSpace(string(out)))
	}
	return lastErr
}

func platformDisable(cfg Config) error {
	out, err := exec.Command("sudo", "-n", "nft", "delete", "table", "inet", "dnsguard").CombinedOutput()
	if err != nil && !strings.Contains(string(out), "No such file") {
		return fmt.Errorf("nft: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// platformEnabled: yönlendirme şu anda etkin mi (nft tablosu var mı)?
func platformEnabled(cfg Config) (bool, error) {
	err := exec.Command("sudo", "-n", "nft", "list", "table", "inet", "dnsguard").Run()
	if err == nil {
		return true, nil
	}
	return false, nil
}

func autostartPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "autostart", "dnsguard.desktop")
}

func platformAutostart() bool {
	_, err := os.Stat(autostartPath())
	return err == nil
}

func platformSetAutostart(on bool) error {
	p := autostartPath()
	if !on {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		exe = "dnsguard"
	}
	body := `[Desktop Entry]
Type=Application
Name=dnsguard
Comment=DNS reklam engelleme
Exec=` + exe + `
Icon=dnsguard
Terminal=false
X-GNOME-Autostart-enabled=true
`
	return os.WriteFile(p, []byte(body), 0o644)
}

// platformEnsureDesktopIcon: Linux/Wayland masaüstlerinde (KDE Plasma, GNOME)
// pencere başlığı ve görev çubuğunda varsayılan Wayland "W" simgesi yerine
// dnsguard simgesinin görünmesi için kullanıcı simge + .desktop kaydını oluşturur.
func platformEnsureDesktopIcon() {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	iconDir := filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps")
	iconPath := filepath.Join(iconDir, "dnsguard.png")
	pngBytes := iconPNG(colGreen, 256)
	updated := false
	if cur, err := os.ReadFile(iconPath); err != nil || !bytes.Equal(cur, pngBytes) {
		if os.MkdirAll(iconDir, 0o755) == nil && os.WriteFile(iconPath, pngBytes, 0o644) == nil {
			updated = true
		}
	}

	exe, err := os.Executable()
	if err != nil || exe == "" || strings.HasPrefix(exe, "/tmp/") {
		exe = "/usr/local/bin/dnsguard"
	}
	appDir := filepath.Join(home, ".local", "share", "applications")
	desktopPath := filepath.Join(appDir, "dnsguard.desktop")
	desktopBody := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=dnsguard
GenericName=DNS Reklam Engelleme
Comment=Yerel DoH DNS ve reklam engelleme
Exec=%s --settings
Icon=%s
Terminal=false
Categories=Network;System;Security;
StartupWMClass=dnsguard
`, exe, iconPath)
	if cur, err := os.ReadFile(desktopPath); err != nil || string(cur) != desktopBody {
		if os.MkdirAll(appDir, 0o755) == nil && os.WriteFile(desktopPath, []byte(desktopBody), 0o644) == nil {
			updated = true
		}
	}

	if updated {
		// KDE / GNOME uygulama ve simge önbelleğini arka planda yenile (hata yoksayılır)
		go func() {
			if p, err := exec.LookPath("update-desktop-database"); err == nil {
				_ = exec.Command(p, appDir).Run()
			}
			if p, err := exec.LookPath("kbuildsycoca6"); err == nil {
				_ = exec.Command(p).Run()
			} else if p, err := exec.LookPath("kbuildsycoca5"); err == nil {
				_ = exec.Command(p).Run()
			}
		}()
	}
}

func notify(title, msg string) {
	if p, err := exec.LookPath("notify-send"); err == nil {
		if exec.Command(p, "-a", "dnsguard", "-i", "dnsguard", "-t", "6000", title, msg).Run() == nil {
			return
		}
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		if exec.Command(p, "--title", title, "--passivepopup", msg, "6").Run() == nil {
			return
		}
	}
	if p, err := exec.LookPath("zenity"); err == nil {
		_ = exec.Command(p, "--notification", "--text="+title+": "+msg).Run()
	}
}

func openBrowser(url string) {
	_ = exec.Command("xdg-open", url).Start()
}

// detach: alt süreci oturumdan kopar (tepsi kapanınca daemon ölmesin).
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func command(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}

// ipv6LoopbackAddr: table inet nft kuralı IPv6 53/udp-tcp sorgularını [::1]:<port>
// adresine yönlendirir; kara delik oluşmaması için IPv6 loopback de dinlenir.
func ipv6LoopbackAddr(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil || host != "127.0.0.1" || port == "" {
		return ""
	}
	return net.JoinHostPort("::1", port)
}

// platformIcon: Linux tepsi (appindicator) PNG kabul eder.
func platformIcon(png []byte) []byte { return png }

// attachConsole: Linux'ta gerek yok, süreç terminale zaten bağlı.
func attachConsole() {}

// listAdapters: Linux'ta nft yönlendirmesi adaptörden bağımsızdır; seçim listesi yok.
func listAdapters() []string { return nil }

// lanFirewall: Linux'ta güvenlik duvarı kuralı kullanıcıya bırakılır (README'de örnek).
func lanFirewall(on bool, allow string) {}

// platformDetectedLocalDNS: Bootstrap boşsa /run/systemd/resolve/resolv.conf veya
// /etc/resolv.conf içindeki ilk loopback-olmayan IPv4/IPv6 DNS sunucusunu döndürür.
func platformDetectedLocalDNS(_ Config) string {
	for _, p := range []string{"/run/systemd/resolve/resolv.conf", "/etc/resolv.conf"} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if addr := parseResolvConfLocalDNS(string(b)); addr != "" {
			return addr
		}
	}
	return ""
}

// platformLocalDNSFingerprint: ağ izleyici için ucuz yerel DNS parmak izi.
func platformLocalDNSFingerprint(cfg Config) string {
	return platformDetectedLocalDNS(cfg)
}

// platformRefreshLocalDNS: Linux'ta resolv.conf her sorguda taze okunur.
func platformRefreshLocalDNS(_ Config) {}

// platformPreferDark / platformApplyWindowTheme: Linux'ta Qt6 sistem paletini doğrudan kullanır.
func platformPreferDark() (bool, bool)            { return false, false }
func platformApplyWindowTheme(_ uintptr, _ bool)  {}

// platformHandoverRestart: güncelleme sonrası devri systemd kullanıcı servisine bırak.
func platformHandoverRestart() bool {
	if os.Getenv("INVOCATION_ID") == "" {
		return false
	}
	_ = exec.Command("systemctl", "--user", "restart", "--no-block", "dnsguard").Run()
	return true
}
