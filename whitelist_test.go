package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miekg/dns"
)

func TestRemoveDomainFromTextAndAdguardWhitelistSyntax(t *testing.T) {
	rules := parseBlockRules("@@||ornek.com^\n*.test.net\n# yorum\n")
	if len(rules) != 2 || rules[0] != "ornek.com" || rules[1] != "test.net" {
		t.Fatalf("parseBlockRules = %v, beklenen [ornek.com test.net]", rules)
	}

	raw := "# baslik\nads.example.com\n||tracker.test^\nkeep.example.org\n"
	out, removed := removeDomainFromText(raw, "tracker.test")
	if !removed {
		t.Fatalf("tracker.test silinmeliydi")
	}
	if strings.Contains(out, "tracker.test") {
		t.Fatalf("tracker.test hâlâ duruyor: %q", out)
	}
	if !strings.Contains(out, "# baslik") || !strings.Contains(out, "keep.example.org") {
		t.Fatalf("diğer satırlar korunmalıydı: %q", out)
	}
}

func TestWhitelistBypassesBlocklistAndUpstream(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("APPDATA", tmp)

	kuralPath := filepath.Join(configDir(), "kural.txt")
	izinPath := filepath.Join(configDir(), "izin.txt")
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kuralPath, []byte("ads.example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := &App{
		cfg:   defaultConfig(),
		doh:   newDoHClient("", ""),
		cache: newDNSCache(),
		sf:    newFlightGroup(),
		top:   newTopCounter(),
		qlog:  newQueryLog(50),
		blk:   newBlockList(kuralPath),
		wlt:   newBlockList(izinPath),
		unfilteredFn: func(r *dns.Msg) (*dns.Msg, error) {
			m := new(dns.Msg)
			m.SetReply(r)
			m.RecursionAvailable = true
			m.Answer = append(m.Answer, &dns.A{
				Hdr: dns.RR_Header{Name: r.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
				A:   net.ParseIP("93.184.216.34"),
			})
			return m, nil
		},
	}

	// 1) Önce kara listede engelleniyor olmalı
	r1 := app.ExplainQuery("ads.example.com", "A")
	if !r1.Blocked || r1.Source != "kural" {
		t.Fatalf("kara liste beklendi: %+v", r1)
	}

	// 2) Whitelist'e ekleyince kara listeden otomatik çıkmalı ve filtresiz IP dönmeli
	cnt, err := app.AddWhitelistRule("ads.example.com")
	if err != nil || cnt != 1 {
		t.Fatalf("AddWhitelistRule: cnt=%d err=%v", cnt, err)
	}
	if app.BlocklistCount() != 0 {
		t.Fatalf("çakışan kara liste kuralı temizlenmeliydi: count=%d", app.BlocklistCount())
	}
	r2 := app.ExplainQuery("sub.ads.example.com", "A")
	if r2.Blocked || r2.Source != "izin" || len(r2.Addresses) != 1 || r2.Addresses[0] != "93.184.216.34" {
		t.Fatalf("whitelist bekleniyordu: %+v", r2)
	}

	// 3) Tekrar kara listeye ekleyince izin listesinden otomatik çıkmalı
	bcnt, err := app.AddBlockRule("ads.example.com")
	if err != nil || bcnt != 1 {
		t.Fatalf("AddBlockRule: cnt=%d err=%v", bcnt, err)
	}
	if app.WhitelistCount() != 0 {
		t.Fatalf("çakışan izin kuralı temizlenmeliydi: count=%d", app.WhitelistCount())
	}
	r3 := app.ExplainQuery("ads.example.com", "A")
	if !r3.Blocked || r3.Source != "kural" {
		t.Fatalf("yeniden kara liste beklendi: %+v", r3)
	}
}
