package main

// Yerel DNS önbelleği + tek-uçuş (singleflight) + "en çok engellenen" sayacı.
// Amaç: her sorguyu DoH'a göndermek yerine TTL süresince yerelde yanıtlamak.

import (
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

const (
	cacheMaxTTL  = time.Hour
	cacheMaxSize = 5000
	topMaxKeys   = 2000
)

type cacheEntry struct {
	msg *dns.Msg
	exp time.Time
}

type dnsCache struct {
	mu sync.Mutex
	m  map[string]cacheEntry
}

func newDNSCache() *dnsCache { return &dnsCache{m: make(map[string]cacheEntry)} }

func (c *dnsCache) clear() {
	c.mu.Lock()
	c.m = make(map[string]cacheEntry)
	c.mu.Unlock()
}

func (c *dnsCache) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.m)
}

func cacheKey(q dns.Question) string {
	return strings.ToLower(q.Name) + "|" + dns.TypeToString[q.Qtype] + "|" + dns.ClassToString[q.Qclass]
}

func (c *dnsCache) get(q dns.Question) (*dns.Msg, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[cacheKey(q)]
	if !ok {
		return nil, false
	}
	if time.Now().After(e.exp) {
		delete(c.m, cacheKey(q))
		return nil, false
	}
	return e.msg.Copy(), true
}

// put: TTL'i kayıtların en küçüğünden alır; TTL 0 ise önbelleklemez.
func (c *dnsCache) put(q dns.Question, m *dns.Msg) {
	if m == nil || (m.Rcode != dns.RcodeSuccess && m.Rcode != dns.RcodeNameError) {
		return
	}
	ttl := minTTL(m)
	if ttl <= 0 {
		return
	}
	if ttl > cacheMaxTTL {
		ttl = cacheMaxTTL
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= cacheMaxSize {
		c.purgeLocked()
	}
	c.m[cacheKey(q)] = cacheEntry{msg: m.Copy(), exp: time.Now().Add(ttl)}
}

func (c *dnsCache) purgeLocked() {
	now := time.Now()
	for k, e := range c.m {
		if now.After(e.exp) {
			delete(c.m, k)
		}
	}
	if len(c.m) >= cacheMaxSize { // hâlâ dolu: en eski yarıyı at
		n := 0
		for k := range c.m {
			delete(c.m, k)
			if n++; n >= cacheMaxSize/2 {
				break
			}
		}
	}
}

func minTTL(m *dns.Msg) time.Duration {
	min := uint32(0)
	first := true
	walk := func(rrs []dns.RR) {
		for _, rr := range rrs {
			h := rr.Header()
			if h.Rrtype == dns.TypeOPT {
				continue
			}
			if first || h.Ttl < min {
				min = h.Ttl
				first = false
			}
		}
	}
	walk(m.Answer)
	walk(m.Ns)
	walk(m.Extra)
	if first {
		return 0
	}
	return time.Duration(min) * time.Second
}

// ---- tek uçuş: aynı sorgu için tek DoH isteği ----

type flightCall struct {
	wg  sync.WaitGroup
	val *dns.Msg
	err error
}

type flightGroup struct {
	mu sync.Mutex
	m  map[string]*flightCall
}

func newFlightGroup() *flightGroup { return &flightGroup{m: make(map[string]*flightCall)} }

func (g *flightGroup) Do(key string, fn func() (*dns.Msg, error)) (*dns.Msg, error) {
	g.mu.Lock()
	if c, ok := g.m[key]; ok {
		g.mu.Unlock()
		c.wg.Wait()
		return c.val, c.err
	}
	c := &flightCall{}
	c.wg.Add(1)
	g.m[key] = c
	g.mu.Unlock()

	c.val, c.err = fn()
	c.wg.Done()

	g.mu.Lock()
	delete(g.m, key)
	g.mu.Unlock()
	return c.val, c.err
}

// ---- en çok engellenen alan adları ----

type topCounter struct {
	mu sync.Mutex
	m  map[string]int
}

func newTopCounter() *topCounter { return &topCounter{m: make(map[string]int)} }

func (t *topCounter) inc(name string) {
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.m[name]; !ok && len(t.m) >= topMaxKeys {
		return
	}
	t.m[name]++
}

// Top: en çok engellenen ilk n alan adı.
func (t *topCounter) Top(n int) []KV {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]KV, 0, n)
	for k, v := range t.m {
		out = append(out, KV{Name: k, Count: v})
	}
	// küçük liste: basit seçim sıralaması yeter
	for i := 0; i < len(out) && i < n; i++ {
		max := i
		for j := i + 1; j < len(out); j++ {
			if out[j].Count > out[max].Count {
				max = j
			}
		}
		out[i], out[max] = out[max], out[i]
	}
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// ---- saatlik / günlük (son 60 dk & son 24 sa) istatistik kovaları ----

type countPair struct {
	queries int64
	blocked int64
}

type timeStats struct {
	mu      sync.Mutex
	minutes map[int64]countPair // key = unix / 60
	hours   map[int64]countPair // key = unix / 3600
}

func newTimeStats() *timeStats {
	return &timeStats{
		minutes: make(map[int64]countPair),
		hours:   make(map[int64]countPair),
	}
}

func (ts *timeStats) record(at time.Time, blocked bool) {
	if ts == nil {
		return
	}
	minKey := at.Unix() / 60
	hourKey := at.Unix() / 3600

	ts.mu.Lock()
	defer ts.mu.Unlock()

	mp := ts.minutes[minKey]
	mp.queries++
	if blocked {
		mp.blocked++
	}
	ts.minutes[minKey] = mp

	hp := ts.hours[hourKey]
	hp.queries++
	if blocked {
		hp.blocked++
	}
	ts.hours[hourKey] = hp

	if len(ts.minutes) > 120 {
		cutoff := minKey - 65
		for k := range ts.minutes {
			if k < cutoff {
				delete(ts.minutes, k)
			}
		}
	}
	if len(ts.hours) > 48 {
		cutoff := hourKey - 26
		for k := range ts.hours {
			if k < cutoff {
				delete(ts.hours, k)
			}
		}
	}
}

func (ts *timeStats) snapshot(now time.Time) (hourQ, hourB, dayQ, dayB int64) {
	if ts == nil {
		return 0, 0, 0, 0
	}
	nowMin := now.Unix() / 60
	nowHour := now.Unix() / 3600
	minStart := nowMin - 59
	hourStart := nowHour - 23

	ts.mu.Lock()
	defer ts.mu.Unlock()

	for k, p := range ts.minutes {
		if k >= minStart && k <= nowMin {
			hourQ += p.queries
			hourB += p.blocked
		} else if k < minStart-5 {
			delete(ts.minutes, k)
		}
	}
	for k, p := range ts.hours {
		if k >= hourStart && k <= nowHour {
			dayQ += p.queries
			dayB += p.blocked
		} else if k < hourStart-2 {
			delete(ts.hours, k)
		}
	}
	return hourQ, hourB, dayQ, dayB
}
