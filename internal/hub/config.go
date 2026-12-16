package hub

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"time"
)

// Config holds hub settings from flags and environment variables.
type Config struct {
	Listen      string
	AgentToken  string
	WebPassword string
	// LegacyPassword is WEB_PASSWORD / -password, read only to warn that it
	// is no longer used.
	LegacyPassword string
	// TrustedProxies are the peers whose X-Forwarded-For and
	// X-Forwarded-Proto headers are believed.
	TrustedProxies  []netip.Prefix
	DBPath          string
	TLSCert         string
	TLSKey          string
	RawRetention    time.Duration
	RollupRetention time.Duration
}

// LoadConfig reads env vars through getenv, then lets flags in args override them.
func LoadConfig(args []string, getenv func(string) string) (Config, error) {
	or := func(k, def string) string {
		if v := getenv(k); v != "" {
			return v
		}
		return def
	}
	var c Config
	raw, rollup := or("RAW_RETENTION", "24h"), or("ROLLUP_RETENTION", "168h")
	fs := flag.NewFlagSet("kite-hub", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&c.Listen, "listen", or("HUB_LISTEN", ":8420"), "listen address")
	fs.StringVar(&c.AgentToken, "token", getenv("AGENT_TOKEN"), "token agents must send")
	fs.StringVar(&c.WebPassword, "password", getenv("WEB_PASSWORD"), "optional web UI password")
	fs.StringVar(&c.DBPath, "db", or("DB_PATH", "kite.db"), "SQLite database path")
	fs.StringVar(&raw, "raw-retention", raw, "how long to keep full-detail samples")
	fs.StringVar(&rollup, "rollup-retention", rollup, "how long to keep 1-minute averages")
	fs.StringVar(&c.TLSCert, "tls-cert", getenv("TLS_CERT"), "TLS certificate file")
	fs.StringVar(&c.TLSKey, "tls-key", getenv("TLS_KEY"), "TLS key file")
	proxies := getenv("TRUSTED_PROXIES")
	fs.StringVar(&proxies, "trusted-proxies", proxies, "comma-separated proxy addresses or CIDR ranges whose X-Forwarded-* headers are trusted")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	c.LegacyPassword = c.WebPassword
	var err error
	if c.TrustedProxies, err = parseProxies(proxies); err != nil {
		return c, err
	}
	if c.RawRetention, err = time.ParseDuration(raw); err != nil {
		return c, fmt.Errorf("bad raw retention: %w", err)
	}
	if c.RollupRetention, err = time.ParseDuration(rollup); err != nil {
		return c, fmt.Errorf("bad rollup retention: %w", err)
	}
	if c.AgentToken == "" {
		return c, errors.New("agent token is required (-token or AGENT_TOKEN)")
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return c, errors.New("set both -tls-cert and -tls-key, or neither")
	}
	return c, nil
}

// parseProxies reads a comma-separated list of addresses and CIDR ranges.
// A bare address means just that address.
func parseProxies(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.Split(list, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if p, err := netip.ParsePrefix(f); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(f)
		if err != nil {
			return nil, fmt.Errorf("bad trusted proxy %q: want an address or CIDR range", f)
		}
		out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
	}
	return out, nil
}
