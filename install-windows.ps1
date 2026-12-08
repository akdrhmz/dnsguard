# dnsguard Windows kurulumu (yönetici PowerShell)
# dnsguard.exe dosyasını C:\dnsguard klasörüne kopyalar, oturum açılışında başlatır.
$ErrorActionPreference = 'Stop'
$dir = 'C:\dnsguard'
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$exe = Join-Path $PSScriptRoot 'dnsguard.exe'
if (-not (Test-Path $exe)) { $exe = (Get-ChildItem -Recurse -Filter dnsguard.exe | Select-Object -First 1).FullName }
if (-not $exe) { throw 'dnsguard.exe bulunamadi' }
Copy-Item $exe (Join-Path $dir 'dnsguard.exe') -Force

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
