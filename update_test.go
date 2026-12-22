package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		candidate string
		current   string
		want      bool
	}{
		{"v0.4.1", "0.5.0", false},
		{"v0.5.0", "0.5.0", false},
		{"0.5.0", "0.5.0", false},
		{"v0.5.1", "0.5.0", true},
		{"v0.10.0", "0.5.0", true},
		{"v1.0.0", "0.9.9", true},
		{"v0.4.9", "0.10.0", false},
		{"v0.5.0", "0.5.0-rc1", true},
		{"v0.5.0-rc1", "0.5.0", false},
		{"v0.5.0-rc2", "0.5.0-rc1", true},
		{"v0.5.1+build1", "0.5.0", true},
		{"invalid", "0.5.0", false},
		{"", "0.5.0", false},
	}
	for _, tc := range cases {
		if got := isNewerVersion(tc.candidate, tc.current); got != tc.want {
			t.Errorf("isNewerVersion(%q, %q) = %v, want %v", tc.candidate, tc.current, got, tc.want)
		}
	}
}

func TestCleanupOldUpdateFilesIn(t *testing.T) {
	dir := t.TempDir()
	platDir := filepath.Join(dir, "platforms")
	if err := os.MkdirAll(platDir, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "dnsguard.exe")
	old1 := filepath.Join(dir, "Qt6Core.dll.eski")
	old2 := filepath.Join(platDir, "qwindows.dll.eski")
	for _, p := range []string{keep, old1, old2} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cleanupOldUpdateFilesIn(dir)
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("dnsguard.exe silinmemeliydi: %v", err)
	}
	for _, p := range []string{old1, old2} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s silinmeliydi", p)
		}
	}
}
