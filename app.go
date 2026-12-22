package main

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// Version — uygulama sürümü (tepsi, panel ve --status çıktısında görünür).
// const değil: derlemede `-X main.Version=...` ile test sürümü verilebilsin.
var Version = "0.6.1"

type KV struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Stats struct {
	Queries     int64     `json:"queries"`
	Blocked     int64     `json:"blocked"`
	HourQueries int64     `json:"hour_queries"`
	HourBlocked int64     `json:"hour_blocked"`
	DayQueries  int64     `json:"day_queries"`
	DayBlocked  int64     `json:"day_blocked"`
	Since       time.Time `json:"since"`
	Top         []KV      `json:"top"`
}

type App struct {
	mu      sync.Mutex
	cfg     Config
	doh     *dohClient
	udp     *dns.Server
	tcp     *dns.Server
	extra   []*dns.Server
	running bool
	enabled bool
	proxyOK bool
	lastErr string
	queries int64
	blocked int64
	since   time.Time

	platformChecked time.Time
	refreshInFlight bool
	lastRefreshAt   time.Time

	// Geçici duraklatma (filtre atlanır, şifreli filtresiz DNS kullanılır, süre bitince otomatik açılır)
	pauseUntil time.Time
	pauseTimer *time.Timer

	// Ağ / VPN / Tailscale geçiş takibi (Split-DNS otomatik yenileme)
	netChanges    int
	lastNetChange time.Time
	lastNetReason string

	cache  *dnsCache
	sf     *flightGroup
	top    *topCounter
	tstats *timeStats

	qlog *queryLog
	blk  *blockList
	wlt  *blockList

	// testler için filtresiz çözümleyici kancası (nil ise exchangeUnfiltered varsayılanı çalışır)
	unfilteredFn func(*dns.Msg) (*dns.Msg, error)
}

func NewApp() *App {
	cfg := loadConfig()
	a := &App{
		cfg:    cfg,
		doh:    newDoHClient(cfg.Upstream, cfg.Bootstrap),
		since:  time.Now(),
		cache:  newDNSCache(),
		sf:     newFlightGroup(),
		top:    newTopCounter(),
		tstats: newTimeStats(),
		qlog:   newQueryLog(200),
		blk:    newBlockList(blocklistPath()),
		wlt:    newBlockList(whitelistPath()),
	}
	a.enabled, _ = platformEnabled(cfg)
	return a
}

// exchangeUnfiltered: izin listesindeki (whitelist) alan adlarını AdGuard/upstream
// filtresini atlayarak şifreli filtresiz DoH (1.1.1.1 / 9.9.9.9) veya yedek olarak
// yerel bootstrap DNS üzerinden çözer.
func (a *App) exchangeUnfiltered(r *dns.Msg) (*dns.Msg, error) {
	if a.unfilteredFn != nil {
		return a.unfilteredFn(r)
	}
	var lastErr error
	for _, ep := range []string{"https://1.1.1.1/dns-query", "https://9.9.9.9/dns-query"} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		resp, err := exchangeDoHEndpoint(ctx, ep, r)
		cancel()
		if err == nil && resp != nil {
			return resp, nil
		}
		lastErr = err
	}
	// Harici DoH güvenlik duvarında engelliyse yerel bootstrap DNS'e düş
	cfg := a.Config()
	target := firstBootstrapUDP(cfg.Bootstrap)
	if target == "" {
		target = platformDetectedLocalDNS(cfg)
	}
	if target != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		resp, err := exchangeDirectDNS(ctx, target, r, 2*time.Second)
		cancel()
		if err == nil && resp != nil {
			return resp, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("filtresiz DNS sunucusuna ulaşılamadı")
	}
	return nil, lastErr
}

// ---- proxy ----

func (a *App) handle(w dns.ResponseWriter, r *dns.Msg) {
	if len(r.Question) == 0 {
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeFormatError)
		_ = w.WriteMsg(m)
		return
	}
	q := r.Question[0]
	start := time.Now()

	// LAN modu: izinli olmayan istemcilere cevap verme.
	if !a.clientAllowed(w.RemoteAddr()) {
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeRefused)
		_ = w.WriteMsg(m)
		return
	}

	// Geçici duraklatma aktifse: filtreleme ve önbellek atlanır (Split-DNS çalışmaya devam eder).
	if a.IsPaused() {
		if splitResp, splitSrc := a.trySplitDNS(r, q); splitResp != nil {
			out := splitResp.Copy()
			out.Id = r.Id
			a.mu.Lock()
			a.queries++
			a.lastErr = ""
			a.mu.Unlock()
			a.tstats.record(start, false)
			a.logQueryRaw(q, false, splitSrc, start)
			_ = w.WriteMsg(out)
			return
		}
		resp, err := a.sf.Do("pause:"+cacheKey(q), func() (*dns.Msg, error) {
			return a.exchangeUnfiltered(r)
		})
		if err != nil {
			a.mu.Lock()
			a.lastErr = err.Error()
			a.queries++
			a.mu.Unlock()
			a.tstats.record(start, false)
			a.logQuery(q, nil, "hata", start)
			m := new(dns.Msg)
			m.SetRcode(r, dns.RcodeServerFailure)
			_ = w.WriteMsg(m)
			return
		}
		out := resp.Copy()
		out.Id = r.Id
		a.mu.Lock()
		a.queries++
		a.lastErr = ""
		a.mu.Unlock()
		a.tstats.record(start, false)
		a.logQueryRaw(q, false, "duraklatıldı", start)
		_ = w.WriteMsg(out)
		return
	}

	// Yerel izin listesi (izin.txt): hem kara listeyi hem AdGuard/upstream filtresini atlar.
	if a.wlt != nil && a.wlt.matches(q.Name) {
		if splitResp, splitSrc := a.trySplitDNS(r, q); splitResp != nil {
			out := splitResp.Copy()
			out.Id = r.Id
			a.mu.Lock()
			a.queries++
			a.lastErr = ""
			a.mu.Unlock()
			a.tstats.record(start, false)
			a.logQueryRaw(q, false, splitSrc, start)
			_ = w.WriteMsg(out)
			return
		}
		if cached, ok := a.cache.get(q); ok {
			cached.Id = r.Id
			a.mu.Lock()
			a.queries++
			a.lastErr = ""
			a.mu.Unlock()
			a.tstats.record(start, false)
			a.logQueryRaw(q, false, "izin (önbellek)", start)
			_ = w.WriteMsg(cached)
			return
		}
		resp, err := a.sf.Do("wlt:"+cacheKey(q), func() (*dns.Msg, error) {
			m, err := a.exchangeUnfiltered(r)
			if err != nil {
				return nil, err
			}
			a.cache.put(q, m)
			return m, nil
		})
		if err != nil {
			a.mu.Lock()
			a.lastErr = err.Error()
			a.queries++
			a.mu.Unlock()
			a.tstats.record(start, false)
			a.logQuery(q, nil, "hata", start)
			m := new(dns.Msg)
			m.SetRcode(r, dns.RcodeServerFailure)
			_ = w.WriteMsg(m)
			return
		}
		out := resp.Copy()
		out.Id = r.Id
		a.mu.Lock()
		a.queries++
		a.lastErr = ""
		a.mu.Unlock()
		a.tstats.record(start, false)
		a.logQueryRaw(q, false, "izin", start)
		_ = w.WriteMsg(out)
		return
	}

	// Yerel kara liste (kural.txt): kendisi ya da alt alan adı.
	if a.blk != nil && a.blk.matches(q.Name) {
		m := a.localBlockResponse(r, q)
		a.count(q, m)
		a.logQuery(q, m, "kural", start)
		_ = w.WriteMsg(m)
		return
	}

	// Split-DNS: Tailscale MagicDNS (*.ts.net) ve yerel/kurumsal iç alan adları.
	if splitResp, splitSrc := a.trySplitDNS(r, q); splitResp != nil {
		out := splitResp.Copy()
		out.Id = r.Id
		a.mu.Lock()
		a.queries++
		a.lastErr = ""
		a.mu.Unlock()
		a.tstats.record(start, false)
		a.logQueryRaw(q, false, splitSrc, start)
		_ = w.WriteMsg(out)
		return
	}

	if cached, ok := a.cache.get(q); ok {
		cached.Id = r.Id
		a.count(q, cached)
		a.logQuery(q, cached, "önbellek", start)
		_ = w.WriteMsg(cached)
		return
	}

	resp, err := a.sf.Do(cacheKey(q), func() (*dns.Msg, error) {
		m, err := a.doh.exchange(r)
		if err != nil {
			return nil, err
		}
		a.cache.put(q, m)
		return m, nil
	})
	if err != nil {
		a.mu.Lock()
		a.lastErr = err.Error()
		a.queries++
		a.mu.Unlock()
		a.tstats.record(start, false)
		a.logQuery(q, nil, "hata", start)
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeServerFailure)
		_ = w.WriteMsg(m)
		return
	}
	out := resp.Copy()
	out.Id = r.Id
	a.count(q, out)
	a.logQuery(q, out, a.doh.proto(), start)
	_ = w.WriteMsg(out)
}

// localBlockResponse: yerel kural isabeti — A için 0.0.0.0, AAAA için ::, diğer tipler NXDOMAIN.
func (a *App) localBlockResponse(r *dns.Msg, q dns.Question) *dns.Msg {
	m := new(dns.Msg)
	m.SetReply(r)
	m.RecursionAvailable = true
	switch q.Qtype {
	case dns.TypeA:
		m.Answer = append(m.Answer, &dns.A{
			Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
			A:   net.IPv4zero,
		})
	case dns.TypeAAAA:
		m.Answer = append(m.Answer, &dns.AAAA{
			Hdr:  dns.RR_Header{Name: q.Name, Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 60},
			AAAA: net.IPv6zero,
		})
	default:
		m.Rcode = dns.RcodeNameError
	}
	return m
}

func (a *App) logQuery(q dns.Question, m *dns.Msg, source string, start time.Time) {
	blocked := m != nil && isBlocked(m)
	a.logQueryRaw(q, blocked, source, start)
}

func (a *App) logQueryRaw(q dns.Question, blocked bool, source string, start time.Time) {
	if a.qlog == nil {
		return
	}
	e := QEntry{
		Time:    start,
		Name:    q.Name,
		Type:    dns.TypeToString[q.Qtype],
		Blocked: blocked,
		Source:  source,
		Ms:      time.Since(start).Milliseconds(),
	}
	if e.Type == "" {
		e.Type = fmt.Sprintf("T%d", q.Qtype)
	}
	a.qlog.add(e)
}

// ---- LAN erişim denetimi ----

func remoteIP(addr net.Addr) netip.Addr {
	switch v := addr.(type) {
	case *net.UDPAddr:
		if v == nil {
			return netip.Addr{}
		}
		if a, ok := netip.AddrFromSlice(v.IP); ok {
			return a.Unmap()
		}
	case *net.TCPAddr:
		if v == nil {
			return netip.Addr{}
		}
		if a, ok := netip.AddrFromSlice(v.IP); ok {
			return a.Unmap()
		}
	}
	return netip.Addr{}
}

func (a *App) clientAllowed(addr net.Addr) bool {
	cfg := a.Config()
	if !cfg.LAN {
		return true // yalnız loopback dinleniyor
	}
	ip := remoteIP(addr)
	if !ip.IsValid() {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	for _, n := range allowNets(cfg.LANAllow) {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// allowNets: "lan_allow" CIDR listesi; boşsa özel ağlar.
func allowNets(list string) []netip.Prefix {
	if strings.TrimSpace(list) == "" {
		list = "192.168.0.0/16,10.0.0.0/8,172.16.0.0/12,100.64.0.0/10,169.254.0.0/16"
	}
	var out []netip.Prefix
	for _, f := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !strings.Contains(f, "/") {
			if ip, err := netip.ParseAddr(f); err == nil {
				bits := 32
				if ip.Is6() {
					bits = 128
				}
				out = append(out, netip.PrefixFrom(ip.Unmap(), bits))
			}
			continue
		}
		if p, err := netip.ParsePrefix(f); err == nil {
			out = append(out, p.Masked())
		}
	}
	return out
}

// count: sayaçlar + saatlik/günlük kovalar + "en çok engellenen" listesi.
func (a *App) count(q dns.Question, m *dns.Msg) {
	blocked := isBlocked(m)
	a.mu.Lock()
	a.queries++
	if blocked {
		a.blocked++
	}
	a.lastErr = ""
	a.mu.Unlock()
	a.tstats.record(time.Now(), blocked)
	if blocked && a.top != nil {
		a.top.inc(q.Name)
	}
}

// isBlocked: filtre cevabı mı? (NXDOMAIN ya da 0.0.0.0 / :: adresi)
func isBlocked(m *dns.Msg) bool {
	if m.Rcode == dns.RcodeNameError {
		return true
	}
	for _, rr := range m.Answer {
		switch v := rr.(type) {
		case *dns.A:
			if v.A.Equal(net.IPv4zero) {
				return true
			}
		case *dns.AAAA:
			if v.AAAA.Equal(net.IPv6zero) {
				return true
			}
		}
	}
	return false
}

func (a *App) startServer() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running {
		return nil
	}
	listen := a.cfg.Listen
	dualStack := a.cfg.LAN && runtime.GOOS == "windows"
	if dualStack {
		// Windows LAN: tek soket tüm arayüzlerde (yerel loopback + LAN).
		listen = ":53"
	}
	a.udp = &dns.Server{Addr: listen, Net: "udp", Handler: dns.HandlerFunc(a.handle)}
	a.tcp = &dns.Server{Addr: listen, Net: "tcp", Handler: dns.HandlerFunc(a.handle)}
	servers := []*dns.Server{a.udp, a.tcp}
	if !dualStack {
		// Windows: adaptörün IPv6 DNS'i ::1'e bakar; aynı portu IPv6 loopback'te de dinle.
		if alt := ipv6LoopbackAddr(listen); alt != "" {
			u := &dns.Server{Addr: alt, Net: "udp", Handler: dns.HandlerFunc(a.handle)}
			t := &dns.Server{Addr: alt, Net: "tcp", Handler: dns.HandlerFunc(a.handle)}
			a.extra = append(a.extra, u, t)
			servers = append(servers, u, t)
		}
	}
	if a.cfg.LAN && !dualStack {
		// LAN istemcileri için 0.0.0.0:53 (Linux'ta yerel nft yönlendirmesi
		// 127.0.0.1:<listen> üzerinde kalmaya devam eder).
		u := &dns.Server{Addr: ":53", Net: "udp", Handler: dns.HandlerFunc(a.handle)}
		t := &dns.Server{Addr: ":53", Net: "tcp", Handler: dns.HandlerFunc(a.handle)}
		a.extra = append(a.extra, u, t)
		servers = append(servers, u, t)
	}
	started := make(chan struct{}, len(servers))
	for _, s := range servers {
		s := s
		s.NotifyStartedFunc = func() {
			started <- struct{}{}
		}
		go func() {
			if err := s.ListenAndServe(); err != nil {
				a.setErr(fmt.Sprintf("%s (%s): %v", s.Net, s.Addr, err))
			}
		}()
	}
	deadline := time.After(1500 * time.Millisecond)
	ready := 0
	for ready < len(servers) {
		select {
		case <-started:
			ready++
		case <-deadline:
			ready = len(servers)
		}
	}
	a.running = true
	return nil
}

func (a *App) stopServer() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.udp != nil {
		_ = a.udp.Shutdown()
	}
	if a.tcp != nil {
		_ = a.tcp.Shutdown()
	}
	for _, s := range a.extra {
		_ = s.Shutdown()
	}
	a.extra = nil
	a.running = false
}

func (a *App) setErr(s string) {
	a.mu.Lock()
	a.lastErr = s
	a.mu.Unlock()
}

// ---- ölçüm ----

func dnsAsk(addr, name string, timeout time.Duration) (*dns.Msg, error) {
	if !strings.Contains(addr, ":") {
		addr = net.JoinHostPort(addr, "53")
	}
	c := &dns.Client{Timeout: timeout}
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), dns.TypeA)
	m.RecursionDesired = true
	r, _, err := c.Exchange(m, addr)
	return r, err
}

// probeProxy: yerel proxy gerçekten cevap veriyor mu?
func (a *App) probeProxy() bool {
	a.mu.Lock()
	addr := a.cfg.Listen
	a.mu.Unlock()
	r, err := dnsAsk(addr, "example.com", 3*time.Second)
	ok := err == nil && r != nil && len(r.Answer) > 0
	a.mu.Lock()
	a.proxyOK = ok
	a.mu.Unlock()
	return ok
}

// ProbeBlocked: engelleme gerçekten çalışıyor mu (doubleclick → 0.0.0.0)?
func (a *App) ProbeBlocked() (bool, string) {
	a.mu.Lock()
	addr, up := a.cfg.Listen, a.cfg.Upstream
	a.mu.Unlock()
	if up == "" {
		return false, "DoH adresi tanımlı değil"
	}
	r, err := dnsAsk(addr, "doubleclick.net", 3*time.Second)
	if err != nil {
		return false, err.Error()
	}
	if isBlocked(r) {
		return true, "doubleclick.net engelli"
	}
	return false, "proxy cevap veriyor ama filtre yok (upstream?)"
}

// ---- durum ----

func (a *App) refresh() string {
	// nft sorgusu sudo gerektirir: en fazla 20 sn'de bir ölç, arada önbelleği kullan.
	a.mu.Lock()
	due := a.platformChecked.IsZero() || time.Since(a.platformChecked) > 20*time.Second
	cfg := a.cfg
	a.mu.Unlock()
	if due {
		if en, err := platformEnabled(cfg); err == nil {
			a.mu.Lock()
			a.enabled = en
			a.platformChecked = time.Now()
			a.mu.Unlock()
		}
	}
	a.probeProxy()
	return a.StateText()
}

func formatCountdown(sec int64) string {
	if sec <= 0 {
		return "00:00"
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func (a *App) isPausedLocked() bool {
	return !a.pauseUntil.IsZero() && time.Now().Before(a.pauseUntil)
}

func (a *App) clearPauseLocked() {
	if a.pauseTimer != nil {
		a.pauseTimer.Stop()
		a.pauseTimer = nil
	}
	a.pauseUntil = time.Time{}
}

// Pause: filtrelemeyi belirli bir süre için geçici olarak duraklatır.
// Sistem yönlendirmesine veya UAC/sudo'ya dokunmadan sorgular şifreli filtresiz DNS'ten geçer;
// süre bitince koruma otomatik olarak devam eder.
func (a *App) Pause(d time.Duration) error {
	if d <= 0 {
		return fmt.Errorf("geçersiz duraklatma süresi")
	}
	a.mu.Lock()
	if !a.enabled {
		a.mu.Unlock()
		return fmt.Errorf("koruma zaten kapalı")
	}
	a.clearPauseLocked()
	until := time.Now().Add(d)
	a.pauseUntil = until
	a.pauseTimer = time.AfterFunc(d, func() {
		a.mu.Lock()
		// Başka bir Pause/Resume çağrısı zamanlayıcıyı değiştirmediyse sonlandır.
		if !a.pauseUntil.Equal(until) {
			a.mu.Unlock()
			return
		}
		a.pauseUntil = time.Time{}
		a.pauseTimer = nil
		a.mu.Unlock()
		a.ClearCache()
		notify("dnsguard", "Geçici duraklatma sona erdi — koruma yeniden etkin")
	})
	a.mu.Unlock()
	return nil
}

// Resume: geçici duraklatmayı hemen bitirir ve korumaya geri döner.
func (a *App) Resume() {
	a.mu.Lock()
	wasPaused := a.isPausedLocked()
	a.clearPauseLocked()
	a.mu.Unlock()
	if wasPaused {
		a.ClearCache()
	}
}

func (a *App) IsPaused() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.isPausedLocked()
}

func (a *App) PauseRemaining() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.isPausedLocked() {
		return 0
	}
	rem := int64(time.Until(a.pauseUntil).Round(time.Second).Seconds())
	if rem < 1 {
		rem = 1
	}
	return rem
}

func (a *App) PauseUntil() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.isPausedLocked() {
		return time.Time{}
	}
	return a.pauseUntil
}

// RefreshSplitDNS: ağ/VPN/Tailscale geçişi sonrası DNS önbelleğini ve upstream IP önbelleğini tazeler.
func (a *App) RefreshSplitDNS(reason string) {
	cfg := a.Config()
	platformRefreshLocalDNS(cfg)
	a.ClearCache()
	if a.doh != nil {
		a.doh.resetHosts()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		a.doh.prime(ctx)
		cancel()
	}
	a.mu.Lock()
	a.netChanges++
	a.lastNetChange = time.Now()
	a.lastNetReason = reason
	a.mu.Unlock()
}

func (a *App) NetworkStatus() (changes int, last time.Time, reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.netChanges, a.lastNetChange, a.lastNetReason
}

// networkWatcher: ağ arayüzleri, VPN/Tailscale veya resolv.conf değiştiğinde
// Split-DNS ve upstream IP önbelleğini otomatik yeniler.
func (a *App) networkWatcher() {
	prev := networkFingerprint(a.Config())
	for {
		time.Sleep(6 * time.Second)
		cur := networkFingerprint(a.Config())
		if cur == "" || cur == prev {
			continue
		}
		prev = cur
		a.RefreshSplitDNS("ağ/VPN değişimi")
	}
}

// RuntimeFlags: running/enabled alanlarını kilit altında okur (data race önler).
func (a *App) RuntimeFlags() (running, enabled bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.running, a.enabled
}

// TriggerAsyncRefresh: /api/state çağrısını 3 sn DNS/sudo beklemesiyle dondurmadan
// arka planda en fazla 10 saniyede bir durum yenilemesi başlatır.
func (a *App) TriggerAsyncRefresh() {
	a.mu.Lock()
	if a.refreshInFlight || (!a.lastRefreshAt.IsZero() && time.Since(a.lastRefreshAt) < 10*time.Second) {
		a.mu.Unlock()
		return
	}
	a.refreshInFlight = true
	a.mu.Unlock()
	go func() {
		defer func() {
			a.mu.Lock()
			a.refreshInFlight = false
			a.lastRefreshAt = time.Now()
			a.mu.Unlock()
		}()
		a.refresh()
	}()
}

func (a *App) StateText() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case !a.running:
		return "KAPALI (proxy durdu)"
	case a.enabled && a.isPausedLocked():
		rem := int64(time.Until(a.pauseUntil).Round(time.Second).Seconds())
		if rem < 1 {
			rem = 1
		}
		return "DURAKLATILDI (" + formatCountdown(rem) + ")"
	case a.enabled && !a.proxyOK:
		return "AÇIK (proxy sorunlu)"
	case a.enabled:
		return "AÇIK"
	default:
		return "KAPALI"
	}
}

func (a *App) IsOn() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.running && a.enabled
}

func (a *App) GetStats() Stats {
	a.mu.Lock()
	s := Stats{Queries: a.queries, Blocked: a.blocked, Since: a.since}
	a.mu.Unlock()
	if a.tstats != nil {
		s.HourQueries, s.HourBlocked, s.DayQueries, s.DayBlocked = a.tstats.snapshot(time.Now())
	}
	if a.top != nil {
		s.Top = a.top.Top(10)
	}
	return s
}

func (a *App) Config() Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

func (a *App) LastError() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastErr
}

// SetAutoOn: "açılışta aç" tercihini config'e yazar (proxy'yi yeniden başlatmaz).
func (a *App) SetAutoOn(on bool) error {
	a.mu.Lock()
	a.cfg.AutoOn = on
	cfg := a.cfg
	a.mu.Unlock()
	return saveConfig(cfg)
}

// Summary: ağ beklemeden hızlı özet — tepsi menüsü ve bildirim için.
func (a *App) Summary() string {
	st := a.StateText()
	s := a.GetStats()
	cfg := a.Config()
	return fmt.Sprintf("%s · %d sorgu / %d engel · upstream %s", st, s.Queries, s.Blocked, pf(cfg.Upstream))
}

// Diag() []string
func (a *App) Diag() []string {
	cfg := a.Config()
	a.refresh()
	st := a.StateText()
	proxyOK, pmsg := a.TestCfg(cfg)
	blocked, bmsg := a.ProbeBlocked()
	en, _ := platformEnabled(cfg)
	autostart := platformAutostart()
	stats := a.GetStats()
	netCnt, netAt, netReason := a.NetworkStatus()
	netSummary := "henüz yok"
	if netCnt > 0 {
		netSummary = fmt.Sprintf("%d kez (son: %s · %s)", netCnt, netAt.Format("15:04:05"), netReason)
	}
	localDNS := firstBootstrapUDP(cfg.Bootstrap)
	if localDNS == "" {
		localDNS = platformDetectedLocalDNS(cfg)
	}
	hPct := 0.0
	if stats.HourQueries > 0 {
		hPct = float64(stats.HourBlocked) * 100 / float64(stats.HourQueries)
	}
	dPct := 0.0
	if stats.DayQueries > 0 {
		dPct = float64(stats.DayBlocked) * 100 / float64(stats.DayQueries)
	}
	return []string{
		fmt.Sprintf("sürüm         : %s", Version),
		fmt.Sprintf("engelleme     : %s", st),
		fmt.Sprintf("proxy         : %s", pf(cfg.Listen)),
		fmt.Sprintf("proxy cevap   : %s (%s)", evetHayir(proxyOK), pmsg),
		fmt.Sprintf("filtre        : %s (%s)", evetHayir(blocked), bmsg),
		fmt.Sprintf("yönlendirme   : %s", evetHayir(en)),
		fmt.Sprintf("upstream      : %s (%s)", cfg.Upstream, strings.ToUpper(upstreamProto(cfg.Upstream))),
		fmt.Sprintf("bootstrap     : %s", pf(cfg.Bootstrap)),
		fmt.Sprintf("yerel DNS     : %s", pf(localDNS)),
		fmt.Sprintf("yerel alanlar : %s", pf(cfg.LocalDomains)),
		fmt.Sprintf("ağ yenileme   : %s", netSummary),
		fmt.Sprintf("açılışta açık : %s", evetHayir(autostart)),
		fmt.Sprintf("yerel kural   : %d (%s)", a.BlocklistCount(), blocklistPath()),
		fmt.Sprintf("izin listesi  : %d (%s)", a.WhitelistCount(), whitelistPath()),
		fmt.Sprintf("önbellek      : %d kayıt", a.CacheSize()),
		fmt.Sprintf("LAN modu      : %s", evetHayir(cfg.LAN)),
		fmt.Sprintf("sorgu/engel   : %d / %d (1sa: %d/%d %%%.1f · 24sa: %d/%d %%%.1f)",
			stats.Queries, stats.Blocked,
			stats.HourBlocked, stats.HourQueries, hPct,
			stats.DayBlocked, stats.DayQueries, dPct),
		fmt.Sprintf("son hata      : %s", nz(a.LastError())),
	}
}

func pf(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func nz(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func evetHayir(b bool) string {
	if b {
		return "evet"
	}
	return "HAYIR"
}

// TestCfg: verilen konfigürasyonun upstream'i cevap veriyor mu?
func (a *App) TestCfg(cfg Config) (bool, string) {
	c := newDoHClient(cfg.Upstream, cfg.Bootstrap)
	m := new(dns.Msg)
	m.SetQuestion("example.com.", dns.TypeA)
	resp, err := c.exchange(m)
	if err != nil {
		return false, err.Error()
	}
	if len(resp.Answer) == 0 {
		return false, "cevap boş"
	}
	return true, fmt.Sprintf("%d kayıt", len(resp.Answer))
}

func (a *App) Test() (bool, string) {
	ok, msg := a.TestCfg(a.Config())
	if !ok {
		return false, msg
	}
	if !a.probeProxy() {
		return true, "upstream OK, proxy kapalı"
	}
	return true, "proxy " + msg
}

// ---- aç / kapat ----

func (a *App) Enable() error {
	cfg := a.Config()
	if cfg.Upstream == "" {
		return fmt.Errorf("önce ayarlardan DoH / DoT adresi girin")
	}
	if err := a.startServer(); err != nil {
		return err
	}
	// Yönlendirme açılmadan önce DoH/DoT sunucusunun IP'sini önbelleğe al.
	pctx, pcancel := context.WithTimeout(context.Background(), 5*time.Second)
	a.doh.prime(pctx)
	pcancel()

	if ok, msg := a.Test(); !ok {
		return fmt.Errorf("proxy cevap vermiyor: %s", msg)
	}
	if err := platformEnable(cfg); err != nil {
		a.setErr("yönlendirme: " + err.Error())
		return err
	}
	a.mu.Lock()
	a.enabled = true
	a.clearPauseLocked()
	a.mu.Unlock()
	return nil
}

func (a *App) Disable() error {
	err := platformDisable(a.Config())
	a.mu.Lock()
	a.enabled = false
	a.clearPauseLocked()
	a.mu.Unlock()
	return err
}

// Restart: proxy sunucusunu ve (açıksa) yönlendirmeyi tazeler.
func (a *App) Restart() error {
	wasOn := a.IsOn()
	a.stopServer()
	time.Sleep(300 * time.Millisecond)
	if err := a.startServer(); err != nil {
		return err
	}
	if wasOn {
		if err := platformDisable(a.Config()); err == nil {
			if err := platformEnable(a.Config()); err != nil {
				return err
			}
		}
	}
	a.refresh()
	return nil
}

func (a *App) ClearCache() {
	if a.cache != nil {
		a.cache.clear()
	}
}

func (a *App) CacheSize() int {
	if a.cache == nil {
		return 0
	}
	return a.cache.size()
}

// SetConfig: ayarları kaydeder, gerekirse proxy'yi yeniden başlatır.
func (a *App) SetConfig(in Config) error {
	wasOn := a.IsOn()
	a.mu.Lock()
	a.cfg = in
	a.doh = newDoHClient(in.Upstream, in.Bootstrap)
	a.mu.Unlock()
	a.ClearCache()
	if err := saveConfig(in); err != nil {
		return err
	}
	a.stopServer()
	time.Sleep(200 * time.Millisecond)
	if err := a.startServer(); err != nil {
		return err
	}
	if wasOn {
		if err := a.Enable(); err != nil {
			return err
		}
	}
	return nil
}

// AutoEnable: açılışta engellemeyi açar; ağ/proxy henüz hazır değilse birkaç kez dener.
func (a *App) AutoEnable() {
	for i := 0; i < 6; i++ {
		if a.IsOn() {
			return
		}
		if err := a.Enable(); err == nil {
			return
		} else {
			a.setErr("otomatik açma: " + err.Error())
		}
		time.Sleep(time.Duration(2+i) * time.Second)
	}
}

// Watchdog: proxy düştüyse ve engelleme açıksa interneti kör bırakma.
func (a *App) watchdog() {
	fails := 0
	for {
		time.Sleep(30 * time.Second)
		a.refresh()
		if !a.IsOn() {
			fails = 0
			continue
		}
		if a.proxyOK {
			fails = 0
			continue
		}
		fails++
		if fails == 2 {
			_ = a.Restart()
		}
		if fails >= 5 {
			_ = a.Disable()
			a.setErr("proxy 5 kez cevapsız: engelleme kapatıldı (internet çalışsın diye)")
			fails = 0
		}
	}
}
