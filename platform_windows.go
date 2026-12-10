//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const psSetDNS = `$ErrorActionPreference='SilentlyContinue'
$a = Get-NetAdapter | Where-Object { $_.Status -eq 'Up' } | Sort-Object ifIndex | Select-Object -First 1
if (-not $a) { exit 1 }
Set-DnsClientServerAddress -InterfaceIndex $a.ifIndex -ServerAddresses %s
Clear-DnsClientCache
Write-Output $a.Name`

const psResetDNS = `$ErrorActionPreference='SilentlyContinue'
$a = Get-NetAdapter | Where-Object { $_.Status -eq 'Up' } | Sort-Object ifIndex | Select-Object -First 1
if (-not $a) { exit 1 }
Set-DnsClientServerAddress -InterfaceIndex $a.ifIndex -ResetServerAddresses
Clear-DnsClientCache
Write-Output $a.Name`

const psDnsState = `$ErrorActionPreference='SilentlyContinue'
$a = Get-NetAdapter | Where-Object { $_.Status -eq 'Up' } | Sort-Object ifIndex | Select-Object -First 1
if (-not $a) { 'False'; exit 0 }
$s = (Get-DnsClientServerAddress -InterfaceIndex $a.ifIndex -AddressFamily IPv4).ServerAddresses
if ($s -contains '127.0.0.1') { 'True' } else { 'False' }`

func platformEnable(cfg Config) error {
	ip := cfg.Listen
	if i := strings.LastIndex(ip, ":"); i >= 0 {
		ip = ip[:i]
	}
	script := fmt.Sprintf(psSetDNS, "'"+ip+"'")
	if out, err := exec.Command("powershell", "-NoProfile", "-Command", script).CombinedOutput(); err != nil {
		return fmt.Errorf("DNS ayarlanamadı: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func platformDisable(cfg Config) error {
	if out, err := exec.Command("powershell", "-NoProfile", "-Command", psResetDNS).CombinedOutput(); err != nil {
		return fmt.Errorf("DNS geri alınamadı: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// platformEnabled: adaptörün DNS'i 127.0.0.1'e bakıyor mu?
func platformEnabled(cfg Config) (bool, error) {
	out, err := exec.Command("powershell", "-NoProfile", "-Command", psDnsState).CombinedOutput()
	if err != nil {
		return false, nil
	}
	return strings.Contains(strings.ToLower(string(out)), "true"), nil
}

func platformAutostart() bool {
	return exec.Command("schtasks", "/Query", "/TN", "dnsguard").Run() == nil
}

func platformSetAutostart(on bool) error {
	if !on {
		_ = exec.Command("schtasks", "/Delete", "/TN", "dnsguard", "/F").Run()
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		exe = "dnsguard.exe"
	}
	if out, err := exec.Command("schtasks", "/Create", "/TN", "dnsguard", "/TR", exe, "/SC", "ONLOGON", "/RL", "HIGHEST", "/F").CombinedOutput(); err != nil {
		return fmt.Errorf("schtasks: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func notify(title, msg string) {
	script := fmt.Sprintf(`[reflection.assembly]::LoadWithPartialName('System.Windows.Forms') | Out-Null; `+
		`$n=New-Object System.Windows.Forms.NotifyIcon; $n.Icon=[System.Drawing.SystemIcons]::Information; `+
		`$n.Visible=$true; $n.ShowBalloonTip(4000,'%s','%s',0)`, title, msg)
	_ = exec.Command("powershell", "-NoProfile", "-Command", script).Run()
}

func openBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// detach: Windows'ta ayrı süreç zaten oturumdan bağımsız başlar.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x00000008}
}

func command(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}
