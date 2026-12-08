package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/miekg/dns"
)

func TestDoHExchange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/dns-message" {
			t.Errorf("beklenmeyen content-type: %s", r.Header.Get("Content-Type"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("gövde okunamadı: %v", err)
		}
		var in dns.Msg
		if err := in.Unpack(body); err != nil {
			t.Fatalf("sorgu çözülemedi: %v", err)
		}
		out := new(dns.Msg)
		out.SetReply(&in)
		out.Answer = append(out.Answer, &dns.A{
			Hdr: dns.RR_Header{Name: in.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
			A:   []byte{0, 0, 0, 0},
		})
		packed, _ := out.Pack()
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(packed)
	}))
	defer srv.Close()

	c := newDoHClient(srv.URL, "")
	m := new(dns.Msg)
	m.SetQuestion("doubleclick.net.", dns.TypeA)
	resp, err := c.exchange(m)
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if len(resp.Answer) != 1 {
		t.Fatalf("beklenen 1 cevap, gelen %d", len(resp.Answer))
	}
	a, ok := resp.Answer[0].(*dns.A)
	if !ok || a.A.String() != "0.0.0.0" {
		t.Fatalf("beklenen 0.0.0.0, gelen %v", resp.Answer[0])
	}
}

func TestDoHExchangeUpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := newDoHClient(srv.URL, "")
	m := new(dns.Msg)
	m.SetQuestion("example.com.", dns.TypeA)
	if _, err := c.exchange(m); err == nil {
		t.Fatal("hata bekleniyordu, nil geldi")
	}
}

func TestDoHNoUpstream(t *testing.T) {
	c := newDoHClient("", "")
	m := new(dns.Msg)
	m.SetQuestion("example.com.", dns.TypeA)
	if _, err := c.exchange(m); err == nil {
		t.Fatal("upstream yokken hata bekleniyordu")
	}
}

func TestRedirectPort(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:5399": "5399",
		"0.0.0.0:53":     "53",
		"127.0.0.1":      "53",
	}
	for in, want := range cases {
		if got := redirectPort(in); got != want {
			t.Errorf("redirectPort(%q) = %q, beklenen %q", in, got, want)
		}
	}
}
