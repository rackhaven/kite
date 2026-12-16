package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/retransmit/kite/internal/protocol"
)

// tlsHub is a test hub over HTTPS that records the key exchange each
// request used. curves limits what it offers; nil means Go's defaults.
func tlsHub(t *testing.T, curves []tls.CurveID) (*httptest.Server, *x509.CertPool, func() tls.CurveID) {
	t.Helper()
	var mu sync.Mutex
	var got tls.CurveID
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = r.TLS.CurveID
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	srv.TLS = &tls.Config{CurvePreferences: curves}
	srv.Config.ErrorLog = nil
	srv.StartTLS()
	t.Cleanup(srv.Close)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	return srv, roots, func() tls.CurveID { mu.Lock(); defer mu.Unlock(); return got }
}

func sendOne(srv *httptest.Server, roots *x509.CertPool, mode TLSMode) error {
	s := newSender(srv.URL, "tok", 2*time.Second, mode, roots)
	return s.Send(context.Background(), &protocol.Sample{Machine: "pc"})
}

func TestSenderPQAgainstDefaultServer(t *testing.T) {
	srv, roots, curve := tlsHub(t, nil)
	if err := sendOne(srv, roots, TLSPostQuantum); err != nil {
		t.Fatal(err)
	}
	if c := curve(); c != tls.X25519MLKEM768 {
		t.Fatalf("key exchange %v, want X25519MLKEM768", c)
	}
}

func TestSenderPQRefusesClassicalServer(t *testing.T) {
	srv, roots, _ := tlsHub(t, []tls.CurveID{tls.X25519})
	err := sendOne(srv, roots, TLSPostQuantum)
	if !errors.Is(err, ErrNoPostQuantum) {
		t.Fatalf("err = %v, want ErrNoPostQuantum", err)
	}
	if !strings.Contains(err.Error(), "KITE_TLS=compat") {
		t.Fatalf("message does not say how to opt out: %v", err)
	}
}

func TestSenderCompatAllowsClassicalServer(t *testing.T) {
	srv, roots, curve := tlsHub(t, []tls.CurveID{tls.X25519})
	if err := sendOne(srv, roots, TLSCompat); err != nil {
		t.Fatal(err)
	}
	if c := curve(); c != tls.X25519 {
		t.Fatalf("key exchange %v", c)
	}
}

func TestCheckHubURL(t *testing.T) {
	cases := []struct {
		url  string
		mode TLSMode
		ok   bool
	}{
		{"http://127.0.0.1:8420", TLSPostQuantum, true},
		{"http://[::1]:8420", TLSPostQuantum, true},
		{"http://localhost:8420", TLSPostQuantum, true},
		{"http://hub.example:8420", TLSPostQuantum, false},
		{"http://100.64.0.1:8420", TLSPostQuantum, false},
		{"http://hub.example:8420", TLSCompat, true},
		{"https://hub.example", TLSPostQuantum, true},
		{"ftp://hub.example", TLSCompat, false},
	}
	for _, c := range cases {
		if err := checkHubURL(c.url, c.mode); (err == nil) != c.ok {
			t.Errorf("%s in %s: err = %v", c.url, c.mode, err)
		}
	}
}

func TestConfigTLSMode(t *testing.T) {
	c, err := LoadConfig([]string{"-once"}, env(nil))
	if err != nil || c.TLS != TLSPostQuantum {
		t.Fatalf("default %q, %v", c.TLS, err)
	}
	c, err = LoadConfig([]string{"-once"}, env(map[string]string{"KITE_TLS": "compat"}))
	if err != nil || c.TLS != TLSCompat {
		t.Fatalf("env compat %q, %v", c.TLS, err)
	}
	if _, err := LoadConfig([]string{"-once", "-tls", "foo"}, env(nil)); err == nil {
		t.Fatal("tls foo accepted")
	}
	if _, err := LoadConfig(nil, env(map[string]string{"HUB_URL": "http://hub.example:8420", "AGENT_TOKEN": "t"})); err == nil {
		t.Fatal("plain http hub accepted in pq mode")
	}
	if _, err := LoadConfig(nil, env(map[string]string{"HUB_URL": "http://hub.example:8420", "AGENT_TOKEN": "t", "KITE_TLS": "compat"})); err != nil {
		t.Fatalf("plain http hub refused in compat: %v", err)
	}
}

// A redirect to plain HTTP must not carry the sample there unencrypted.
func TestSenderDoesNotFollowRedirectToHTTP(t *testing.T) {
	var mu sync.Mutex
	leaked := false
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		leaked = true
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(plain.Close)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+r.URL.Path, http.StatusPermanentRedirect)
	}))
	srv.StartTLS()
	t.Cleanup(srv.Close)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())

	if err := sendOne(srv, roots, TLSPostQuantum); err == nil {
		t.Fatal("a redirected send reported success")
	}
	mu.Lock()
	defer mu.Unlock()
	if leaked {
		t.Fatal("the sample was sent to the plain-HTTP redirect target")
	}
}
