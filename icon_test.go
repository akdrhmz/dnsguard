package main

import (
	"bytes"
	"image/png"
	"os"
	"testing"
)

func TestIconPNGAndICO(t *testing.T) {
	pngData := iconPNG(colGreen, 256)
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		t.Fatalf("iconPNG geçerli PNG üretmedi: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 256 || b.Dy() != 256 {
		t.Fatalf("boyut = %dx%d, beklenen 256x256", b.Dx(), b.Dy())
	}
	ico := wrapPNGAsICO(pngData)
	if len(ico) != 22+len(pngData) {
		t.Fatalf("ico uzunluğu = %d, beklenen %d", len(ico), 22+len(pngData))
	}
	// ICONDIR başlığı: 0,0,1,0,1,0 ve 256px için 0,0
	if !bytes.Equal(ico[:8], []byte{0, 0, 1, 0, 1, 0, 0, 0}) {
		t.Fatalf("ico başlığı hatalı: %x", ico[:8])
	}
	if out := os.Getenv("DNSGUARD_WRITE_ICO"); out != "" {
		if err := os.WriteFile(out, ico, 0o644); err != nil {
			t.Fatalf("ico yazılamadı: %v", err)
		}
	}
}
