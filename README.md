# dnsguard

Yerel DNS reklam engelleme — Go ile yazılmış, Linux (KDE/GTK) ve Windows için.

Sistem DNS'ini değiştirmek yerine (Fedora'da systemd-resolved 127.0.0.1'i yok sayıyor)
Linux'ta **nftables yönlendirmesi** kullanır: kullanıcı süreçlerinin 53/udp-tcp trafiği
yerel DoH proxy'ye çevrilir, internet ayarlarına dokunulmaz. Windows'ta adaptör DNS'i
127.0.0.1 (ve IPv6 için ::1) yapılır.

Sürüm: **0.6.0**

## Hakkında

dnsguard, tek dosyalık bir yerel DNS reklam engelleyicidir. Amacı basit: sistem DNS
ayarlarını elle değiştirmeden, cihazdaki tüm uygulamaların DNS sorgularını kendi
şifreli (DoH) yukarı akışına yönlendirmek ve filtrelemek.

- **Linux:** nftables OUTPUT zincirinde IPv4 ve IPv6 53/udp-tcp trafiğini yerel DoH
  proxy'sine (`127.0.0.1:5399` ve `[::1]:5399`) yönlendirir; uygulamanın kendi bootstrap
  ve split-DNS sorguları **DSCP CS1** ile işaretlenerek muaf tutulur (sıfır döngü,
  sistem çözümleyicisine dokunulmaz).
- **DoH ve DoT desteği + hazır sağlayıcı profilleri:** RFC 8484 (`https://...`) yanında
  RFC 7858 DNS-over-TLS (`tls://host[:853]`) desteği; Ayarlar sekmesinde AdGuard DNS,
  NextDNS, Mullvad, Cloudflare Güvenlik ve Quad9 için tek tıkla hazır profiller.
- **Geçici duraklatma zamanlayıcısı:** Tepsi menüsü, Ayarlar penceresi veya CLI
  (`dnsguard --pause 5|15|60`, `--resume`) üzerinden 5 dk / 15 dk / 1 saat duraklatma;
  süre dolunca koruma otomatik geri açılır (Split-DNS çalışmaya devam eder).
- **Saatlik ve günlük istatistikler:** Genel Bakış kartlarında ve tepsi ipucunda son 1 saat
  ile son 24 saatlik sorgu/engel oranı + en çok engellenen alan adları.
- **Otomatik Split-DNS yenileme:** Ağ, Wi-Fi, VPN veya Tailscale değişimi algılandığında
  DNS önbelleği ve upstream IP önbelleği otomatik tazelenir.
- **Split-DNS (Tailscale + Yerel Ağ):** `*.ts.net` (Tailscale MagicDNS) sorguları
  `100.100.100.100`'e, yerel/kurumsal iç alan adları (`*.local`, `*.lan`, `*.dc`,
  `*.home.arpa`, tek etiketli adlar ve `local_domains`) doğrudan yerel bootstrap DNS'e
  yönlendirilir.
- **Windows:** adaptör DNS'ini 127.0.0.1 ve ::1 yapar, sistem tepsisi simgesiyle çalışır.
- **Arayüz:** Modern Qt6 masaüstü penceresi (Linux + Windows aynı kod; sekmeler: Genel
  Bakış, Ayarlar, Son Sorgular [tıklanabilir tablo + durum/kaynak/metin filtreleri + tek
  tıkla İzin Ver / Engelle], İzin Listesi [whitelist], Kara Liste [hızlı ekleme], Tanı & Test
  [canlı alan adı sorgulama + panoya kopyalama]; açık/koyu tema).
- **Yerel izin listesi (whitelist):** `izin.txt` — hem yerel kara listeyi hem AdGuard/upstream
  filtresini atlayarak filtresiz şifreli DoH (`1.1.1.1` / `9.9.9.9` → yedek bootstrap) ile çözer;
  AdGuard paneline girmeden Son Sorgular'dan tek tıkla eklenir.
- **Yerel kara liste:** `kural.txt` — satır başına bir alan adı; kendisi + alt alan
  adları engellenir (A → 0.0.0.0, AAAA → ::). AdGuard/upstream olmadan da filtre.
- **Sorgu günlüğü:** son 200 sorgu (ad, tip, engelli mi, kaynak, süre) pencerede.
- **LAN modu:** isteğe bağlı 0.0.0.0:53 dinleme + izinli ağ (CIDR) sınırı.
- **Adaptör seçimi (Windows):** DNS'i hangi ağ adaptörünün değiştirileceği seçilebilir.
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
  değiştirir. Tepsi açılıştan 90 sn sonra ve günde bir kez Releases'e bakar; yeni
  sürüm varsa **sessizce indirir, kurar ve kendini yeniden başlatır** (DNS servisi
  yeniden başlarken kısa bir kesinti olur).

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

Upstream `https://` (DoH) veya `tls://` (DoT) adresi kabul eder. AdGuard Home yoksa
herhangi bir RFC 8484 DoH ya da RFC 7858 DoT sunucusu (veya Ayarlar'daki hazır
AdGuard/NextDNS/Mullvad/Cloudflare/Quad9 profilleri) kullanılabilir.
Kendi çatalınızı (fork) kullanacaksanız `update.go` içindeki `relAPI` adresini kendi
deponuza çevirin; güncelleme denetimi bu deponun sürümlerine bakar.

## Ne yapar

- Yerel DNS dinleyicisi (Linux: `127.0.0.1:5399`, Windows: `127.0.0.1:53`)
- Soruları **DoH** (RFC 8484) ile verdiğiniz sunucuya yollar (örn. AdGuard Home)
- Engellemenin gerçekten çalıştığını ölçer: `doubleclick.net` → `0.0.0.0`
- Tepsi simgesi üç hâl: **yeşil** açık · **amber** açık ama proxy sorunlu · **gri** kapalı
  (Durum / Aç-Kapat / Test / Yeniden başlat / AdGuard paneli / Ayarlar / Tanı / Çıkış)
- **Ayarlar** native Qt6 penceresini açar (sekmeler: Durum, Ayarlar, Son sorgular,
  Kara liste, Tanı; açık/koyu tema). Tarayıcı arayüzü yoktur; `127.0.0.1:5380` yalnız
  uygulamanın kendi penceresi/CLI'siyle konuştuğu yerel JSON köprüsüdür.
- Canlı sayaç: toplam sorgu, engellenen, çalışma süresi; tepsi ipucunda sayaçlar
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
dnsguard --pause [dk]    # korumayı geçici duraklat (varsayılan 5 dk)
dnsguard --resume        # geçici duraklatmayı hemen bitir
dnsguard --settings      # ayar penceresini aç (Qt6)
dnsguard --query <ad> [A|AAAA|TXT]   # tek sorgu tanısı: kural mı, upstream ne döndü, kaç ms
dnsguard --daemon        # tepsi olmadan arka planda çalış (pencere API'si + proxy)
dnsguard --check-update  # GitHub releases'e bakar
dnsguard --update        # yeni sürümü indirir, ikilinin yerine koyar, servisi yeniler
dnsguard --notify-test   # masaüstü bildirim hattını doğrular
dnsguard --version
```

Önbellek: yanıtlar TTL süresince yerelde tutulur (en çok 1 saat), ayrı sorgu için tek
DoH isteği (singleflight). "Son sorgular" sekmesi son 200 sorguyu gösterir.

Tek örnek: ikinci kopya başlatılırsa kilit nedeniyle hemen çıkar.

## Kurulum — Linux

```bash
sudo bash install-linux.sh    # /usr/local/bin/dnsguard + nft sudoers + otomatik başlatma
dnsguard &                    # ya da oturumu kapat/aç
```

Gereksinim (derleme): `go >= 1.26`, `libgtk-3-dev`, `libayatana-appindicator3-dev`,
`qt6-base-dev` (Qt ayar penceresi), `gcc`, `g++`.

Çalışma zamanı: `libayatana-appindicator3` (veya `libappindicator-gtk3`), Qt6 kütüphaneleri.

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

1. `dnsguard-windows-amd64.zip` dosyasını Releases bölümünden indirin (içinde
   `dnsguard.exe` + Qt6 DLL'leri + `platforms\qwindows.dll` vardır).
2. Yönetici PowerShell'de:
   ```powershell
   powershell -ExecutionPolicy Bypass -File .\install-windows.ps1
   ```
   Bu adım zip'i `C:\dnsguard` klasörüne açar, oturum açılışında yönetici olarak
   çalışan `dnsguard` görevini oluşturur, masaüstü kısayolu ekler ve uygulamayı başlatır.
3. Tepsi simgesi → **Ayarlar** (Qt penceresi) → **DoH adresi** ve **Bootstrap DNS**.
4. Doğrulama: `C:\dnsguard\dnsguard.exe --diag` ve `--status`.

Notlar:

- Yapılandırma `%APPDATA%\dnsguard\config.json`, yerel kara liste
  `%APPDATA%\dnsguard\kural.txt` dosyasında tutulur.
- Aynı anda birden çok etkin adaptör (VPN, Ethernet + Wi-Fi) varsa varsayılan ilk
  sıradaki adaptördür; **Ayarlar → Adaptör** listesinden değiştirebilirsiniz.
- 53/udp-tcp portunu başka bir çözümleyici kullanıyorsa (ör. başka bir DNS aracı)
  önce onu durdurun.
- Normalde dinleyici yalnız loopback'tedir (`127.0.0.1` + `::1`), güvenlik duvarı kuralı
  gerekmez. **LAN modu** açılırsa 53/udp+tcp için gelen kural otomatik eklenir.
- Windows derlemesi GUI alt sistemlidir: konsol penceresi açılmaz; `--status`/`--diag`
  cmd/PowerShell'de çalışır.
- Kaynaktan derleme Linux'tan çapraz: `docker build -t dnsguard-win -f docker/win64-qt6.Dockerfile .`
  → `docker run --rm -v "$PWD":/src -w /src dnsguard-win bash -c 'go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/dnsguard.exe . && bash docker/pack-windows.sh dist'`
  (Qt6 DLL'leri zip'e bu betikle konur).

## Ayarlar — Linux ve Windows

Üç yol aynı `config.json` dosyasını yazar; hangisi kolaysa onu kullanın.

### Linux

- Tepsi simgesi → **Ayarlar** (Qt6 penceresi) veya `dnsguard --settings`.
- Dosya: `~/.config/dnsguard/config.json`, kara liste `~/.config/dnsguard/kural.txt`.
  Elle düzenledikten sonra `dnsguard --off && dnsguard --on` veya
  `systemctl --user restart dnsguard`.

### Windows

- Tepsi simgesi sağ tık → **Ayarlar** (Qt6 penceresi) veya
  `C:\dnsguard\dnsguard.exe --settings`.
- Dosya: `%APPDATA%\dnsguard\config.json`, kara liste `%APPDATA%\dnsguard\kural.txt`;
  pencere içinden düzenlemek daha kolaydır (Ayarlar / Kara liste sekmeleri).

### Alanlar

| Alan | Anlamı | Örnek |
|---|---|---|
| `upstream` | DoH uç noktası (`https://` zorunlu) | `https://dns.example.com/dns-query` |
| `bootstrap` | DoH alan adını çözecek DNS (virgülle birden çok IP veya `https://` DoH) | `192.168.1.1, 1.1.1.1` |
| `local_domains` | Yerel/kurumsal iç DNS son ekleri (boşsa `*.local, *.lan, *.dc, *.ts.net` yerleşik) | `kurum.local, sirket.dc` |
| `listen` | Yerel dinleme adresi | Linux `127.0.0.1:5399`, Windows `127.0.0.1:53` |
| `panel` | AdGuard paneli adresi (tepsi menüsünde açılır, opsiyonel) | `https://adguard.example.com/` |
| `auto_on` | Açılışta engelleme açık olsun | `true` |
| `adapter` | Windows: DNS'i değiştirilecek adaptör adı; boş = ilk etkin | `Wi-Fi` |
| `lan` | LAN modu: 0.0.0.0:53 dinle ve izinli ağlara cevap ver | `false` |
| `lan_allow` | İzinli ağlar (CIDR, virgülle); boş = özel ağlar | `192.168.1.0/24` |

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
- Pencere: **Aç / Kapat**
- CLI: `dnsguard --on` / `--off`
- Linux elle: `sudo nft delete table inet dnsguard` (kapat)

## Neden nftables?

Fedora'da `systemd-resolved`, bağlantı DNS'i olarak `127.0.0.1` verildiğinde bunu
kullanmıyor ve `/etc/resolv.conf`'u kendi stub'ına geri çeviriyor. Bu yüzden sistem DNS
ayarları yerine nftables OUTPUT yönlendirmesi kullanılır. Uygulamanın kendi bootstrap ve
split-DNS sorguları `DSCP CS1 (0x20)` ile işaretlenir; `nftables` yalnız uygulamanın
UID'sinden çıkan bu işaretli paketleri muaf tutar — böylece hem sonsuz döngü oluşmaz hem
de hiçbir tarayıcı/uygulama filtreden kaçamaz.

## Derleme

```bash
go build -o dnsguard .          # Linux (Qt6 + cgo gerekir)
go test ./...
# Windows (Qt6, Linux'tan çapraz — docker/win64-qt6.Dockerfile):
docker build -t dnsguard-win -f docker/win64-qt6.Dockerfile .
docker run --rm -v "$PWD":/src -w /src dnsguard-win bash -c \
  'go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/dnsguard.exe . && bash docker/pack-windows.sh dist'
```

## Lisans

MIT
