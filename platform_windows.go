//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"strings"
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

func notify(title, msg string) {
	script := fmt.Sprintf(`[reflection.assembly]::LoadWithPartialName('System.Windows.Forms') | Out-Null; `+
		`$n=New-Object System.Windows.Forms.NotifyIcon; $n.Icon=[System.Drawing.SystemIcons]::Information; `+
		`$n.Visible=$true; $n.ShowBalloonTip(4000,'%s','%s',0)`, title, msg)
	_ = exec.Command("powershell", "-NoProfile", "-Command", script).Run()
}

func openBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
