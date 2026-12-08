# dnsguard

Yerel DNS reklam engelleme — tek dosya, Go ile yazılmış, Linux (KDE/GTK) ve Windows için.

Sistem DNS'ini değiştirmek yerine (Fedora'da systemd-resolved 127.0.0.1'i yok sayıyor)
Linux'ta **nftables yönlendirmesi** kullanır: kullanıcı süreçlerinin 53/udp-tcp trafiği
yerel DoH proxy'ye çevrilir, internet ayarlarına dokunulmaz. Windows'ta adaptör DNS'i
127.0.0.1 yapılır.

## Ne yapar

- Yerel DNS dinleyicisi (Linux: `127.0.0.1:5399`, Windows: `127.0.0.1:53`)
- Soruları **DoH** (RFC 8484) ile verdiğiniz sunucuya yollar (örn. AdGuard Home)
- Tepsi simgesi: Durum / Aç-Kapat / Test / Ayarlar / Panel / Çıkış
- Ayarlar arayüzü: `http://127.0.0.1:5380/` (koyu, cam görünümlü, tek dosya)
- Bootstrap DNS: DoH adresini sistem DNS'ine bağımlı olmadan çözer

## Kurulum — Linux

```bash
./install-linux.sh            # /usr/local/bin/dnsguard + sudoers(nft) + otomatik başlatma
dnsguard &                    # ya da oturumu kapat/aç
```

Gereksinim (derleme): `go >= 1.26`, `libgtk-3-dev`, `libayatana-appindicator3-dev`, `gcc`.

## Kurulum — Windows

`dnsguard.exe` dosyasını indirip çalıştırın; oturum açılışında başlaması için
`install-windows.ps1` kullanın (Görev Zamanlayıcı, yönetici olarak).

## Ayarlar

`~/.config/dnsguard/config.json` (Windows: `%APPDATA%\dnsguard\config.json`):

```json
{
  "upstream": "https://dns.example.com/dns-query",
  "bootstrap": "1.1.1.1",
  "listen": "127.0.0.1:5399",
  "panel": "https://panel.example.com",
  "auto_on": true
}
```

## Aç/kapat

- Tepsi: **Aç / Kapat**
- Linux: `sudo nft delete table inet dnsguard` (kapat) / uygulama içinden Aç
- Windows: adaptör DNS'i otomatik'e döner

## Neden nftables?

Fedora'da `systemd-resolved`, bağlantı DNS'i olarak `127.0.0.1` verildiğinde bunu
kullanmıyor ve `/etc/resolv.conf`'u kendi stub'ına geri çeviriyor. Bu yüzden DNS
yönlendirmesi yerine paket yönlendirmesi yapılıyor; `root` (uygulamanın kendi
bootstrap sorguları) kuraldan muaf.

## Derleme

```bash
go build -o dnsguard .                                   # Linux
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dnsguard.exe .
```

## Lisans

MIT
