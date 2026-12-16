package agent

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// TLSMode decides how strict the agent is about the connection to the hub.
type TLSMode string

const (
	// TLSPostQuantum (the default) allows only TLS 1.3 with the hybrid
	// X25519 + ML-KEM-768 key exchange, and plain HTTP only to this machine.
	TLSPostQuantum TLSMode = "pq"
	// TLSCompat uses Go's defaults: the hybrid when the hub offers it,
	// classical key exchange otherwise, and plain HTTP anywhere.
	TLSCompat TLSMode = "compat"
)

// ErrNoPostQuantum means the hub, or a proxy in front of it, could not
// agree on the post-quantum key exchange.
var ErrNoPostQuantum = errors.New("hub does not offer post-quantum TLS (X25519MLKEM768); fix the server or proxy, or set KITE_TLS=compat to allow classical TLS")

func parseTLSMode(s string) (TLSMode, error) {
	switch m := TLSMode(s); m {
	case TLSPostQuantum, TLSCompat:
		return m, nil
	}
	return "", fmt.Errorf("bad -tls/KITE_TLS %q (want pq or compat)", s)
}

// checkHubURL refuses hub addresses the mode does not allow: in pq mode a
// plain http:// hub is only allowed on this machine (the compose agent on
// the hub's own host), since plain HTTP is not encrypted at all.
func checkHubURL(hubURL string, mode TLSMode) error {
	u, err := url.Parse(hubURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("bad hub URL %q (want https://... or http://...)", hubURL)
	}
	if u.Scheme == "http" && mode == TLSPostQuantum && !isLoopbackHost(u.Hostname()) {
		return fmt.Errorf("hub URL %q is plain http://; agents require an https:// hub with post-quantum TLS (or set KITE_TLS=compat)", hubURL)
	}
	return nil
}

func isLoopbackHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// newTransport returns the HTTP transport for mode. roots nil means the
// system's trusted certificates.
func newTransport(mode TLSMode, roots *x509.CertPool) *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = &tls.Config{RootCAs: roots}
	if mode == TLSPostQuantum {
		t.TLSClientConfig.MinVersion = tls.VersionTLS13
		t.TLSClientConfig.CurvePreferences = []tls.CurveID{tls.X25519MLKEM768}
	}
	return t
}

// pqError points at the cause when a post-quantum handshake was refused.
func pqError(mode TLSMode, err error) error {
	// The hub refusing our key exchange arrives as a TLS alert from the
	// server, reported as a "remote error".
	var op *net.OpError
	if mode == TLSPostQuantum && errors.As(err, &op) && op.Op == "remote error" {
		return fmt.Errorf("%w (%v)", ErrNoPostQuantum, err)
	}
	return err
}
