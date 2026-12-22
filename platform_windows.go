//go:build windows

package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	winLocalDNSMu sync.Mutex
	winLocalDNS   string
)

// platformIcon: Windows tepsi simgesi LoadImage(IMAGE_ICON) ile okunur ve .ico
// ister; PNG verisini tek girdili ICO kabına sar (Vista+ PNG'li ICO destekler).
func platformIcon(pngData []byte) []byte {
	return wrapPNGAsICO(pngData)
}

// platformEnsureDesktopIcon: Windows pencere simgesi doğrudan Qt QIcon ve .exe kaynağından alınır.
func platformEnsureDesktopIcon() {}

// platformPreferDark: Windows 10/11 sistem teması (AppsUseLightTheme=0 → karanlık).
func platformPreferDark() (dark bool, ok bool) {
	var h syscall.Handle
	path, err := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	if err != nil {
		return false, false
	}
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, syscall.KEY_READ, &h); err != nil {
		return false, false
	}
	defer syscall.RegCloseKey(h)
	valName, err := syscall.UTF16PtrFromString("AppsUseLightTheme")
	if err != nil {
		return false, false
	}
	var typ, val uint32
	size := uint32(4)
	if err := syscall.RegQueryValueEx(h, valName, nil, &typ, (*byte)(unsafe.Pointer(&val)), &size); err != nil {
		return false, false
	}
	return val == 0, true
}

// platformApplyWindowTheme: Windows 10/11 karanlık temasında pencere başlık çubuğunu da karanlık yapar.
func platformApplyWindowTheme(winID uintptr, dark bool) {
	if winID == 0 {
		return
	}
	dwm := syscall.NewLazyDLL("dwmapi.dll")
	proc := dwm.NewProc("DwmSetWindowAttribute")
	if proc.Find() != nil {
		return
	}
	var v uint32
	if dark {
		v = 1
	}
	// DWMWA_USE_IMMERSIVE_DARK_MODE: Win11/20H1+ = 20, eski Win10 = 19
	_, _, _ = proc.Call(winID, 20, uintptr(unsafe.Pointer(&v)), 4)
	_, _, _ = proc.Call(winID, 19, uintptr(unsafe.Pointer(&v)), 4)
}

const psSelAdapter = `$a = $null
if ($env:DNSGUARD_ADAPTER) { $a = Get-NetAdapter -Name $env:DNSGUARD_ADAPTER -ErrorAction SilentlyContinue }
if (-not $a) {
  $ups = @(Get-NetAdapter | Where-Object { $_.Status -eq 'Up' -and $_.InterfaceDescription -notmatch 'Tailscale|WireGuard|Wintun|Loopback|VirtualBox|VMware|Hyper-V|WSL|ZeroTier|TAP-Windows' } | Sort-Object ifIndex)
  foreach ($cand in $ups) {
    $cfg = Get-NetIPConfiguration -InterfaceIndex $cand.ifIndex -ErrorAction SilentlyContinue
    if ($cfg -and $cfg.IPv4DefaultGateway) { $a = $cand; break }
  }
  if (-not $a -and $ups.Count -gt 0) { $a = $ups[0] }
}
if (-not $a) { $a = Get-NetAdapter | Where-Object { $_.Status -eq 'Up' } | Sort-Object ifIndex | Select-Object -First 1 }
if (-not $a) { exit 1 }`

const psSetDNS = `$ErrorActionPreference='SilentlyContinue'
` + psSelAdapter + `
Set-DnsClientServerAddress -InterfaceIndex $a.ifIndex -ServerAddresses %s
Clear-DnsClientCache
Write-Output $a.Name`

const psResetDNS = `$ErrorActionPreference='SilentlyContinue'
` + psSelAdapter + `
Set-DnsClientServerAddress -InterfaceIndex $a.ifIndex -ResetServerAddresses
Clear-DnsClientCache
Write-Output $a.Name`

const psDnsState = `$ErrorActionPreference='SilentlyContinue'
` + psSelAdapter + `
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

const psGetCurDNS = `$ErrorActionPreference='SilentlyContinue'
` + psSelAdapter + `
(Get-DnsClientServerAddress -InterfaceIndex $a.ifIndex -AddressFamily IPv4).ServerAddresses | ForEach-Object { $_ }`

func lastLocalDNSPath() string {
	return filepath.Join(configDir(), "last-local-dns.txt")
}

// captureWinLocalDNS: adaptör DNS'i 127.0.0.1 yapılmadan önce DHCP/statik yerel DNS'i kaydeder.
func captureWinLocalDNS(adapter string) string {
	cmd := hiddenCmd("powershell", "-NoProfile", "-Command", psGetCurDNS)
	cmd.Env = append(os.Environ(), "DNSGUARD_ADAPTER="+adapter)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(out), "\n") {
		if addr := isUsableLocalDNS(l); addr != "" {
			winLocalDNSMu.Lock()
			winLocalDNS = addr
			winLocalDNSMu.Unlock()
			_ = os.MkdirAll(configDir(), 0o755)
			_ = os.WriteFile(lastLocalDNSPath(), []byte(addr), 0o644)
			return addr
		}
	}
	return ""
}

// platformDetectedLocalDNS: Bootstrap boşsa yakalanan son DHCP/yerel DNS sunucusunu döndürür.
func platformDetectedLocalDNS(cfg Config) string {
	winLocalDNSMu.Lock()
	cur := winLocalDNS
	winLocalDNSMu.Unlock()
	if cur != "" {
		return cur
	}
	if b, err := os.ReadFile(lastLocalDNSPath()); err == nil {
		if addr := isUsableLocalDNS(string(b)); addr != "" {
			winLocalDNSMu.Lock()
			winLocalDNS = addr
			winLocalDNSMu.Unlock()
			return addr
		}
	}
	return captureWinLocalDNS(cfg.Adapter)
}

// platformLocalDNSFingerprint: Windows'ta her yoklamada PowerShell açmamak için boş döner;
// ağ değişimi net.Interfaces() üzerinden algılanır ve ardından platformRefreshLocalDNS çağrılır.
func platformLocalDNSFingerprint(_ Config) string {
	return ""
}

// platformRefreshLocalDNS: ağ/VPN geçişi sonrası mevcut adaptörde loopback dışı yerel DNS varsa tazeler.
func platformRefreshLocalDNS(cfg Config) {
	_ = captureWinLocalDNS(cfg.Adapter)
}

func platformEnable(cfg Config) error {
	// 127.0.0.1'e geçmeden önce mevcut yerel/kurumsal DHCP DNS'i sakla (Split-DNS için).
	captureWinLocalDNS(cfg.Adapter)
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
	cmd := hiddenCmd("powershell", "-NoProfile", "-Command", script)
	cmd.Env = append(os.Environ(), "DNSGUARD_ADAPTER="+cfg.Adapter)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("DNS ayarlanamadı: %v %s", err, strings.TrimSpace(string(out)))
	}
	lanFirewall(cfg.LAN, cfg.LANAllow)
	return nil
}

func platformDisable(cfg Config) error {
	cmd := hiddenCmd("powershell", "-NoProfile", "-Command", psResetDNS)
	cmd.Env = append(os.Environ(), "DNSGUARD_ADAPTER="+cfg.Adapter)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("DNS geri alınamadı: %v %s", err, strings.TrimSpace(string(out)))
	}
	lanFirewall(false, "")
	return nil
}

// platformEnabled: seçilen adaptörün DNS'i 127.0.0.1 / ::1'e bakıyor mu?
func platformEnabled(cfg Config) (bool, error) {
	cmd := hiddenCmd("powershell", "-NoProfile", "-Command", psDnsState)
	cmd.Env = append(os.Environ(), "DNSGUARD_ADAPTER="+cfg.Adapter)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, nil
	}
	return strings.Contains(strings.ToLower(string(out)), "true"), nil
}

// lanFirewall: LAN modu için Windows Güvenlik Duvarı'nda 53/udp+tcp gelen kuralı.
func lanFirewall(on bool, allow string) {
	const rule = "dnsguard LAN DNS"
	_ = hiddenCmd("netsh", "advfirewall", "firewall", "delete", "rule", "name="+rule).Run()
	if !on {
		return
	}
	remote := "localsubnet"
	if a := strings.TrimSpace(allow); a != "" {
		clean := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' || r == '.' || r == ':' || r == '/' || r == ',' || r == ' ' {
				return r
			}
			return -1
		}, a)
		if strings.TrimSpace(clean) != "" {
			remote = strings.ReplaceAll(strings.TrimSpace(clean), " ", ",")
		}
	}
	for _, proto := range []string{"UDP", "TCP"} {
		_ = hiddenCmd("netsh", "advfirewall", "firewall", "add", "rule", "name="+rule,
			"dir=in", "action=allow", "protocol="+proto, "localport=53", "remoteip="+remote).Run()
	}
}

// listAdapters: Up durumdaki ağ adaptörlerinin adları; fiziksel ve varsayılan ağ geçidine
// sahip adaptörler üstte, sanal/VPN adaptörleri (Tailscale, WSL, VMware vb.) altta listelenir.
func listAdapters() []string {
	script := `$virt = 'Tailscale|WireGuard|Wintun|Loopback|VirtualBox|VMware|Hyper-V|WSL|ZeroTier|TAP-Windows'
$all = @(Get-NetAdapter | Where-Object { $_.Status -eq 'Up' } | Sort-Object ifIndex)
$phys = @($all | Where-Object { $_.InterfaceDescription -notmatch $virt })
$rest = @($all | Where-Object { $_.InterfaceDescription -match $virt })
foreach ($a in ($phys + $rest)) { $a.Name }`
	out, err := hiddenCmd("powershell", "-NoProfile", "-Command", script).CombinedOutput()
	if err != nil {
		return nil
	}
	var names []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			names = append(names, l)
		}
	}
	return names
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
	quoted := `"` + exe + `"`
	if out, err := hiddenCmd("schtasks", "/Create", "/TN", "dnsguard", "/TR", quoted, "/SC", "ONLOGON", "/RL", "HIGHEST", "/F").CombinedOutput(); err != nil {
		return fmt.Errorf("schtasks: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func psSingleQuote(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")
}

func notify(title, msg string) {
	t := strings.ReplaceAll(psSingleQuote(title), "'", "''")
	m := strings.ReplaceAll(psSingleQuote(msg), "'", "''")
	exe, _ := os.Executable()
	e := strings.ReplaceAll(psSingleQuote(exe), "'", "''")
	// Gömülü kalkan simgesini kullan ve gösterim bitince NotifyIcon'u temizle (hayalet simge kalmasın).
	script := fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms,System.Drawing; `+
		`$n=New-Object System.Windows.Forms.NotifyIcon; `+
		`try { $n.Icon=[System.Drawing.Icon]::ExtractAssociatedIcon('%s') } catch { $n.Icon=[System.Drawing.SystemIcons]::Information }; `+
		`$n.Visible=$true; $n.ShowBalloonTip(4000,'%s','%s',[System.Windows.Forms.ToolTipIcon]::None); `+
		`Start-Sleep -Milliseconds 4500; $n.Visible=$false; $n.Dispose()`, e, t, m)
	go func() {
		_ = hiddenCmd("powershell", "-NoProfile", "-Command", script).Run()
	}()
}

func openBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// detach: Windows'ta ayrı süreç zaten oturumdan bağımsız başlar.
// HideWindow KULLANMA: true iken STARTUPINFO'da STARTF_USESHOWWINDOW+SW_HIDE
// verilir; Windows ilk ShowWindow çağrısını yok sayıp pencereyi gizli bırakır
// (GUI derlemede konsol zaten yok, --settings-ui penceresi de görünmez olur).
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008} // DETACHED_PROCESS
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

// platformHandoverRestart: dnsguard görevini yeniden başlatır. Görev çocuk süreçleri
// kendi kapanınca sonlandığı için güncelleme sonrası devir böyle yapılır.
func platformHandoverRestart() bool {
	return hiddenCmd("schtasks", "/Run", "/TN", "dnsguard").Run() == nil
}
