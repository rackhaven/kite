package hub

import (
	"crypto/tls"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func serverWithProxies(t *testing.T, proxies string) *Server {
	t.Helper()
	c, err := LoadConfig(nil, env(map[string]string{"AGENT_TOKEN": "tok", "TRUSTED_PROXIES": proxies}))
	if err != nil {
		t.Fatal(err)
	}
	return &Server{cfg: c}
}

func TestClientInfoDirect(t *testing.T) {
	s := serverWithProxies(t, "")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "198.51.100.7:5555"
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	r.Header.Set("X-Forwarded-Proto", "https")
	ip, https := s.clientInfo(r)
	if ip != netip.MustParseAddr("198.51.100.7") || https {
		t.Fatalf("got %v https=%v", ip, https)
	}
	r.TLS = &tls.ConnectionState{}
	if _, https := s.clientInfo(r); !https {
		t.Fatal("direct TLS not seen as https")
	}
}

// Review focus 4: a forged leftmost X-Forwarded-For entry must not be used.
func TestClientInfoTrustedProxyRightmostUntrusted(t *testing.T) {
	s := serverWithProxies(t, "172.20.0.0/16")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "172.20.0.5:5555"
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.9")
	if ip, _ := s.clientInfo(r); ip != netip.MustParseAddr("203.0.113.9") {
		t.Fatalf("got %v, want the rightmost untrusted entry", ip)
	}
	s = serverWithProxies(t, "172.20.0.0/16, 203.0.113.9")
	if ip, _ := s.clientInfo(r); ip != netip.MustParseAddr("1.2.3.4") {
		t.Fatalf("got %v with the second hop trusted", ip)
	}
	r.Header.Set("X-Forwarded-For", "garbage")
	if ip, _ := s.clientInfo(r); ip != netip.MustParseAddr("172.20.0.5") {
		t.Fatalf("unparsable header gave %v, want the peer", ip)
	}
}

func TestClientInfoProto(t *testing.T) {
	s := serverWithProxies(t, "10.0.0.1")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:1"
	r.Header.Set("X-Forwarded-Proto", "https")
	if _, https := s.clientInfo(r); !https {
		t.Fatal("trusted proxy's https ignored")
	}
	r.RemoteAddr = "10.0.0.2:1"
	if _, https := s.clientInfo(r); https {
		t.Fatal("untrusted peer's X-Forwarded-Proto honoured")
	}
}

func TestIsPrivateAddr(t *testing.T) {
	for s, want := range map[string]bool{
		"127.0.0.1": true, "::1": true, "10.1.2.3": true, "192.168.1.1": true, "172.16.0.1": true,
		"100.64.0.1": true, "fd00::1": true, "::ffff:192.168.1.1": true,
		"8.8.8.8": false, "172.32.0.1": false, "2001:db8::1": false,
	} {
		if got := isPrivateAddr(netip.MustParseAddr(s)); got != want {
			t.Errorf("%s: %v, want %v", s, got, want)
		}
	}
}

func TestLoadConfigTrustedProxies(t *testing.T) {
	s := serverWithProxies(t, "10.0.0.1, 172.20.0.0/16,fd00::/8")
	want := []netip.Prefix{netip.MustParsePrefix("10.0.0.1/32"), netip.MustParsePrefix("172.20.0.0/16"), netip.MustParsePrefix("fd00::/8")}
	if len(s.cfg.TrustedProxies) != len(want) {
		t.Fatalf("got %v", s.cfg.TrustedProxies)
	}
	for i := range want {
		if s.cfg.TrustedProxies[i] != want[i] {
			t.Fatalf("got %v, want %v", s.cfg.TrustedProxies, want)
		}
	}
	if _, err := LoadConfig([]string{"-trusted-proxies", "nonsense"}, env(map[string]string{"AGENT_TOKEN": "tok"})); err == nil {
		t.Fatal("nonsense accepted")
	}
}

func TestLoadConfigLegacyPassword(t *testing.T) {
	c, err := LoadConfig(nil, env(map[string]string{"AGENT_TOKEN": "tok", "WEB_PASSWORD": "old"}))
	if err != nil || c.LegacyPassword != "old" {
		t.Fatalf("got %q, %v", c.LegacyPassword, err)
	}
}
