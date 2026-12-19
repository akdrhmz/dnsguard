package main

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// Version — uygulama sürümü (tepsi, panel ve --status çıktısında görünür).
// const değil: derlemede `-X main.Version=...` ile test sürümü verilebilsin.
var Version = "0.3.6"

type KV struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Stats struct {
	Queries int64     `json:"queries"`
	Blocked int64     `json:"blocked"`
	Since   time.Time `json:"since"`
	Top     []KV      `json:"top"`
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

	cache *dnsCache
	sf    *flightGroup
	top   *topCounter
}

func NewApp() *App {
	cfg := loadConfig()
	a := &App{
		cfg:   cfg,
		doh:   newDoHClient(cfg.Upstream, cfg.Bootstrap),
		since: time.Now(),
		cache: newDNSCache(),
		sf:    newFlightGroup(),
		top:   newTopCounter(),
	}
	a.enabled, _ = platformEnabled(cfg)
	return a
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

	if cached, ok := a.cache.get(q); ok {
		cached.Id = r.Id
		a.count(q, cached)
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
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeServerFailure)
		_ = w.WriteMsg(m)
		return
	}
	out := resp.Copy()
	out.Id = r.Id
	a.count(q, out)
	_ = w.WriteMsg(out)
}

// count: sayaçlar + "en çok engellenen" listesi.
func (a *App) count(q dns.Question, m *dns.Msg) {
	blocked := isBlocked(m)
	a.mu.Lock()
	a.queries++
	if blocked {
		a.blocked++
	}
	a.lastErr = ""
	a.mu.Unlock()
	if blocked {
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
	a.udp = &dns.Server{Addr: a.cfg.Listen, Net: "udp", Handler: dns.HandlerFunc(a.handle)}
	a.tcp = &dns.Server{Addr: a.cfg.Listen, Net: "tcp", Handler: dns.HandlerFunc(a.handle)}
	servers := []*dns.Server{a.udp, a.tcp}
	// Windows: adaptörün IPv6 DNS'i ::1'e bakabilir; 127.0.0.1 dinleyicisi ::1'e cevap vermez.
	if alt := ipv6LoopbackAddr(a.cfg.Listen); alt != "" {
		u := &dns.Server{Addr: alt, Net: "udp", Handler: dns.HandlerFunc(a.handle)}
		t := &dns.Server{Addr: alt, Net: "tcp", Handler: dns.HandlerFunc(a.handle)}
		a.extra = append(a.extra, u, t)
		servers = append(servers, u, t)
	}
	for _, s := range servers {
		s := s
		go func() {
			if err := s.ListenAndServe(); err != nil {
				a.setErr(fmt.Sprintf("%s: %v", s.Net, err))
			}
		}()
	}
	time.Sleep(300 * time.Millisecond)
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

func (a *App) StateText() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case !a.running:
		return "KAPALI (proxy durdu)"
	case a.enabled && !a.proxyOK:
		return "AÇIK (proxy sorunlu)"
	case a.enabled:
		return "AÇIK"
	default:
		return "KAPALI"
	}
}

func (a *App) IsOn() bool {
	return strings.HasPrefix(a.StateText(), "AÇIK")
}

func (a *App) GetStats() Stats {
	a.mu.Lock()
	s := Stats{Queries: a.queries, Blocked: a.blocked, Since: a.since}
	a.mu.Unlock()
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
	return []string{
		fmt.Sprintf("sürüm         : %s", Version),
		fmt.Sprintf("engelleme     : %s", st),
		fmt.Sprintf("proxy         : %s", pf(cfg.Listen)),
		fmt.Sprintf("proxy cevap   : %s (%s)", evetHayir(proxyOK), pmsg),
		fmt.Sprintf("filtre        : %s (%s)", evetHayir(blocked), bmsg),
		fmt.Sprintf("yönlendirme   : %s", evetHayir(en)),
		fmt.Sprintf("upstream      : %s", cfg.Upstream),
		fmt.Sprintf("bootstrap     : %s", cfg.Bootstrap),
		fmt.Sprintf("açılışta açık : %s", evetHayir(autostart)),
		fmt.Sprintf("sorgu/engel   : %d / %d", stats.Queries, stats.Blocked),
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
		return fmt.Errorf("önce ayarlardan DoH adresi girin")
	}
	if err := a.startServer(); err != nil {
		return err
	}
	if ok, msg := a.Test(); !ok {
		return fmt.Errorf("proxy cevap vermiyor: %s", msg)
	}
	if err := platformEnable(cfg); err != nil {
		a.setErr("yönlendirme: " + err.Error())
		return err
	}
	a.mu.Lock()
	a.enabled = true
	a.mu.Unlock()
	return nil
}

func (a *App) Disable() error {
	err := platformDisable(a.Config())
	a.mu.Lock()
	a.enabled = false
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

// SetConfig: ayarları kaydeder, gerekirse proxy'yi yeniden başlatır.
func (a *App) SetConfig(in Config) error {
	wasOn := a.IsOn()
	a.mu.Lock()
	a.cfg = in
	a.doh = newDoHClient(in.Upstream, in.Bootstrap)
	a.mu.Unlock()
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
