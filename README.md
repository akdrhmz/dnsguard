# dnsguard

Yerel DNS reklam engelleme — tek dosya, Go ile yazılmış, Linux (KDE/GTK) ve Windows için.

Sistem DNS'ini değiştirmek yerine (Fedora'da systemd-resolved 127.0.0.1'i yok sayıyor)
Linux'ta **nftables yönlendirmesi** kullanır: kullanıcı süreçlerinin 53/udp-tcp trafiği
yerel DoH proxy'ye çevrilir, internet ayarlarına dokunulmaz. Windows'ta adaptör DNS'i
127.0.0.1 yapılır.

Sürüm: **0.3.5**

## Hakkında

dnsguard, tek dosyalık bir yerel DNS reklam engelleyicidir. Amacı basit: sistem DNS
ayarlarını elle değiştirmeden, cihazdaki tüm uygulamaların DNS sorgularını kendi
şifreli (DoH) yukarı akışına yönlendirmek ve filtrelemek.

- **Linux:** nftables OUTPUT zincirinde 53/udp-tcp'yi yerel DoH proxy'sine
  yönlendirir (`meta skuid 0 return` ile yalnız kullanıcı trafiği); sistem
  çözümleyicisine ve internet ayarlarına dokunmaz.
- **Windows:** adaptör DNS'ini 127.0.0.1 yapar, sistem tepsisi simgesiyle çalışır.
- **Arayüz:** Qt6 masaüstü paneli (sayaçlar, son sorgular, engellenenler, ayarlar).
- **Yapılandırma:** yalnız kullanıcı ev dizininde (`~/.config/dnsguard/config.json`);
  depoya veya ikiliye gömülü rehber listesi, alan adı, sunucu adresi ya da kimlik
  bilgisi yoktur.

Kendi AdGuard Home (veya RFC 8484 uyumlu herhangi bir DoH) sunucunuzla çalışır;
hızlı başlangıç aşağıda.

## Sürümler ve güncelleme

- Releases: https://github.com/akdrhmz/dnsguard/releases
- Derlemeler GitHub Actions ile üretilir (`.github/workflows/build.yml`):
  Linux `qt6-base-dev` + Go 1.26.11, Windows saf Go.
- `dnsguard --check-update` yeni sürümü sorar, `dnsguard --update` indirip
  değiştirir. **Otomatik/zamanlanmış güncelleme yoktur**; güncelleme elle
  başlatılır (DNS servisi yeniden başlarken kısa bir kesinti olur).

## Veri ve gizlilik

Bu depo yalnız kod içerir: gömülü rehber listesi, kişisel alan adı, sunucu adresi
veya kimlik bilgisi yoktur. Ayarlar çalışma anında kullanıcının kendi ev dizininde
tutulur (`~/.config/dnsguard/config.json`); depoya veya ikiliye gömülmez. Panel
sayaçları ve son sorgular yalnız yerel süreçte tutulur.

## Hızlı başlangıç — kendi AdGuard Home'unuzla

1. AdGuard Home'da şifreli DNS (DoH) sunucusunu açın; sertifikanın geçerli olduğundan
   emin olun. DoH adresi genellikle `https://dns.<alanadiniz>/dns-query` biçimindedir.
2. Linux: `sudo bash install-linux.sh` → `dnsguard --settings` → **Upstream** alanına
   kendi DoH adresinizi, **Bootstrap** alanına `1.1.1.1` yazın.
3. Windows: `dnsguard.exe` dosyasını çalıştırın, aynı alanları Ayarlar'dan girin.
4. Doğrulama: `dnsguard --diag` — proxy yanıtı, filtre ve yönlendirme satırları görünür.

Upstream yalnız `https://` DoH adresi kabul eder. AdGuard Home yoksa herhangi bir
RFC 8484 uyumlu DoH sunucusu (örn. `https://dns.example.com/dns-query`) kullanılabilir.
Kendi çatalınızı (fork) kullanacaksanız `update.go` içindeki `relAPI` adresini kendi
deponuza çevirin; güncelleme denetimi bu deponun sürümlerine bakar.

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

Windows 10/11 (64-bit) desteklenir; Linux'a özel nftables katmanı Windows'ta yoktur.
Windows'ta dnsguard, etkin ilk ağ adaptörünün IPv4 DNS'ini `127.0.0.1`, IPv6 DNS'ini `::1`
yapar (router'ın IPv6 DNS sunucusu üzerinden filtresiz sorgu geçmesin diye proxy her iki
loopback adresinde dinler) ve kapatınca adaptör ayarını geri alır. Yönetici hakları gerekir.
Windows derlemesi GUI alt sistemlidir: tepsi modunda konsol penceresi açılmaz; `--status`,
`--diag` gibi CLI komutları cmd/PowerShell'de çalışır.

1. `dnsguard.exe` dosyasını Releases bölümünden indirin.
2. Yönetici PowerShell'de:
   ```powershell
   powershell -ExecutionPolicy Bypass -File .\install-windows.ps1
   ```
   Bu adım `C:\dnsguard` klasörünü kurar, oturum açılışında yönetici olarak çalışan
   `dnsguard` görevini oluşturur, masaüstü kısayolu ekler ve uygulamayı başlatır.
3. Tepsi simgesi → **Ayarlar** → **Upstream** alanına kendi DoH adresinizi
   (`https://dns.<alanadiniz>/dns-query`), **Bootstrap** alanına `1.1.1.1` yazın.
4. Doğrulama: `C:\dnsguard\dnsguard.exe --diag` ve `--status`.

Notlar:

- Yapılandırma `%APPDATA%\dnsguard\config.json` dosyasında tutulur.
- Aynı anda birden çok etkin adaptör (VPN, Ethernet + Wi-Fi) varsa dnsguard yalnız
  ilk sıradaki adaptörü değiştirir; diğer adaptörler için DNS'i elle `127.0.0.1`
  yapın.
- 53/udp-tcp portunu başka bir çözümleyici kullanıyorsa (ör. başka bir DNS aracı)
  önce onu durdurun.
- Dinleyici yalnız `127.0.0.1` üzerindedir; Windows Güvenlik Duvarı'nda gelen kural
  gerekmez.
- Kaynaktan derleme: `go build -o dnsguard.exe .` (Windows'ta) veya
  `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dnsguard.exe .` (Linux'ta
  çapraz derleme).

## Ayarlar — Linux ve Windows

Üç yol aynı `config.json` dosyasını yazar; hangisi kolaysa onu kullanın.

### Linux

- Tepsi simgesi → **Ayarlar** (Qt6 penceresi) veya `dnsguard --settings`.
- Tarayıcıdan `http://127.0.0.1:5380/` (panel yalnız yerel arayüzde dinler).
- Dosya: `~/.config/dnsguard/config.json`. Elle düzenledikten sonra
  `dnsguard --off && dnsguard --on` veya `systemctl --user restart dnsguard`.

### Windows

- Tepsi simgesi sağ tık → **Ayarlar** (web panel açılır) veya
  `C:\dnsguard\dnsguard.exe --settings`.
- Tarayıcıdan `http://127.0.0.1:5380/`.
- Dosya: `%APPDATA%\dnsguard\config.json`; PowerShell'de
  `notepad $env:APPDATA\dnsguard\config.json`. Elle düzenledikten sonra uygulamayı
  kapatıp yeniden açın (yönetici olarak).

### Alanlar

| Alan | Anlamı | Örnek |
|---|---|---|
| `upstream` | DoH uç noktası (`https://` zorunlu) | `https://dns.example.com/dns-query` |
| `bootstrap` | DoH alan adını çözecek DNS sunucusu | `1.1.1.1` |
| `listen` | Yerel dinleme adresi | Linux `127.0.0.1:5399`, Windows `127.0.0.1:53` |
| `panel` | Panel adresi (opsiyonel) | `https://panel.example.com` |
| `auto_on` | Açılışta engelleme açık olsun | `true` |

```json
{
  "upstream": "https://dns.example.com/dns-query",
  "bootstrap": "1.1.1.1",
  "listen": "127.0.0.1:5399",
  "panel": "https://panel.example.com",
  "auto_on": true
}
```

Windows'ta `listen` değerini `127.0.0.1:53` yapın. `--on/--off` Linux'ta nftables
kuralını yönetir; Windows'ta adaptör DNS'ini değiştirdiği için yönetici hakları
gerekir.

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
