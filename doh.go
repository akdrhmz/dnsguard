package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

const (
	hostCacheTTL      = 5 * time.Minute
	hostCacheStaleTTL = 24 * time.Hour
)

type cachedHost struct {
	ips []string
	exp time.Time
	at  time.Time
}

// dohClient, DoH (RFC 8484, https://...) veya DoT (RFC 7858, tls://...) üzerinden sorgu atar.
// Bootstrap çözümlemesi:
//  1. Bellek içi IP önbelleği (TTL 5 dk, kesintide 24 saate kadar yedek)
//  2. /etc/hosts (veya Windows hosts) kaydı
//  3. Yapılandırılmış bootstrap DNS'ler (virgülle birden çok; https:// DoH veya
//     Linux'ta DSCP CS1 işaretli UDP/53 — nftables döngüsüne kesinlikle girmez)
//  4. Gerekirse son çare olarak DoH bootstrap (https://1.1.1.1/dns-query)
type dohClient struct {
	upstream   string
	bootstraps []string
	http       *http.Client
	tlsConfig  *tls.Config // testler için isteğe bağlı TLS yapılandırması

	mu    sync.Mutex
	hosts map[string]cachedHost

	// DoT kalıcı TLS bağlantı havuzu (her sorguda yeni el sıkışma yapmamak için)
	dotMu   sync.Mutex
	dotConn net.Conn
	dotAt   time.Time
}

// upstreamProto: upstream adresinin protokolünü ("dot" veya "doh") döndürür.
func upstreamProto(raw string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), "tls://") {
		return "dot"
	}
	return "doh"
}

// parseDoTAddr: "tls://dns.adguard-dns.com[:853]" adresinden sunucu adı ve portu çıkarır.
func parseDoTAddr(raw string) (host, port string, ok bool) {
	s := strings.TrimSpace(raw)
	if len(s) < 6 || !strings.EqualFold(s[:6], "tls://") {
		return "", "", false
	}
	rest := s[6:]
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", "", false
	}
	if h, p, err := net.SplitHostPort(rest); err == nil {
		if h == "" {
			return "", "", false
		}
		if p == "" {
			p = "853"
		}
		return h, p, true
	}
	// Köşeli parantezli yalın IPv6: tls://[2606:4700:4700::1111]
	rest = strings.TrimPrefix(strings.TrimSuffix(rest, "]"), "[")
	return rest, "853", true
}

func (c *dohClient) proto() string {
	return upstreamProto(c.upstream)
}

// resetHosts: ağ/VPN/Tailscale geçişlerinde eski IP önbelleğini ve açık DoT bağlantısını temizler.
func (c *dohClient) resetHosts() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.hosts = make(map[string]cachedHost)
	c.mu.Unlock()
	c.closeDoTConn()
}

func (c *dohClient) closeDoTConn() {
	if c == nil {
		return
	}
	c.dotMu.Lock()
	if c.dotConn != nil {
		_ = c.dotConn.Close()
		c.dotConn = nil
	}
	c.dotAt = time.Time{}
	c.dotMu.Unlock()
}

func parseBootstrapList(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		f = strings.TrimSpace(f)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

func newDoHClient(upstream, bootstrap string) *dohClient {
	c := &dohClient{
		upstream:   strings.TrimSpace(upstream),
		bootstraps: parseBootstrapList(bootstrap),
		hosts:      make(map[string]cachedHost),
	}
	baseDialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return baseDialer.DialContext(ctx, network, addr)
			}
			// Zaten IP ise doğrudan bağlan
			if net.ParseIP(host) != nil {
				return baseDialer.DialContext(ctx, network, addr)
			}
			ips, rerr := c.resolveHost(ctx, host)
			if rerr != nil || len(ips) == 0 {
				// Bootstrap tanımlı değilse standart dialer'a düş
				if len(c.bootstraps) == 0 {
					return baseDialer.DialContext(ctx, network, addr)
				}
				return nil, fmt.Errorf("bootstrap %s çözülemedi: %v", host, rerr)
			}
			var lastErr error
			for _, ip := range ips {
				conn, derr := baseDialer.DialContext(ctx, network, net.JoinHostPort(ip, port))
				if derr == nil {
					return conn, nil
				}
				lastErr = derr
			}
			return nil, lastErr
		},
		ForceAttemptHTTP2:   true,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	c.http = &http.Client{Timeout: 12 * time.Second, Transport: tr}
	return c
}

// prime: yönlendirme açılmadan önce DoH/DoT sunucu IP'sini önbelleğe alır.
func (c *dohClient) prime(ctx context.Context) {
	if host, _, ok := parseDoTAddr(c.upstream); ok {
		if host != "" && net.ParseIP(host) == nil {
			_, _ = c.resolveHost(ctx, host)
		}
		return
	}
	u, err := url.Parse(c.upstream)
	if err != nil || u.Hostname() == "" || net.ParseIP(u.Hostname()) != nil {
		return
	}
	_, _ = c.resolveHost(ctx, u.Hostname())
}

func (c *dohClient) resolveHost(ctx context.Context, host string) ([]string, error) {
	key := strings.ToLower(strings.TrimSuffix(host, "."))
	now := time.Now()

	var stale []string
	c.mu.Lock()
	if e, ok := c.hosts[key]; ok {
		if now.Before(e.exp) && len(e.ips) > 0 {
			ips := append([]string(nil), e.ips...)
			c.mu.Unlock()
			return ips, nil
		}
		if now.Sub(e.at) < hostCacheStaleTTL && len(e.ips) > 0 {
			stale = append([]string(nil), e.ips...)
		}
	}
	c.mu.Unlock()

	// 1) Yerel hosts dosyası (/etc/hosts) — ağ gerektirmez, sıfır döngü.
	if ips := lookupHostsFile(key); len(ips) > 0 {
		c.putHost(key, ips)
		return ips, nil
	}

	// 2) Yapılandırılmış bootstrap sunucuları (DSCP CS1 veya DoH).
	var lastErr error
	for _, b := range c.bootstraps {
		ips, err := resolveViaBootstrap(ctx, b, key)
		if err == nil && len(ips) > 0 {
			c.putHost(key, ips)
			return ips, nil
		}
		lastErr = err
	}

	// 3) Yedek: port 53'e hiç dokunmayan IP tabanlı DoH bootstrap (TCP 443).
	// Özellikle Windows'ta bootstrap boş bırakıldıysa 127.0.0.1'e dönen döngüyü önler.
	for _, fallbackDoH := range []string{"https://1.1.1.1/dns-query", "https://9.9.9.9/dns-query"} {
		ips, err := resolveViaDoHBootstrap(ctx, fallbackDoH, key)
		if err == nil && len(ips) > 0 {
			c.putHost(key, ips)
			return ips, nil
		}
		if lastErr == nil {
			lastErr = err
		}
	}

	// 4) Bootstrap boşsa ve DoH yedekleri de ulaşılamıyorsa kısa zaman aşımıyla sistem çözümleyicisi.
	if len(c.bootstraps) == 0 {
		lctx, lcancel := context.WithTimeout(ctx, 2*time.Second)
		addrs, err := net.DefaultResolver.LookupHost(lctx, key)
		lcancel()
		if err == nil && len(addrs) > 0 {
			c.putHost(key, addrs)
			return addrs, nil
		}
		lastErr = err
	}

	// 5) Geçici kesintide eski önbellek IP'siyle devam et.
	if len(stale) > 0 {
		return stale, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("kayıt bulunamadı")
	}
	return nil, lastErr
}

func (c *dohClient) putHost(key string, ips []string) {
	now := time.Now()
	c.mu.Lock()
	c.hosts[key] = cachedHost{
		ips: append([]string(nil), ips...),
		exp: now.Add(hostCacheTTL),
		at:  now,
	}
	c.mu.Unlock()
}

func resolveViaBootstrap(ctx context.Context, bootstrap, host string) ([]string, error) {
	if strings.HasPrefix(bootstrap, "https://") {
		return resolveViaDoHBootstrap(ctx, bootstrap, host)
	}
	bHost, bPort, err := net.SplitHostPort(bootstrap)
	if err != nil {
		bHost, bPort = bootstrap, "53"
	}
	addr := net.JoinHostPort(bHost, bPort)
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(host), dns.TypeA)
	m.RecursionDesired = true

	resp, err := exchangeDirectDNS(ctx, addr, m, 4*time.Second)
	if err != nil {
		return nil, err
	}
	var ips []string
	for _, rr := range resp.Answer {
		if a, ok := rr.(*dns.A); ok {
			ips = append(ips, a.A.String())
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("%s: A kaydı yok", addr)
	}
	return ips, nil
}

// unfilteredDoHHTTP: whitelist (izin listesi) ve IP tabanlı DoH bootstrap için paylaşılan HTTP/2 istemcisi.
var unfilteredDoHHTTP = &http.Client{
	Timeout: 4 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     60 * time.Second,
		ForceAttemptHTTP2:   true,
	},
}

// exchangeDoHEndpoint: RFC 8484 POST ile belirtilen DoH ucuna doğrudan DNS sorgusu gönderir.
func exchangeDoHEndpoint(ctx context.Context, endpoint string, reqMsg *dns.Msg) (*dns.Msg, error) {
	q := reqMsg.Copy()
	q.Id = 0
	packed, err := q.Pack()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")

	resp, err := unfilteredDoHHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("doh %s: %s", endpoint, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, err
	}
	out := new(dns.Msg)
	if err := out.Unpack(body); err != nil {
		return nil, err
	}
	return out, nil
}

func resolveViaDoHBootstrap(ctx context.Context, endpoint, host string) ([]string, error) {
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(host), dns.TypeA)
	m.RecursionDesired = true
	out, err := exchangeDoHEndpoint(ctx, endpoint, m)
	if err != nil {
		return nil, err
	}
	var ips []string
	for _, rr := range out.Answer {
		if a, ok := rr.(*dns.A); ok {
			ips = append(ips, a.A.String())
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("doh bootstrap %s: kayıt yok", endpoint)
	}
	return ips, nil
}

func hostsFilePath() string {
	if runtime.GOOS == "windows" {
		root := os.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		return root + `\System32\drivers\etc\hosts`
	}
	return "/etc/hosts"
}

func lookupHostsFile(target string) []string {
	f, err := os.Open(hostsFilePath())
	if err != nil {
		return nil
	}
	defer f.Close()
	var ips []string
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ip := net.ParseIP(fields[0])
		if ip == nil {
			continue
		}
		for _, alias := range fields[1:] {
			if strings.EqualFold(alias, target) {
				s := ip.String()
				if !seen[s] {
					seen[s] = true
					ips = append(ips, s)
				}
			}
		}
	}
	return ips
}

func (c *dohClient) exchange(m *dns.Msg) (*dns.Msg, error) {
	if c.upstream == "" {
		return nil, fmt.Errorf("DoH / DoT adresi tanımlı değil")
	}
	if strings.HasPrefix(strings.ToLower(c.upstream), "tls://") {
		return c.exchangeDoT(m)
	}
	packed, err := m.Pack()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, c.upstream, bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream %s: %s", c.upstream, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, err
	}
	out := new(dns.Msg)
	if err := out.Unpack(body); err != nil {
		return nil, err
	}
	return out, nil
}

// exchangeDoT: RFC 7858 DNS-over-TLS (tls://host[:853]) üzerinden şifreli DNS sorgusu.
// Kalıcı bir TLS bağlantısını yeniden kullanır; koptuğunda otomatik olarak 1 kez yeniden bağlanır.
func (c *dohClient) exchangeDoT(m *dns.Msg) (*dns.Msg, error) {
	host, port, ok := parseDoTAddr(c.upstream)
	if !ok {
		return nil, fmt.Errorf("geçersiz DoT adresi: %s", c.upstream)
	}
	q := m.Copy()

	c.dotMu.Lock()
	defer c.dotMu.Unlock()

	const dotIdleMax = 25 * time.Second
	for attempt := 0; attempt < 2; attempt++ {
		reused := false
		if c.dotConn != nil && time.Since(c.dotAt) > dotIdleMax {
			_ = c.dotConn.Close()
			c.dotConn = nil
		}
		if c.dotConn != nil {
			reused = true
		} else {
			conn, err := c.dialDoT(host, port)
			if err != nil {
				return nil, err
			}
			c.dotConn = conn
		}

		_ = c.dotConn.SetDeadline(time.Now().Add(6 * time.Second))
		dc := &dns.Conn{Conn: c.dotConn}
		if err := dc.WriteMsg(q); err == nil {
			if resp, rerr := dc.ReadMsg(); rerr == nil {
				c.dotAt = time.Now()
				return resp, nil
			} else if !reused {
				_ = c.dotConn.Close()
				c.dotConn = nil
				return nil, fmt.Errorf("DoT okuma: %v", rerr)
			}
		} else if !reused {
			_ = c.dotConn.Close()
			c.dotConn = nil
			return nil, fmt.Errorf("DoT yazma: %v", err)
		}
		// Yeniden kullanılan bağlantı sunucu tarafından kapatılmış olabilir: temizleyip 1 kez taze bağlan.
		_ = c.dotConn.Close()
		c.dotConn = nil
	}
	return nil, fmt.Errorf("DoT bağlantısı kurulamadı (%s:%s)", host, port)
}

func (c *dohClient) dialDoT(host, port string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	var targets []string
	if net.ParseIP(host) != nil {
		targets = []string{host}
	} else {
		ips, err := c.resolveHost(ctx, host)
		if err != nil || len(ips) == 0 {
			if len(c.bootstraps) == 0 {
				targets = []string{host}
			} else {
				return nil, fmt.Errorf("DoT bootstrap %s çözülemedi: %v", host, err)
			}
		} else {
			targets = ips
		}
	}

	var tlsCfg *tls.Config
	if c.tlsConfig != nil {
		tlsCfg = c.tlsConfig.Clone()
		if tlsCfg.ServerName == "" && net.ParseIP(host) == nil {
			tlsCfg.ServerName = host
		}
	} else {
		tlsCfg = &tls.Config{
			MinVersion: tls.VersionTLS12,
		}
		if net.ParseIP(host) == nil {
			tlsCfg.ServerName = host
		}
	}

	dialer := &net.Dialer{Timeout: 6 * time.Second}
	var rawConn net.Conn
	var dialErr error
	for _, target := range targets {
		rawConn, dialErr = dialer.DialContext(ctx, "tcp", net.JoinHostPort(target, port))
		if dialErr == nil {
			break
		}
	}
	if dialErr != nil {
		return nil, fmt.Errorf("DoT bağlantı (%s:%s): %v", host, port, dialErr)
	}

	tlsConn := tls.Client(rawConn, tlsCfg)
	if dl, hasDL := ctx.Deadline(); hasDL {
		_ = tlsConn.SetDeadline(dl)
	}
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = tlsConn.Close()
		return nil, fmt.Errorf("DoT TLS (%s): %v", host, err)
	}
	return tlsConn, nil
}
