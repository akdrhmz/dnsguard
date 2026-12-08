package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/miekg/dns"
)

// dohClient, DoH (RFC 8484) üzerinden sorgu atar.
type dohClient struct {
	upstream string
	http     *http.Client
}

func newDoHClient(upstream, bootstrap string) *dohClient {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if bootstrap != "" {
		// DoH sunucusunun adını bootstrap DNS ile çöz (sistem DNS'ine bağımlı kalma)
		host, port, err := net.SplitHostPort(bootstrap)
		if err != nil {
			host, port = bootstrap, "53"
		}
		dialer.Resolver = &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
				d := net.Dialer{Timeout: 5 * time.Second}
				return d.DialContext(ctx, "udp", net.JoinHostPort(host, port))
			},
		}
	}
	tr := &http.Transport{
		DialContext:         dialer.DialContext,
		ForceAttemptHTTP2:   true,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		MaxIdleConns:        10,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &dohClient{upstream: upstream, http: &http.Client{Timeout: 12 * time.Second, Transport: tr}}
}

func (c *dohClient) exchange(m *dns.Msg) (*dns.Msg, error) {
	if c.upstream == "" {
		return nil, fmt.Errorf("DoH adresi tanımlı değil")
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
