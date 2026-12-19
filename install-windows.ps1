# dnsguard Windows kurulumu (yönetici PowerShell)
# dnsguard-windows-amd64.zip dosyasini (yaninda yoksa Releases'ten indirir, SHA256SUMS ile dogrular)
# C:\dnsguard klasorune acar, oturum acilisinda baslatir.
param(
  [string]$Zip = ""
)
$ErrorActionPreference = 'Stop'
$dir = 'C:\dnsguard'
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
