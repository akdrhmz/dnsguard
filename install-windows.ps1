# dnsguard Windows kurulumu / kaldirma (Yonetici PowerShell)
# Kullanim:
#   Kurulum / Guncelleme : powershell -ExecutionPolicy Bypass -File .\install-windows.ps1
#   Yerel zip ile        : powershell -ExecutionPolicy Bypass -File .\install-windows.ps1 -Zip .\dnsguard-windows-amd64.zip
#   Kaldirma             : powershell -ExecutionPolicy Bypass -File .\install-windows.ps1 -Uninstall
param(
  [string]$Zip = "",
  [switch]$Uninstall
)
$ErrorActionPreference = 'Stop'

# Yonetici kontrolu
$isAdmin = ([Security.Principal.WindowsPrincipal] [Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $isAdmin) {
  Write-Error 'Bu betik Yonetici (Administrator) PowerShell penceresinde calistirilmalidir.'
  exit 1
}

$dir = 'C:\dnsguard'
$exe = Join-Path $dir 'dnsguard.exe'
$desktopLnk = Join-Path ([Environment]::GetFolderPath('Desktop')) 'dnsguard.lnk'
$startMenuLnk = Join-Path ([Environment]::GetFolderPath('Programs')) 'dnsguard.lnk'

if ($Uninstall) {
  if (Test-Path $exe) {
    try { & $exe --off 2>$null | Out-Null } catch {}
  }
  Stop-Process -Name dnsguard -Force -ErrorAction SilentlyContinue
  Start-Sleep -Milliseconds 400
  schtasks /Delete /TN 'dnsguard' /F 2>$null | Out-Null
  netsh advfirewall firewall delete rule name="dnsguard LAN DNS" 2>$null | Out-Null
  Remove-Item -Path $desktopLnk, $startMenuLnk -Force -ErrorAction SilentlyContinue
  if (Test-Path $dir) {
    Remove-Item -Path $dir -Recurse -Force -ErrorAction SilentlyContinue
  }
  Write-Host 'dnsguard kaldirildi ve DNS ayarlari geri alindi.'
  exit 0
}

$base = 'https://github.com/akdrhmz/dnsguard/releases/latest/download'
if (-not $Zip) {
  $cand = Join-Path $PSScriptRoot 'dnsguard-windows-amd64.zip'
  if (Test-Path $cand) { $Zip = $cand }
}
if (-not $Zip -or -not (Test-Path $Zip)) {
  $Zip = Join-Path $env:TEMP 'dnsguard-windows-amd64.zip'
  Write-Host 'dnsguard-windows-amd64.zip indiriliyor...'
  Invoke-WebRequest -Uri "$base/dnsguard-windows-amd64.zip" -OutFile $Zip -UseBasicParsing
  $sums = (Invoke-WebRequest -Uri "$base/SHA256SUMS" -UseBasicParsing).Content -split "`n"
  $want = (($sums | Where-Object { $_ -match 'dnsguard-windows-amd64\.zip' }) -split '\s+' | Select-Object -First 1)
  if (-not $want) { throw 'SHA256SUMS icinde zip satiri yok' }
  $got = (Get-FileHash $Zip -Algorithm SHA256).Hash.ToLower()
  if ($got -ne $want.ToLower()) { throw "SHA256 uyusmadi: $got != $want" }
}

# Calisan eski kopyayi kapat (DLL/exe dosya kilidi olusmasin)
if (Get-Process -Name dnsguard -ErrorAction SilentlyContinue) {
  Write-Host 'Calisan dnsguard kapatiliyor...'
  Stop-Process -Name dnsguard -Force -ErrorAction SilentlyContinue
  Start-Sleep -Milliseconds 600
}

New-Item -ItemType Directory -Force -Path $dir | Out-Null
Get-ChildItem -Path $dir -Filter '*.eski' -Recurse -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue
Expand-Archive -Path $Zip -DestinationPath $dir -Force

schtasks /Delete /TN 'dnsguard' /F 2>$null | Out-Null
schtasks /Create /TN 'dnsguard' /TR "`"$exe`"" /SC ONLOGON /RL HIGHEST /F | Out-Null

$ws = New-Object -ComObject WScript.Shell
foreach ($lnkPath in @($desktopLnk, $startMenuLnk)) {
  $lnk = $ws.CreateShortcut($lnkPath)
  $lnk.TargetPath = $exe
  $lnk.WorkingDirectory = $dir
  $lnk.IconLocation = "$exe,0"
  $lnk.Description = 'DNS reklam engelleme'
  $lnk.Save()
}

Start-Process $exe
Write-Host 'Kuruldu. Tepsi simgesi sag altta; sag tik > Ayarlar.'
