//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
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
	if out, err := exec.Command("sudo", "-n", "nft", "delete", "table", "inet", "dnsguard").CombinedOutput(); err != nil {
		_ = out
	}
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

func notify(title, msg string) {
	if _, err := exec.LookPath("notify-send"); err == nil {
		_ = exec.Command("notify-send", title, msg).Run()
	}
}

func openBrowser(url string) {
	_ = exec.Command("xdg-open", url).Start()
}
