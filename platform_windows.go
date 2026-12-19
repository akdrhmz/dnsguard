//go:build windows

package main

import (
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// platformIcon: Windows tepsi simgesi LoadImage(IMAGE_ICON) ile okunur ve .ico
// ister; PNG verisini tek girdili ICO kabına sar (Vista+ PNG'li ICO destekler).
func platformIcon(pngData []byte) []byte {
	w, h := 64, 64
	if len(pngData) >= 24 && pngData[0] == 0x89 && pngData[1] == 'P' && pngData[2] == 'N' && pngData[3] == 'G' {
		w = int(binary.BigEndian.Uint32(pngData[16:20]))
		h = int(binary.BigEndian.Uint32(pngData[20:24]))
	}
	if w > 255 {
		w = 255
	}
	if h > 255 {
		h = 255
	}
	ico := make([]byte, 0, 22+len(pngData))
	ico = append(ico, 0, 0, 1, 0, 1, 0) // ICONDIR: reserved 0, type 1 (icon), count 1
	ico = append(ico, byte(w), byte(h), 0, 0)
	ico = binary.LittleEndian.AppendUint16(ico, 1)  // planes
	ico = binary.LittleEndian.AppendUint16(ico, 32) // bitCount
	ico = binary.LittleEndian.AppendUint32(ico, uint32(len(pngData)))
	ico = binary.LittleEndian.AppendUint32(ico, 22) // veri ofseti: ICONDIR(6) + ICONDIRENTRY(16)
	return append(ico, pngData...)
}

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
$s6 = @((Get-DnsClientServerAddress -InterfaceIndex $a.ifIndex -AddressFamily IPv6).ServerAddresses)
if ($s -contains '127.0.0.1' -and ($s6.Count -eq 0 -or $s6 -contains '::1')) { 'True' } else { 'False' }`

// ipv6LoopbackAddr: Windows'ta adaptörün IPv6 DNS'i ::1'e bakar; aynı portu
// IPv6 loopback'te de dinle (yalnız 127.0.0.1 için).
func ipv6LoopbackAddr(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil || host != "127.0.0.1" || port == "" {
		return ""
	}
	return net.JoinHostPort("::1", port)
}

// hiddenCmd: konsol penceresi açmadan çalıştır. GUI alt sistemli derlemede
// hiddenCmd("powershell", ...) her çağrıldığında siyah pencere yanıp söner.
func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return c
}

func platformEnable(cfg Config) error {
	ip := cfg.Listen
	if i := strings.LastIndex(ip, ":"); i >= 0 {
		ip = ip[:i]
	}
	list := "'" + ip + "'"
	if ip == "127.0.0.1" {
		// IPv6 DNS'i de loopback'e al; yoksa router'ın RDNSS sunucusu (fe80::…)
		// üzerinden A/AAAA sorguları filtresiz geçer.
		list += ",'::1'"
	}
	script := fmt.Sprintf(psSetDNS, list)
	if out, err := hiddenCmd("powershell", "-NoProfile", "-Command", script).CombinedOutput(); err != nil {
		return fmt.Errorf("DNS ayarlanamadı: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func platformDisable(cfg Config) error {
	if out, err := hiddenCmd("powershell", "-NoProfile", "-Command", psResetDNS).CombinedOutput(); err != nil {
		return fmt.Errorf("DNS geri alınamadı: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// platformEnabled: adaptörün DNS'i 127.0.0.1'e bakıyor mu?
func platformEnabled(cfg Config) (bool, error) {
	out, err := hiddenCmd("powershell", "-NoProfile", "-Command", psDnsState).CombinedOutput()
	if err != nil {
		return false, nil
	}
	return strings.Contains(strings.ToLower(string(out)), "true"), nil
}

func platformAutostart() bool {
	return hiddenCmd("schtasks", "/Query", "/TN", "dnsguard").Run() == nil
}

func platformSetAutostart(on bool) error {
	if !on {
		_ = hiddenCmd("schtasks", "/Delete", "/TN", "dnsguard", "/F").Run()
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		exe = "dnsguard.exe"
	}
	if out, err := hiddenCmd("schtasks", "/Create", "/TN", "dnsguard", "/TR", exe, "/SC", "ONLOGON", "/RL", "HIGHEST", "/F").CombinedOutput(); err != nil {
		return fmt.Errorf("schtasks: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func notify(title, msg string) {
	script := fmt.Sprintf(`[reflection.assembly]::LoadWithPartialName('System.Windows.Forms') | Out-Null; `+
		`$n=New-Object System.Windows.Forms.NotifyIcon; $n.Icon=[System.Drawing.SystemIcons]::Information; `+
		`$n.Visible=$true; $n.ShowBalloonTip(4000,'%s','%s',0)`, title, msg)
	_ = hiddenCmd("powershell", "-NoProfile", "-Command", script).Run()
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

// attachConsole: Windows GUI derlemesinde (-H=windowsgui) CLI çıktısını görmek
// için çağıran cmd/PowerShell konsoluna bağlan ve stdout/stderr'i oraya yönlendir.
// stdout zaten geçerliyse (dosya/boru yönlendirmesi) dokunma: çıktı oraya gitsin.
func attachConsole() {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	getStd := k32.NewProc("GetStdHandle")
	const stdOutputHandle = ^uintptr(11) // -11
	if h, _, _ := getStd.Call(stdOutputHandle); h != 0 && h != ^uintptr(0) {
		return
	}
	attach := k32.NewProc("AttachConsole")
	const attachParentProcess = ^uintptr(0) // (DWORD)-1
	if r, _, _ := attach.Call(attachParentProcess); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
		os.Stderr = f
	}
}
