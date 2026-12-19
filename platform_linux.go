//go:build linux

package main

import (
	"fmt"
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

func platformEnable(cfg Config) error {
	port := redirectPort(cfg.Listen)
	rule := fmt.Sprintf(`table inet dnsguard {
  chain out {
    type nat hook output priority -100; policy accept;
    meta skuid 0 return
    udp dport 53 redirect to :%s
    tcp dport 53 redirect to :%s
  }
}
`, port, port)
	if err := os.WriteFile("/tmp/dnsguard-redirect.nft", []byte(rule), 0o600); err != nil {
		return err
	}
	_ = exec.Command("sudo", "-n", "nft", "delete", "table", "inet", "dnsguard").Run()
	if out, err := exec.Command("sudo", "-n", "nft", "-f", "/tmp/dnsguard-redirect.nft").CombinedOutput(); err != nil {
		return fmt.Errorf("nft: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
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
Terminal=false
X-GNOME-Autostart-enabled=true
`
	return os.WriteFile(p, []byte(body), 0o644)
}

func notify(title, msg string) {
	if p, err := exec.LookPath("notify-send"); err == nil {
		if exec.Command(p, "-a", "dnsguard", "-t", "6000", title, msg).Run() == nil {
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

// ipv6LoopbackAddr: Linux'ta yönlendirme 127.0.0.1'e; ek dinleyici yok.
func ipv6LoopbackAddr(string) string { return "" }

// platformIcon: Linux tepsi (appindicator) PNG kabul eder.
func platformIcon(png []byte) []byte { return png }

// attachConsole: Linux'ta gerek yok, süreç terminale zaten bağlı.
func attachConsole() {}

// listAdapters: Linux'ta nft yönlendirmesi adaptörden bağımsızdır; seçim listesi yok.
func listAdapters() []string { return nil }

// lanFirewall: Linux'ta güvenlik duvarı kuralı kullanıcıya bırakılır (README'de örnek).
func lanFirewall(on bool, allow string) {}

// platformHandoverRestart: güncelleme sonrası devri systemd kullanıcı servisine bırak.
func platformHandoverRestart() bool {
	if os.Getenv("INVOCATION_ID") == "" {
		return false
	}
	_ = exec.Command("systemctl", "--user", "restart", "--no-block", "dnsguard").Run()
	return true
}
