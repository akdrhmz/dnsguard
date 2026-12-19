package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// acquireLock: tek örnek garantisi. Kilit başka süreçte ise hata döner.
// Güncelleme devrinde (DNSGUARD_RESTART=1) eski kopya kısa süre yaşayabilir.
func acquireLock() (func(), error) {
	dir := filepath.Join(os.TempDir(), "dnsguard-"+fmt.Sprint(os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		dir = os.TempDir()
	}
	path := filepath.Join(dir, "dnsguard.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	wait := os.Getenv("DNSGUARD_RESTART") == "1"
	var flockErr error
	for i := 0; i < 20; i++ {
		if flockErr = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); flockErr == nil {
			break
		}
		if !wait {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if flockErr != nil {
		_ = f.Close()
		return nil, fmt.Errorf("başka bir dnsguard çalışıyor")
	}
	_ = f.Truncate(0)
	_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
