package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

type Config struct {
	Upstream     string `json:"upstream"`                // DoH (https://...) veya DoT (tls://...) uç noktası
	Listen       string `json:"listen"`                  // yerel dinleme adresi
	Bootstrap    string `json:"bootstrap"`               // DoH/DoT adresini çözmek için DNS (IP veya https://...; virgülle birden çok)
	Panel        string `json:"panel"`                   // AdGuard paneli adresi (tarayıcıda açılır, opsiyonel)
	AutoOn       bool   `json:"auto_on"`                 // açılışta engelleme açık olsun
	Adapter      string `json:"adapter"`                 // Windows: DNS'i değiştirilecek adaptör adı; "" = ilk Up adaptör
	LAN          bool   `json:"lan"`                     // LAN modu: 0.0.0.0:53 dinle, izinli istemcilere cevap ver
	LANAllow     string `json:"lan_allow"`               // izinli CIDR'ler (virgülle); "" = özel ağlar
	LocalDomains string `json:"local_domains,omitempty"` // yerel/kurumsal iç DNS son ekleri (virgülle, örn. kurum.dc)
}

// UpstreamPreset: Ayarlar penceresindeki hazır DoH / DoT sağlayıcı profili.
type UpstreamPreset struct {
	Label     string
	Upstream  string
	Bootstrap string
	Note      string
}

func upstreamPresets() []UpstreamPreset {
	return []UpstreamPreset{
		{
			Label: "Özel (kendi sunucunuz / elle girin)",
		},
		{
			Label:     "AdGuard DNS — Reklam Engelleme (DoH)",
			Upstream:  "https://dns.adguard-dns.com/dns-query",
			Bootstrap: "94.140.14.14, 1.1.1.1",
			Note:      "AdGuard genel reklam ve izleyici filtresi (HTTPS/DoH).",
		},
		{
			Label:     "AdGuard DNS — Reklam Engelleme (DoT)",
			Upstream:  "tls://dns.adguard-dns.com",
			Bootstrap: "94.140.14.14, 1.1.1.1",
			Note:      "AdGuard genel reklam ve izleyici filtresi (TLS/853).",
		},
		{
			Label:     "NextDNS (DoH — sonuna profil ID ekleyin)",
			Upstream:  "https://dns.nextdns.io/",
			Bootstrap: "1.1.1.1, 9.9.9.9",
			Note:      "https://dns.nextdns.io/<profil_id> biçiminde kendi NextDNS profilinizi yazın.",
		},
		{
			Label:     "NextDNS (DoT — başına profil ID ekleyin)",
			Upstream:  "tls://dns.nextdns.io",
			Bootstrap: "1.1.1.1, 9.9.9.9",
			Note:      "tls://<profil_id>.dns.nextdns.io biçiminde kendi NextDNS profilinizi yazın.",
		},
		{
			Label:     "Mullvad DNS — Reklam & İzleyici (DoH)",
			Upstream:  "https://adblock.dns.mullvad.net/dns-query",
			Bootstrap: "194.242.2.2, 1.1.1.1",
			Note:      "Kayıt tutmayan Mullvad reklam ve izleyici engelleyici (DoH).",
		},
		{
			Label:     "Mullvad DNS — Reklam & İzleyici (DoT)",
			Upstream:  "tls://adblock.dns.mullvad.net",
			Bootstrap: "194.242.2.2, 1.1.1.1",
			Note:      "Kayıt tutmayan Mullvad reklam ve izleyici engelleyici (DoT).",
		},
		{
			Label:     "Cloudflare Güvenlik (DoH)",
			Upstream:  "https://security.cloudflare-dns.com/dns-query",
			Bootstrap: "1.1.1.1",
			Note:      "Zararlı yazılım korumalı hızlı Cloudflare DoH.",
		},
		{
			Label:     "Quad9 Güvenlik (DoH)",
			Upstream:  "https://dns.quad9.net/dns-query",
			Bootstrap: "9.9.9.9",
			Note:      "Tehdit engellemeli Quad9 DoH.",
		},
	}
}

func defaultConfig() Config {
	listen := "127.0.0.1:5399"
	if runtime.GOOS == "windows" {
		listen = "127.0.0.1:53"
	}
	return Config{
		Upstream:  "",
		Listen:    listen,
		Bootstrap: "",
		Panel:     "",
		AutoOn:    true,
	}
}

func configDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("APPDATA"), "dnsguard")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "dnsguard")
}

func configPath() string {
	return filepath.Join(configDir(), "config.json")
}

// blocklistPath: yerel kara liste dosyası (satır başına bir alan adı).
func blocklistPath() string {
	return filepath.Join(configDir(), "kural.txt")
}

// whitelistPath: yerel izin listesi dosyası (satır başına bir alan adı).
// Bu listedeki alan adları hem yerel kara listeyi hem AdGuard/upstream filtresini atlar.
func whitelistPath() string {
	return filepath.Join(configDir(), "izin.txt")
}

func loadConfig() Config {
	cfg := defaultConfig()
	b, err := os.ReadFile(configPath())
	if err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	if cfg.Listen == "" {
		cfg.Listen = defaultConfig().Listen
	}
	return cfg
}

func saveConfig(cfg Config) error {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return os.WriteFile(p, b, 0o644)
}
