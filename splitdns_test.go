package main

import (
	"testing"
)

func TestParseBootstrapList(t *testing.T) {
	got := parseBootstrapList("192.168.1.1, 1.1.1.1; https://9.9.9.9/dns-query 1.1.1.1")
	want := []string{"192.168.1.1", "1.1.1.1", "https://9.9.9.9/dns-query"}
	if len(got) != len(want) {
		t.Fatalf("uzunluk %d, beklenen %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %q, beklenen %q", i, got[i], want[i])
		}
	}
}

func TestFirstBootstrapUDP(t *testing.T) {
	if got := firstBootstrapUDP("https://1.1.1.1/dns-query, 192.168.1.1"); got != "192.168.1.1:53" {
		t.Fatalf("got %q, want 192.168.1.1:53", got)
	}
	if got := firstBootstrapUDP("192.168.1.1:5353"); got != "192.168.1.1:5353" {
		t.Fatalf("got %q, want 192.168.1.1:5353", got)
	}
	if got := firstBootstrapUDP("https://1.1.1.1/dns-query"); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}

func TestIsTailscaleDomain(t *testing.T) {
	cases := map[string]bool{
		"cihaz.tail1234.ts.net.": true,
		"ofis-pc.ts.net":             true,
		"ts.net":                     true,
		"notts.net":                  false,
		"tailscale.com":              false,
		"google.com.":                false,
	}
	for in, want := range cases {
		if got := isTailscaleDomain(in); got != want {
			t.Errorf("isTailscaleDomain(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestIsLocalDomain(t *testing.T) {
	cases := []struct {
		name   string
		custom string
		want   bool
	}{
		{"sunucu.kurum.dc.", "", true},
		{"printer.local", "", true},
		{"nas.lan.", "", true},
		{"router", "", true},
		{"1.5.50.10.in-addr.arpa.", "", true},
		{"10.1.168.192.in-addr.arpa.", "", true},
		{"app.kurum.internal", "", true},
		{"app.ozel.test", "ozel.test, sirket.intra", true},
		{"google.com.", "ozel.test", false},
		{"doubleclick.net.", "", false},
	}
	for _, tc := range cases {
		if got := isLocalDomain(tc.name, tc.custom); got != tc.want {
			t.Errorf("isLocalDomain(%q, %q) = %v, want %v", tc.name, tc.custom, got, tc.want)
		}
	}
}

func TestIPv6LoopbackAddr(t *testing.T) {
	if got := ipv6LoopbackAddr("127.0.0.1:5399"); got != "[::1]:5399" {
		t.Fatalf("ipv6LoopbackAddr(127.0.0.1:5399) = %q, want [::1]:5399", got)
	}
	if got := ipv6LoopbackAddr("0.0.0.0:53"); got != "" {
		t.Fatalf("ipv6LoopbackAddr(0.0.0.0:53) = %q, want empty", got)
	}
}

func TestCacheClearAndSize(t *testing.T) {
	c := newDNSCache()
	q := aMsg("clear.test.", 60).Question[0]
	c.put(q, aMsg("clear.test.", 60))
	if c.size() != 1 {
		t.Fatalf("size = %d, want 1", c.size())
	}
	c.clear()
	if c.size() != 0 {
		t.Fatalf("clear sonrası size = %d, want 0", c.size())
	}
}

func TestIsUsableLocalDNSAndResolvConf(t *testing.T) {
	if got := isUsableLocalDNS("127.0.0.53"); got != "" {
		t.Errorf("loopback reddedilmeli: got %q", got)
	}
	if got := isUsableLocalDNS("100.100.100.100"); got != "" {
		t.Errorf("tailscale reddedilmeli: got %q", got)
	}
	if got := isUsableLocalDNS("192.168.1.1"); got != "192.168.1.1:53" {
		t.Errorf("got %q, want 192.168.1.1:53", got)
	}
	resolv := "# stub\nnameserver 127.0.0.53\nnameserver 100.100.100.100\nnameserver 192.168.1.1\n"
	if got := parseResolvConfLocalDNS(resolv); got != "192.168.1.1:53" {
		t.Errorf("parseResolvConfLocalDNS = %q, want 192.168.1.1:53", got)
	}
}
