//go:build linux

package main

import "syscall"

// bootstrapDSCP: DSCP CS1 (8 << 2 = 0x20).
// Linux nftables kuralı yalnız dnsguard'ın kendi UID'sinden çıkıp bu DSCP
// işaretiyle giden bootstrap ve yerel/Tailscale split-DNS paketlerini
// yönlendirmeden muaf tutar; root (CAP_NET_ADMIN) gerektirmez ve döngüyü
// kesin olarak önler.
const bootstrapDSCP = 0x20

func tagBootstrapSocket(network, _ string, c syscall.RawConn) error {
	var sockErr error
	err := c.Control(func(fd uintptr) {
		switch network {
		case "udp6", "tcp6":
			sockErr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IPV6, syscall.IPV6_TCLASS, bootstrapDSCP)
		default:
			// Dual-stack ("udp"/"tcp") soketlerde önce IPv4 IP_TOS dene,
			// gerekirse IPv6 TCLASS de uygula (hata ölümcül değil).
			if e4 := syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_TOS, bootstrapDSCP); e4 != nil {
				sockErr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IPV6, syscall.IPV6_TCLASS, bootstrapDSCP)
			}
		}
	})
	if err != nil {
		return err
	}
	return sockErr
}
