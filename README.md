# dnsguard

Yerel DNS reklam engelleme — tek dosya, Go ile yazılmış, Linux (KDE/GTK) ve Windows için.

Sistem DNS'ini değiştirmek yerine (Fedora'da systemd-resolved 127.0.0.1'i yok sayıyor)
Linux'ta **nftables yönlendirmesi** kullanır: kullanıcı süreçlerinin 53/udp-tcp trafiği
yerel DoH proxy'ye çevrilir, internet ayarlarına dokunulmaz. Windows'ta adaptör DNS'i
127.0.0.1 yapılır.

Sürüm: **0.2.0**

## Ne yapar

- Yerel DNS dinleyicisi (Linux: `127.0.0.1:5399`, Windows: `127.0.0.1:53`)
- Soruları **DoH** (RFC 8484) ile verdiğiniz sunucuya yollar (örn. AdGuard Home)
- Engellemenin gerçekten çalıştığını ölçer: `doubleclick.net` → `0.0.0.0`
- Tepsi simgesi üç hâl: **yeşil** açık · **amber** açık ama proxy sorunlu · **gri** kapalı
  (Durum / Aç-Kapat / Test / Yeniden başlat / Panel / Ayarlar / Tanı / Çıkış)
- Ayar paneli: `http://127.0.0.1:5380/` — koyu **ve** aydınlık tema; sistem temasını izler
  (Otomatik / Aydınlık / Koyu), mobil uyumlu
- Tepside **Ayarlar** native **Qt6 penceresi** açar (KDE temasını devralır); web panel
  telefondan/uzaktan erişim için durur
- Panelde canlı sayaç: toplam sorgu, engellenen, çalışma süresi
- "Bilgisayar açılınca engelleme açık olsun" anahtarı (autostart)
- Bootstrap DNS: DoH adresini sistem DNS'ine bağımlı olmadan çözer
- Watchdog: proxy cevapsız kalırsa 2. turda yeniden başlatır, 5. turda engellemeyi kapatır
  (internet kör kalmasın)

## Komut satırı

```bash
dnsguard --status        # proxy / engelleme / upstream özeti
dnsguard --diag          # tanı: proxy cevabı, filtre, yönlendirme, sayaçlar, son hata
dnsguard --on            # aç (tepsi yoksa arka plan sürecini kendisi başlatır)
dnsguard --off           # kapat
dnsguard --toggle
dnsguard --settings      # ayar penceresini aç (Linux'ta Qt)
dnsguard --daemon        # tepsi olmadan arka planda çalış (panel + proxy)
dnsguard --check-update  # GitHub releases'e bakar
dnsguard --update        # yeni sürümü indirir, ikilinin yerine koyar, servisi yeniler
dnsguard --notify-test   # masaüstü bildirim hattını doğrular
dnsguard --version
```

Önbellek: yanıtlar TTL süresince yerelde tutulur (en çok 1 saat), aynı sorgu için tek
DoH isteği (singleflight). Panelde son oturumun **en çok engellenen** alan adları görünür.

Tek örnek: ikinci kopya başlatılırsa kilit nedeniyle hemen çıkar.

## Kurulum — Linux

```bash
sudo bash install-linux.sh    # /usr/local/bin/dnsguard + nft sudoers + otomatik başlatma
dnsguard &                    # ya da oturumu kapat/aç
```

Gereksinim (derleme): `go >= 1.26`, `libgtk-3-dev`, `libayatana-appindicator3-dev`,
`qt6-base-dev` (Qt ayar penceresi), `gcc`, `g++`.

Çalışma zamanı: `libayatana-appindicator3` (veya `libappindicator-gtk3`), Qt6 kütüphaneleri.
Qt6 yoksa ayarlar tarayıcıdaki panele düşer.

### Eski Python yığınından geçiş

Daha önce `dnsproxy` + `dnsproxy-tray` (pystray) kullanılıyorsa:

```bash
sudo systemctl disable --now dnsproxy-redirect          # eski nft yönlendirmesi
pkill -f dnsproxy-tray                                  # eski tepsi
mv ~/.config/autostart/dnsproxy-tray.desktop{,.eski}    # eski otomatik başlatma
sudo bash install-linux.sh                              # dnsguard
```

`dnsproxy.service` çalışır kalabilir (zararsız); istenirse `sudo systemctl disable --now dnsproxy`.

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
- Panel: **Aç / Kapat**
- CLI: `dnsguard --on` / `--off`
- Linux elle: `sudo nft delete table inet dnsguard` (kapat)

## Neden nftables?

Fedora'da `systemd-resolved`, bağlantı DNS'i olarak `127.0.0.1` verildiğinde bunu
kullanmıyor ve `/etc/resolv.conf`'u kendi stub'ına geri çeviriyor. Bu yüzden DNS
yönlendirmesi yerine paket yönlendirmesi yapılıyor; `root` (uygulamanın kendi
bootstrap sorguları) kuraldan muaf.

## Derleme

```bash
go build -o dnsguard .                                   # Linux
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dnsguard.exe .
go test ./...
```

## Lisans

MIT
