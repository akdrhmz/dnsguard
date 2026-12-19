# dnsguard Windows kurulumu (yönetici PowerShell)
# dnsguard-windows-amd64.zip dosyasını C:\dnsguard klasörüne açar, oturum açılışında başlatır.
param(
  [string]$Zip = ""
)
$ErrorActionPreference = 'Stop'
$dir = 'C:\dnsguard'
if (-not $Zip) {
  $cand = Join-Path $PSScriptRoot 'dnsguard-windows-amd64.zip'
  if (Test-Path $cand) { $Zip = $cand }
}
if (-not $Zip -or -not (Test-Path $Zip)) { throw 'dnsguard-windows-amd64.zip bulunamadi (Releases sayfasindan indirin)' }
New-Item -ItemType Directory -Force -Path $dir | Out-Null
Expand-Archive -Path $Zip -DestinationPath $dir -Force

schtasks /Delete /TN 'dnsguard' /F 2>$null | Out-Null
schtasks /Create /TN 'dnsguard' /TR "`"$dir\dnsguard.exe`"" /SC ONLOGON /RL HIGHEST /F | Out-Null

$ws = New-Object -ComObject WScript.Shell
$lnk = $ws.CreateShortcut((Join-Path ([Environment]::GetFolderPath('Desktop')) 'dnsguard.lnk'))
$lnk.TargetPath = Join-Path $dir 'dnsguard.exe'
$lnk.WorkingDirectory = $dir
$lnk.Description = 'DNS reklam engelleme'
$lnk.Save()

Start-Process (Join-Path $dir 'dnsguard.exe')
Write-Host 'Kuruldu. Tepsi simgesi sag altta; sag tik > Ayarlar.'
