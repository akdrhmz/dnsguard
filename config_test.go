package main

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestDefaultListenPerOS(t *testing.T) {
	cfg := defaultConfig()
	if runtime.GOOS == "windows" {
		if cfg.Listen != "127.0.0.1:53" {
			t.Fatalf("windows için beklenen 127.0.0.1:53, gelen %q", cfg.Listen)
		}
		return
	}
	if cfg.Listen != "127.0.0.1:5399" {
		t.Fatalf("linux için beklenen 127.0.0.1:5399, gelen %q", cfg.Listen)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", dir)
	}

	want := Config{
		Upstream:  "https://dns.example.com/dns-query",
		Listen:    "127.0.0.1:5399",
		Bootstrap: "1.1.1.1",
		Panel:     "https://panel.example.com",
		AutoOn:    true,
	}
	if err := saveConfig(want); err != nil {
		t.Fatalf("save: %v", err)
	}
	got := loadConfig()
	if got.Upstream != want.Upstream || got.Bootstrap != want.Bootstrap || got.Panel != want.Panel || got.AutoOn != want.AutoOn {
		t.Fatalf("kaydedilen ayar geri okunamadı: %+v", got)
	}
	if got.Listen != want.Listen {
		t.Fatalf("listen: beklenen %q, gelen %q", want.Listen, got.Listen)
	}
}

func TestLoadConfigDefaultsWhenMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", dir)
	}
	got := loadConfig()
	if got.Listen == "" {
		t.Fatal("listen varsayılanı boş kalmamalı")
	}
}
