package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestTimeStatsHourlyAndDaily(t *testing.T) {
	ts := newTimeStats()
	now := time.Now().Truncate(time.Minute)

	// 25 saat önce → pencere dışı
	ts.record(now.Add(-25*time.Hour), true)
	// 3 saat önce → sadece 24 saatlik pencerede
	ts.record(now.Add(-3*time.Hour), true)
	ts.record(now.Add(-3*time.Hour), false)
	// 10 dakika önce → hem 1 saatlik hem 24 saatlik pencerede
	ts.record(now.Add(-10*time.Minute), true)
	ts.record(now.Add(-10*time.Minute), false)
	ts.record(now, true)

	hQ, hB, dQ, dB := ts.snapshot(now)
	if hQ != 3 || hB != 2 {
		t.Fatalf("1sa beklenen 3/2, gelen %d/%d", hQ, hB)
	}
	if dQ != 5 || dB != 3 {
		t.Fatalf("24sa beklenen 5/3, gelen %d/%d", dQ, dB)
	}
}

func TestParseDoTAddrAndProto(t *testing.T) {
	if upstreamProto("tls://dns.adguard-dns.com") != "dot" {
		t.Fatal("tls:// için dot bekleniyordu")
	}
	if upstreamProto("https://dns.adguard-dns.com/dns-query") != "doh" {
		t.Fatal("https:// için doh bekleniyordu")
	}

	cases := []struct {
		in   string
		host string
		port string
		ok   bool
	}{
		{"tls://dns.adguard-dns.com", "dns.adguard-dns.com", "853", true},
		{"tls://adblock.dns.mullvad.net:853", "adblock.dns.mullvad.net", "853", true},
		{"tls://1.1.1.1:8853", "1.1.1.1", "8853", true},
		{"tls://[2606:4700:4700::1111]:853", "2606:4700:4700::1111", "853", true},
		{"https://1.1.1.1/dns-query", "", "", false},
		{"tls://", "", "", false},
	}
	for _, tc := range cases {
		h, p, ok := parseDoTAddr(tc.in)
		if ok != tc.ok || h != tc.host || p != tc.port {
			t.Errorf("parseDoTAddr(%q) = (%q, %q, %v), beklenen (%q, %q, %v)",
				tc.in, h, p, ok, tc.host, tc.port, tc.ok)
		}
	}
}

func makeSelfSignedCert(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("anahtar: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("sertifika: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func TestDoTExchange(t *testing.T) {
	cert := makeSelfSignedCert(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatalf("tls listen: %v", err)
	}
	defer ln.Close()

	var accepts atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			go func(cn net.Conn) {
				defer cn.Close()
				dc := &dns.Conn{Conn: cn}
				for {
					req, err := dc.ReadMsg()
					if err != nil {
						return
					}
					resp := new(dns.Msg)
					resp.SetReply(req)
					resp.Answer = append(resp.Answer, &dns.A{
						Hdr: dns.RR_Header{Name: req.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
						A:   net.IPv4(93, 184, 216, 34),
					})
					if err := dc.WriteMsg(resp); err != nil {
						return
					}
				}
			}(conn)
		}
	}()

	c := newDoHClient("tls://"+ln.Addr().String(), "")
	c.tlsConfig = &tls.Config{InsecureSkipVerify: true}
	defer c.closeDoTConn()

	for i := 0; i < 2; i++ {
		q := new(dns.Msg)
		q.SetQuestion("example.com.", dns.TypeA)
		resp, err := c.exchange(q)
		if err != nil {
			t.Fatalf("DoT exchange #%d: %v", i+1, err)
		}
		if len(resp.Answer) != 1 {
			t.Fatalf("beklenen 1 kayıt, gelen %d", len(resp.Answer))
		}
		if a, ok := resp.Answer[0].(*dns.A); !ok || a.A.String() != "93.184.216.34" {
			t.Fatalf("beklenen 93.184.216.34, gelen %v", resp.Answer[0])
		}
	}
	if got := accepts.Load(); got != 1 {
		t.Fatalf("DoT bağlantısı yeniden kullanılmalıydı: 1 el sıkışma beklenirken %d oldu", got)
	}
}

func TestLocalAPIGuardAndConfigPreservesAutoOn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{
		cfg:    Config{Upstream: "https://1.1.1.1/dns-query", Listen: "127.0.0.1:0", AutoOn: true},
		doh:    newDoHClient("https://1.1.1.1/dns-query", ""),
		since:  time.Now(),
		cache:  newDNSCache(),
		sf:     newFlightGroup(),
		top:    newTopCounter(),
		tstats: newTimeStats(),
		qlog:   newQueryLog(20),
	}
	const tok = "secret-test-token"
	h := guardLocalAPI(tok, newSettingsMux(app))

	// 1) Tarayıcı Origin başlığı reddedilmeli (403)
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:5380/api/state", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set(apiTokenHeader, tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("Origin reddi 403 bekleniyordu, gelen %d", rec.Code)
	}

	// 2) DNS rebinding Host reddedilmeli (403)
	req = httptest.NewRequest(http.MethodGet, "http://evil.local:5380/api/state", nil)
	req.Header.Set(apiTokenHeader, tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("Host reddi 403 bekleniyordu, gelen %d", rec.Code)
	}

	// 3) Eksik token reddedilmeli (401)
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:5380/api/state", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("Eksik token 401 bekleniyordu, gelen %d", rec.Code)
	}

	// 4) Geçerli token ile /api/config auto_on olmadan çağrıldığında AutoOn=true korunmalı
	body := bytes.NewBufferString(`{"upstream":"https://9.9.9.9/dns-query","listen":"127.0.0.1:0"}`)
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:5380/api/config", body)
	req.Header.Set(apiTokenHeader, tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("geçerli /api/config 200 bekleniyordu, gelen %d: %s", rec.Code, rec.Body.String())
	}
	if !app.Config().AutoOn {
		t.Fatal("AutoOn alanı JSON'da yokken false'a sıfırlandı!")
	}
	app.stopServer()
}

func TestSHA256Verification(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "dnsguard-linux-amd64")
	data := []byte("ornek-ikili-icerik")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	hexSum := hex.EncodeToString(sum[:])

	sumsText := hexSum + "  dnsguard-linux-amd64\n" + strings.Repeat("0", 64) + "  dnsguard-windows-amd64.zip\n"
	got := parseSHA256Sums(sumsText, "dnsguard-linux-amd64")
	if got != hexSum {
		t.Fatalf("parseSHA256Sums = %q, beklenen %q", got, hexSum)
	}
	if err := verifyFileSHA256(p, got); err != nil {
		t.Fatalf("geçerli SHA256 hata verdi: %v", err)
	}
	if err := verifyFileSHA256(p, strings.Repeat("a", 64)); err == nil {
		t.Fatal("yanlış SHA256 reddedilmeliydi")
	}
}

func TestPauseResumeAndPassthrough(t *testing.T) {
	app := &App{
		cfg:     defaultConfig(),
		doh:     newDoHClient("https://example.invalid/dns-query", ""),
		running: true,
		enabled: true,
		proxyOK: true,
		since:   time.Now(),
		cache:   newDNSCache(),
		sf:      newFlightGroup(),
		top:     newTopCounter(),
		tstats:  newTimeStats(),
		qlog:    newQueryLog(50),
		unfilteredFn: func(r *dns.Msg) (*dns.Msg, error) {
			out := new(dns.Msg)
			out.SetReply(r)
			out.Answer = append(out.Answer, &dns.A{
				Hdr: dns.RR_Header{Name: r.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 30},
				A:   net.IPv4(1, 2, 3, 4),
			})
			return out, nil
		},
	}

	if err := app.Pause(2 * time.Minute); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	if !app.IsPaused() {
		t.Fatal("Pause sonrası IsPaused=true olmalı")
	}
	if !app.IsOn() {
		t.Fatal("Duraklatılmışken yönlendirme hâlâ etkin olduğu için IsOn=true olmalı")
	}
	if !strings.HasPrefix(app.StateText(), "DURAKLATILDI") {
		t.Fatalf("beklenen DURAKLATILDI durum metni, gelen %q", app.StateText())
	}

	// Duraklatma sırasında sorgu filtresiz çözülmeli ve "duraklatıldı" olarak günlüğe yazılmalı.
	req := new(dns.Msg)
	req.SetQuestion("ads.example.com.", dns.TypeA)
	rw := &mockRespWriter{}
	app.handle(rw, req)
	if rw.msg == nil || len(rw.msg.Answer) != 1 {
		t.Fatalf("duraklatılmış sorgu yanıtı bekleniyordu, gelen: %v", rw.msg)
	}
	if app.CacheSize() != 0 {
		t.Fatalf("duraklatma sırasında filtresiz yanıt önbelleğe yazılmamalı, boyut=%d", app.CacheSize())
	}
	logs := app.QueryLog()
	if len(logs) == 0 || logs[0].Source != "duraklatıldı" {
		t.Fatalf("sorgu günlüğü kaynağı 'duraklatıldı' olmalı, gelen: %+v", logs)
	}

	app.Resume()
	if app.IsPaused() {
		t.Fatal("Resume sonrası IsPaused=false olmalı")
	}
	if app.StateText() != "AÇIK" {
		t.Fatalf("Resume sonrası AÇIK bekleniyordu, gelen %q", app.StateText())
	}
}

func TestRefreshSplitDNSClearsCaches(t *testing.T) {
	app := &App{
		cfg:    defaultConfig(),
		doh:    newDoHClient("https://1.1.1.1/dns-query", ""),
		since:  time.Now(),
		cache:  newDNSCache(),
		sf:     newFlightGroup(),
		top:    newTopCounter(),
		tstats: newTimeStats(),
		qlog:   newQueryLog(20),
	}
	q := aMsg("nas.local.", 60).Question[0]
	app.cache.put(q, aMsg("nas.local.", 60))
	app.doh.putHost("dns.example.com", []string{"1.2.3.4"})

	app.RefreshSplitDNS("test-vpn")

	if app.CacheSize() != 0 {
		t.Fatalf("RefreshSplitDNS sonrası DNS önbelleği boş olmalı, boyut=%d", app.CacheSize())
	}
	app.doh.mu.Lock()
	hostLen := len(app.doh.hosts)
	app.doh.mu.Unlock()
	if hostLen != 0 {
		t.Fatalf("RefreshSplitDNS sonrası upstream host önbelleği temizlenmeli, boyut=%d", hostLen)
	}
	cnt, _, reason := app.NetworkStatus()
	if cnt != 1 || reason != "test-vpn" {
		t.Fatalf("NetworkStatus beklenen (1, test-vpn), gelen (%d, %q)", cnt, reason)
	}
}

type mockRespWriter struct {
	msg *dns.Msg
}

func (m *mockRespWriter) LocalAddr() net.Addr       { return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5399} }
func (m *mockRespWriter) RemoteAddr() net.Addr      { return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 55000} }
func (m *mockRespWriter) WriteMsg(r *dns.Msg) error { m.msg = r; return nil }
func (m *mockRespWriter) Write(b []byte) (int, error) { return len(b), nil }
func (m *mockRespWriter) Close() error              { return nil }
func (m *mockRespWriter) TsigStatus() error         { return nil }
func (m *mockRespWriter) TsigTimersOnly(bool)       {}
func (m *mockRespWriter) Hijack()                   {}
