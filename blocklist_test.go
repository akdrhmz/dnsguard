package main

import (
	"net/netip"
	"os"
	"testing"
)

func writeFile(path, text string) error {
	return os.WriteFile(path, []byte(text), 0o644)
}

func TestParseBlockRules(t *testing.T) {
	in := `# yorum
! adblock yorum
example.com
*.wild.com
||adblock-style.com^
0.0.0.0 hosts-style.com
sub.domain.net # satır sonu yorum
||secenek.com^$third-party
TEKRAR.COM
tekrar.com
geçersiz
`
	got := parseBlockRules(in)
	exp := []string{"example.com", "wild.com", "adblock-style.com", "hosts-style.com", "sub.domain.net", "secenek.com", "tekrar.com"}
	if len(got) != len(exp) {
		t.Fatalf("kural sayısı %d, beklenen %d: %v", len(got), len(exp), got)
	}
	for i := range exp {
		if got[i] != exp[i] {
			t.Errorf("kural[%d] = %q, beklenen %q", i, got[i], exp[i])
		}
	}
}

func TestBlockListMatches(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/kural.txt"
	if err := writeFile(path, "example.com\nreklam.test\n"); err != nil {
		t.Fatal(err)
	}
	b := newBlockList(path)
	cases := map[string]bool{
		"example.com":     true,
		"example.com.":    true,
		"a.example.com":   true,
		"b.a.example.com": true,
		"notexample.com":  false,
		"reklam.test":     true,
		"x.reklam.test":   true,
		"temiz.org":       false,
		"":                false,
	}
	for name, want := range cases {
		if got := b.matches(name); got != want {
			t.Errorf("matches(%q) = %v, beklenen %v", name, got, want)
		}
	}
	if b.count() != 2 {
		t.Errorf("count = %d, beklenen 2", b.count())
	}
}

func TestBlockListMissingFile(t *testing.T) {
	b := newBlockList(t.TempDir() + "/yok.txt")
	if b.matches("example.com") {
		t.Error("dosya yokken eşleşme olmamalı")
	}
	if b.count() != 0 {
		t.Errorf("count = %d, beklenen 0", b.count())
	}
}

func TestQueryLogRing(t *testing.T) {
	l := newQueryLog(3)
	for i := 0; i < 5; i++ {
		l.add(QEntry{Name: string(rune('a' + i))})
	}
	list := l.list()
	if len(list) != 3 {
		t.Fatalf("boyut %d, beklenen 3", len(list))
	}
	if list[0].Name != "e" || list[1].Name != "d" || list[2].Name != "c" {
		t.Errorf("sıra yanlış: %v", list)
	}
	l.clear()
	if len(l.list()) != 0 {
		t.Error("clear sonrası boş olmalı")
	}
}

func TestAllowNets(t *testing.T) {
	nets := allowNets("")
	nets = append(nets, allowNets("10.0.0.5")...)
	in1, _ := netip.ParseAddr("192.168.1.50")
	in2, _ := netip.ParseAddr("10.0.0.5")
	out, _ := netip.ParseAddr("8.8.8.8")
	okIn1, okIn2, okOut := false, false, false
	for _, n := range nets {
		if n.Contains(in1) {
			okIn1 = true
		}
		if n.Contains(in2) {
			okIn2 = true
		}
		if n.Contains(out) {
			okOut = true
		}
	}
	if !okIn1 {
		t.Error("192.168.1.50 varsayılan izinli ağlarda olmalı")
	}
	if !okIn2 {
		t.Error("10.0.0.5 tek adres olarak izinli olmalı")
	}
	if okOut {
		t.Error("8.8.8.8 izinli olmamalı")
	}
}
