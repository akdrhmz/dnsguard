package main

import (
	"testing"
	"time"

	"github.com/miekg/dns"
)

func aMsg(name string, ttl uint32) *dns.Msg {
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), dns.TypeA)
	m.Response = true
	rr, _ := dns.NewRR(dns.Fqdn(name) + " " + itoa(ttl) + " IN A 93.184.216.34")
	m.Answer = []dns.RR{rr}
	return m
}

func itoa(n uint32) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestCacheHitAndTTL(t *testing.T) {
	c := newDNSCache()
	q := dns.Question{Name: "example.com.", Qtype: dns.TypeA, Qclass: dns.ClassINET}

	if _, ok := c.get(q); ok {
		t.Fatal("boş önbellekte isabet olmamalı")
	}
	c.put(q, aMsg("example.com.", 60))
	got, ok := c.get(q)
	if !ok || len(got.Answer) != 1 {
		t.Fatalf("isabet beklenirdi, ok=%v", ok)
	}

	// aynı isim başka tip: ayrı anahtar
	q2 := dns.Question{Name: "example.com.", Qtype: dns.TypeAAAA, Qclass: dns.ClassINET}
	if _, ok := c.get(q2); ok {
		t.Fatal("AAAA sorgusu A kaydına isabet etmemeli")
	}
}

func TestCacheSkipsZeroTTL(t *testing.T) {
	c := newDNSCache()
	q := dns.Question{Name: "zero.test.", Qtype: dns.TypeA, Qclass: dns.ClassINET}
	c.put(q, aMsg("zero.test.", 0))
	if _, ok := c.get(q); ok {
		t.Fatal("TTL 0 önbelleğe alınmamalı")
	}
}

func TestCacheExpiry(t *testing.T) {
	c := newDNSCache()
	q := dns.Question{Name: "kisa.test.", Qtype: dns.TypeA, Qclass: dns.ClassINET}
	c.put(q, aMsg("kisa.test.", 1))
	c.mu.Lock()
	e := c.m[cacheKey(q)]
	e.exp = time.Now().Add(-time.Second)
	c.m[cacheKey(q)] = e
	c.mu.Unlock()
	if _, ok := c.get(q); ok {
		t.Fatal("süresi geçen kayıt dönmemeli")
	}
}

func TestFlightGroupShares(t *testing.T) {
	g := newFlightGroup()
	calls := 0
	first := make(chan struct{})
	done := make(chan struct{})
	go func() {
		_, _ = g.Do("k", func() (*dns.Msg, error) {
			calls++
			close(first)
			time.Sleep(80 * time.Millisecond)
			return aMsg("x.test.", 30), nil
		})
		close(done)
	}()
	<-first
	if _, err := g.Do("k", func() (*dns.Msg, error) { calls++; return aMsg("x.test.", 30), nil }); err != nil {
		t.Fatal(err)
	}
	<-done
	if calls != 1 {
		t.Fatalf("aynı anahtar için tek çağrı beklenirdi, calls=%d", calls)
	}
}

func TestTopCounter(t *testing.T) {
	tc := newTopCounter()
	tc.inc("a.test.")
	tc.inc("a.test.")
	tc.inc("b.test")
	top := tc.Top(2)
	if len(top) != 2 || top[0].Name != "a.test" || top[0].Count != 2 {
		t.Fatalf("beklenmeyen liste: %+v", top)
	}
}

func TestIsBlocked(t *testing.T) {
	m := new(dns.Msg)
	m.SetQuestion("d.test.", dns.TypeA)
	m.Response = true
	rr, _ := dns.NewRR("d.test. 30 IN A 0.0.0.0")
	m.Answer = []dns.RR{rr}
	if !isBlocked(m) {
		t.Fatal("0.0.0.0 engelli sayılmalı")
	}
	if isBlocked(aMsg("ok.test.", 30)) {
		t.Fatal("normal kayıt engelli sayılmamalı")
	}
	nx := new(dns.Msg)
	nx.SetQuestion("nx.test.", dns.TypeA)
	nx.Response = true
	nx.Rcode = dns.RcodeNameError
	if !isBlocked(nx) {
		t.Fatal("NXDOMAIN engelli sayılmalı")
	}
}
