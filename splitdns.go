package main

import (
	"context"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// defaultLocalSuffixes: yerel ağ / kurumsal iç DNS'e yönlendirilecek varsayılan son ekler.
var defaultLocalSuffixes = []string{
	"local",
	"lan",
	"home.arpa",
	"internal",
	"intranet",
	"corp",
	"localdomain",
	"dc",
}

// isTailscaleDomain: *.ts.net sorgusu mu?
func isTailscaleDomain(qname string) bool {
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(qname), "."))
	return name == "ts.net" || strings.HasSuffix(name, ".ts.net")
}

// isPrivateReversePTR: RFC 1918 / CGNAT ters DNS sorgusu mu?
func isPrivateReversePTR(name string) bool {
	if !strings.HasSuffix(name, ".in-addr.arpa") {
		return false
	}
	if strings.HasSuffix(name, ".10.in-addr.arpa") || strings.HasSuffix(name, ".168.192.in-addr.arpa") {
		return true
	}
	// 172.16.0.0/12 -> 16.172 .. 31.172
	for o := 16; o <= 31; o++ {
		if strings.HasSuffix(name, "."+strconv.Itoa(o)+".172.in-addr.arpa") {
			return true
		}
	}
	return false
}

// parseDomainList: virgül/boşluk/noktalı virgülle ayrılmış alan adı son ekleri.
func parseDomainList(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == ';' || r == '\n' }) {
		d := strings.ToLower(strings.TrimSpace(f))
		d = strings.TrimPrefix(d, "*.")
		d = strings.TrimPrefix(d, ".")
		d = strings.TrimSuffix(d, ".")
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

// isLocalDomain: yerel/kurumsal DNS'e yönlendirilmesi gereken bir ad mı?
func isLocalDomain(qname, customLocal string) bool {
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(qname), "."))
	if name == "" {
		return false
	}
	// Tek etiketli adlar (noktasız: örn. "dc01", "nas", "router")
	if !strings.Contains(name, ".") {
		return true
	}
	if isPrivateReversePTR(name) {
		return true
	}
	for _, s := range defaultLocalSuffixes {
		if name == s || strings.HasSuffix(name, "."+s) {
			return true
		}
	}
	for _, s := range parseDomainList(customLocal) {
		if name == s || strings.HasSuffix(name, "."+s) {
			return true
		}
	}
	return false
}

// isUsableLocalDNS: yerel/kurumsal Split-DNS hedefi olarak kullanılabilir IP mi?
// Loopback (127.0.0.0/8, ::1), Tailscale MagicDNS (100.100.100.100) ve geçersiz IP'ler reddedilir.
func isUsableLocalDNS(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		host, port = s, "53"
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
		return ""
	}
	if ip.String() == "100.100.100.100" {
		return ""
	}
	return net.JoinHostPort(ip.String(), port)
}

// parseResolvConfLocalDNS: resolv.conf içeriğinden ilk geçerli yerel DNS adresini çıkarır.
func parseResolvConfLocalDNS(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.EqualFold(fields[0], "nameserver") {
			if addr := isUsableLocalDNS(fields[1]); addr != "" {
				return addr
			}
		}
	}
	return ""
}

// firstBootstrapUDP: bootstrap listesindeki ilk düz DNS (IP[:port]) adresini döndürür.
func firstBootstrapUDP(bootstrap string) string {
	for _, entry := range parseBootstrapList(bootstrap) {
		low := strings.ToLower(entry)
		if strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "tls://") {
			continue
		}
		if addr := isUsableLocalDNS(entry); addr != "" {
			return addr
		}
	}
	return ""
}

// networkFingerprint: etkin ağ arayüzlerinin IP listesi, Tailscale/VPN varlığı ve
// (Linux'ta) resolv.conf yerel DNS'inden deterministik bir parmak izi üretir.
// Ağ/VPN/Tailscale değişimlerini sıfır alt süreç maliyetiyle algılamak için kullanılır.
func networkFingerprint(cfg Config) string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var parts []string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}
		var ips []string
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				continue
			}
			ips = append(ips, ip.String())
		}
		if len(ips) == 0 {
			continue
		}
		sort.Strings(ips)
		parts = append(parts, ifc.Name+"="+strings.Join(ips, ","))
	}
	sort.Strings(parts)
	if localDNS := platformLocalDNSFingerprint(cfg); localDNS != "" {
		parts = append(parts, "dns="+localDNS)
	}
	return strings.Join(parts, ";")
}

// exchangeDirectDNS: DSCP CS1 işaretli soketle doğrudan UDP (gerekirse TCP) DNS sorgusu atar.
// Linux'ta nftables yönlendirmesinden muaf tutulur, böylece döngü oluşmaz.
func exchangeDirectDNS(ctx context.Context, addr string, req *dns.Msg, timeout time.Duration) (*dns.Msg, error) {
	c := &dns.Client{
		Net:     "udp",
		Timeout: timeout,
		Dialer: &net.Dialer{
			Timeout: timeout,
			Control: tagBootstrapSocket,
		},
	}
	resp, _, err := c.ExchangeContext(ctx, req, addr)
	if err == nil && resp != nil && resp.Truncated {
		tc := &dns.Client{
			Net:     "tcp",
			Timeout: timeout,
			Dialer: &net.Dialer{
				Timeout: timeout,
				Control: tagBootstrapSocket,
			},
		}
		if tresp, _, terr := tc.ExchangeContext(ctx, req, addr); terr == nil && tresp != nil {
			return tresp, nil
		}
	}
	return resp, err
}

// trySplitDNS: Tailscale MagicDNS (*.ts.net) veya yerel/kurumsal alan adlarını
// (kurum.dc, *.local, *.lan vb.) DoH yerine ilgili iç DNS'e yönlendirir.
// Dönen source: "tailscale" | "yerel" | "" (yönlendirilmediyse).
func (a *App) trySplitDNS(r *dns.Msg, q dns.Question) (*dns.Msg, string) {
	cfg := a.Config()

	// 1) Tailscale MagicDNS (*.ts.net) → 100.100.100.100:53
	if isTailscaleDomain(q.Name) {
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		if resp, err := exchangeDirectDNS(ctx, "100.100.100.100:53", r, 1500*time.Millisecond); err == nil && resp != nil {
			return resp, "tailscale"
		}
		return nil, ""
	}

	// 2) Yerel / kurumsal iç alan adları → yerel bootstrap DNS (yoksa otomatik algılanan yerel DNS)
	if isLocalDomain(q.Name, cfg.LocalDomains) {
		target := firstBootstrapUDP(cfg.Bootstrap)
		if target == "" {
			target = platformDetectedLocalDNS(cfg)
		}
		if target == "" {
			return nil, ""
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if resp, err := exchangeDirectDNS(ctx, target, r, 2*time.Second); err == nil && resp != nil {
			return resp, "yerel"
		}
	}
	return nil, ""
}
