package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// ---- sorgu günlüğü ----

func (a *App) QueryLog() []QEntry {
	if a.qlog == nil {
		return nil
	}
	return a.qlog.list()
}

func (a *App) ClearQueryLog() {
	if a.qlog != nil {
		a.qlog.clear()
	}
}

// ---- yerel kara liste ----

func (a *App) BlocklistCount() int {
	if a.blk == nil {
		return 0
	}
	return a.blk.count()
}

func (a *App) BlocklistText() string {
	b, err := os.ReadFile(blocklistPath())
	if err != nil {
		return ""
	}
	return string(b)
}

func (a *App) SaveBlocklist(text string) error {
	p := blocklistPath()
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		return err
	}
	if !strings.HasSuffix(text, "\n") && text != "" {
		text += "\n"
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		return err
	}
	if a.blk != nil {
		a.blk.forceReload()
	}
	a.ClearCache()
	return nil
}

// AddBlockRule: tek bir alan adını kural.txt'ye ekler (zaten varsa tekrarlamaz).
func (a *App) AddBlockRule(raw string) (int, error) {
	parsed := parseBlockRules(raw)
	if len(parsed) == 0 {
		return a.BlocklistCount(), fmt.Errorf("geçerli bir alan adı girin")
	}
	domain := parsed[0]
	cur := a.BlocklistText()
	for _, existing := range parseBlockRules(cur) {
		if existing == domain {
			return a.BlocklistCount(), nil
		}
	}
	if cur != "" && !strings.HasSuffix(cur, "\n") {
		cur += "\n"
	}
	if err := a.SaveBlocklist(cur + domain + "\n"); err != nil {
		return a.BlocklistCount(), err
	}
	return a.BlocklistCount(), nil
}

// ---- --query tanısı ----

// ExplainQueryResult: tek sorgu için insan-okur tanı sonucu.
type ExplainQueryResult struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Source    string   `json:"source"` // "kural" | "doh" | "hata"
	Blocked   bool     `json:"blocked"`
	Rcode     string   `json:"rcode"`
	Addresses []string `json:"addresses"`
	Ms        int64    `json:"ms"`
	Error     string   `json:"error"`
}

func (a *App) ExplainQuery(name, typ string) ExplainQueryResult {
	name = strings.TrimSpace(strings.TrimSuffix(name, "."))
	res := ExplainQueryResult{Name: name, Type: typ, Addresses: []string{}}
	qtype, ok := dns.StringToType[strings.ToUpper(typ)]
	if !ok {
		qtype = dns.TypeA
		res.Type = "A"
	}
	if name == "" {
		res.Error = "alan adı boş"
		res.Source = "hata"
		return res
	}
	if a.blk.matches(name) {
		res.Source, res.Blocked = "kural", true
		switch qtype {
		case dns.TypeA:
			res.Addresses = []string{"0.0.0.0"}
		case dns.TypeAAAA:
			res.Addresses = []string{"::"}
		}
		res.Rcode = dns.RcodeToString[dns.RcodeNameError]
		if len(res.Addresses) > 0 {
			res.Rcode = dns.RcodeToString[dns.RcodeSuccess]
		}
		return res
	}
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), qtype)
	m.RecursionDesired = true
	start := time.Now()
	if splitResp, splitSrc := a.trySplitDNS(m, m.Question[0]); splitResp != nil {
		res.Ms = time.Since(start).Milliseconds()
		res.Source = splitSrc
		res.Rcode = dns.RcodeToString[splitResp.Rcode]
		for _, rr := range splitResp.Answer {
			switch v := rr.(type) {
			case *dns.A:
				res.Addresses = append(res.Addresses, v.A.String())
			case *dns.AAAA:
				res.Addresses = append(res.Addresses, v.AAAA.String())
			case *dns.CNAME:
				res.Addresses = append(res.Addresses, fmt.Sprintf("CNAME %s", v.Target))
			default:
				res.Addresses = append(res.Addresses, rr.String())
			}
		}
		return res
	}
	resp, err := a.doh.exchange(m)
	res.Ms = time.Since(start).Milliseconds()
	if err != nil {
		res.Source = "hata"
		res.Error = err.Error()
		return res
	}
	res.Source = "doh"
	res.Rcode = dns.RcodeToString[resp.Rcode]
	res.Blocked = isBlocked(resp)
	for _, rr := range resp.Answer {
		switch v := rr.(type) {
		case *dns.A:
			res.Addresses = append(res.Addresses, v.A.String())
		case *dns.AAAA:
			res.Addresses = append(res.Addresses, v.AAAA.String())
		case *dns.CNAME:
			res.Addresses = append(res.Addresses, fmt.Sprintf("CNAME %s", v.Target))
		default:
			res.Addresses = append(res.Addresses, rr.String())
		}
	}
	return res
}

// formatQueryLine: sorgu günlüğünün tek satırı (Qt / Win32 pencereleri ortak).
func formatQueryLine(e QEntry) string {
	flag := "geçti"
	if e.Blocked {
		flag = "ENGELLİ"
	}
	return fmt.Sprintf("%s  %-5s  %-42s %-8s %s (%d ms)",
		e.Time.Format("15:04:05"), e.Type, strings.TrimSuffix(e.Name, "."), flag, e.Source, e.Ms)
}
