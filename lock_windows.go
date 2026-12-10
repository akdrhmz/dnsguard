package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// acquireLock: Windows'ta flock yok; pid dosyası + canlılık kontrolü.
func acquireLock() (func(), error) {
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "dnsguard")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		dir = os.TempDir()
	}
	path := filepath.Join(dir, "dnsguard.pid")

	if b, err := os.ReadFile(path); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && processAlive(pid) {
			return nil, fmt.Errorf("başka bir dnsguard çalışıyor (pid %d)", pid)
		}
	}
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		return nil, err
	}
	return func() { _ = os.Remove(path) }, nil
}

func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// Windows'ta FindProcess her zaman başarılı olur; sinyal 0 ile yokla.
	return p.Signal(os.Signal(nil)) == nil
}
