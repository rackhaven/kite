package hub

import (
	"log"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

var privateRanges = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT, used by Tailscale
	netip.MustParsePrefix("fc00::/7"),
}

// isPrivateAddr reports whether ip is loopback or on a private network,
// where signing in over plain HTTP is still allowed.
func isPrivateAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	for _, p := range privateRanges {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Server) trusted(ip netip.Addr) bool {
	ip = ip.Unmap()
	for _, p := range s.cfg.TrustedProxies {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func peerAddr(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, _ := netip.ParseAddr(host)
	return a.Unmap()
}

// clientInfo returns the visitor's address and whether the request reached
// the hub over HTTPS. X-Forwarded-For and X-Forwarded-Proto are only
// believed from a trusted proxy, and the address taken is the rightmost one
// that is not itself a trusted proxy: entries further left were written by
// the client and can be forged.
func (s *Server) clientInfo(r *http.Request) (netip.Addr, bool) {
	peer := peerAddr(r)
	https := r.TLS != nil
	xff := r.Header.Get("X-Forwarded-For")
	if !s.trusted(peer) {
		if xff != "" {
			s.proxyWarn.Do(func() {
				log.Printf("requests arrive through a proxy that is not in TRUSTED_PROXIES (%s); sign-in limits will treat them as one address", peer)
			})
		}
		return peer, https
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		https = true
	}
	hops := strings.Split(xff, ",")
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		if !s.trusted(a) {
			return a.Unmap(), https
		}
	}
	return peer, https
}
