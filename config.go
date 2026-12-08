package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

type Config struct {
	Upstream string `json:"upstream"` // DoH uç noktası, örn https://dns.example.com/dns-query
	Listen   string `json:"listen"`   // yerel dinleme adresi
	Bootstrap string `json:"bootstrap"` // DoH adresini çözmek için DNS (IP)
	Panel    string `json:"panel"`      // istatistik paneli adresi (opsiyonel)
	AutoOn   bool   `json:"auto_on"`    // açılışta engelleme açık olsun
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

func configPath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("APPDATA"), "dnsguard", "config.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "dnsguard", "config.json")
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
