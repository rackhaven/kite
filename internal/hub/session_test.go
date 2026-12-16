package hub

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"testing"
	"time"
)

func loginBody(user, pw string) []byte {
	b, _ := json.Marshal(map[string]string{"username": user, "password": pw})
	return b
}

func cookieFrom(t *testing.T, r *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range r.Cookies() {
		if c.Name == sessionCookie {
			return c
		}
	}
	t.Fatal("no kite_session cookie")
	return nil
}

func body(t *testing.T, r *http.Response) string {
	t.Helper()
	b, _ := io.ReadAll(r.Body)
	return string(b)
}

// trustLoopback makes the test server believe X-Forwarded-* from the test
// client, so tests can play a visitor arriving through Caddy.
func trustLoopback(c *Config) {
	c.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}
}

func TestProtectedRoutesNeedSession(t *testing.T) {
	h := newTestHub(t, nil)
	for _, rt := range []struct{ method, path string }{
		{"GET", "/api/v1/machines"},
		{"GET", "/api/v1/machines/x/keys"},
		{"GET", "/api/v1/machines/x/series?keys=a"},
		{"GET", "/api/v1/stream"},
		{"GET", "/api/v1/install-info"},
		{"DELETE", "/api/v1/machines/x"},
	} {
		if r := h.anon(rt.method, rt.path, nil); r.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a session: %d", rt.method, rt.path, r.StatusCode)
		}
	}
	bad := &http.Cookie{Name: sessionCookie, Value: "forged"}
	if r := h.do("GET", "/api/v1/machines", "", nil, bad); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("forged cookie: %d", r.StatusCode)
	}
	if r := h.do("GET", "/api/v1/machines", "", nil, h.as(RoleMember)); r.StatusCode != 200 {
		t.Fatalf("member session: %d", r.StatusCode)
	}
}

func TestLoginWrongUserAndPasswordSameMessage(t *testing.T) {
	h := newTestHub(t, nil)
	r1 := h.anon("POST", "/api/v1/login", loginBody("nobody", adminPassword))
	r2 := h.anon("POST", "/api/v1/login", loginBody("admin", "wrong-password-1"))
	if r1.StatusCode != 401 || r2.StatusCode != 401 {
		t.Fatalf("statuses %d %d", r1.StatusCode, r2.StatusCode)
	}
	if b1, b2 := body(t, r1), body(t, r2); b1 != b2 {
		t.Fatalf("messages differ: %q vs %q", b1, b2)
	}
}

func TestLoginCaseInsensitive(t *testing.T) {
	h := newTestHub(t, nil)
	r := h.anon("POST", "/api/v1/login", loginBody("ADMIN", adminPassword))
	if r.StatusCode != http.StatusNoContent {
		t.Fatalf("status %d: %s", r.StatusCode, body(t, r))
	}
	c := cookieFrom(t, r)
	if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Secure {
		t.Fatalf("cookie %+v", c)
	}
	if r := h.do("GET", "/api/v1/machines", "", nil, c); r.StatusCode != 200 {
		t.Fatalf("new session rejected: %d", r.StatusCode)
	}
	u, _, _ := h.st.UserByName(context.Background(), "admin")
	if !u.LastLogin.Equal(t0) {
		t.Fatalf("last login %v", u.LastLogin)
	}
}

func TestLoginSetsSecureCookieOverHTTPS(t *testing.T) {
	h := newTestHub(t, trustLoopback)
	r := h.anon("POST", "/api/v1/login", loginBody("admin", adminPassword), "X-Forwarded-For", "203.0.113.9", "X-Forwarded-Proto", "https")
	if r.StatusCode != http.StatusNoContent {
		t.Fatalf("status %d: %s", r.StatusCode, body(t, r))
	}
	if c := cookieFrom(t, r); !c.Secure {
		t.Fatal("cookie not Secure behind an HTTPS proxy")
	}
}

func TestPlainHTTPLoginFromPublicAddressRefused(t *testing.T) {
	h := newTestHub(t, trustLoopback)
	r := h.anon("POST", "/api/v1/login", loginBody("admin", adminPassword), "X-Forwarded-For", "203.0.113.9")
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", r.StatusCode)
	}
	r = h.anon("POST", "/api/v1/login", loginBody("admin", adminPassword), "X-Forwarded-For", "192.168.1.20")
	if r.StatusCode != http.StatusNoContent {
		t.Fatalf("home network over plain HTTP: %d", r.StatusCode)
	}
}

func TestLoginLimited(t *testing.T) {
	h := newTestHub(t, trustLoopback)
	hdr := []string{"X-Forwarded-For", "203.0.113.9", "X-Forwarded-Proto", "https"}
	for i := 0; i < 10; i++ {
		r := h.anon("POST", "/api/v1/login", loginBody("guess"+string(rune('a'+i)), "wrong-password-1"), hdr...)
		if r.StatusCode != 401 {
			t.Fatalf("attempt %d: %d", i+1, r.StatusCode)
		}
	}
	r := h.anon("POST", "/api/v1/login", loginBody("admin", adminPassword), hdr...)
	if r.StatusCode != http.StatusTooManyRequests || r.Header.Get("Retry-After") == "" {
		t.Fatalf("11th attempt: %d, Retry-After %q", r.StatusCode, r.Header.Get("Retry-After"))
	}
}

func TestLogoutEndsSession(t *testing.T) {
	h := newTestHub(t, nil)
	r := h.anon("POST", "/api/v1/login", loginBody("member", memberPassword))
	c := cookieFrom(t, r)
	out := h.do("POST", "/api/v1/logout", "", nil, c)
	if out.StatusCode != http.StatusNoContent || cookieFrom(t, out).MaxAge >= 0 {
		t.Fatalf("logout %d", out.StatusCode)
	}
	if r := h.do("GET", "/api/v1/machines", "", nil, c); r.StatusCode != 401 {
		t.Fatalf("session still works after logout: %d", r.StatusCode)
	}
}

// Review focus 5: renewing a session writes at most once an hour.
func TestSessionRefreshedAtMostHourly(t *testing.T) {
	h := newTestHub(t, nil)
	c := h.as(RoleMember)
	th := hashToken(c.Value)
	ctx := context.Background()

	h.now = t0.Add(59 * time.Minute)
	r := h.do("GET", "/api/v1/machines", "", nil, c)
	if r.StatusCode != 200 || len(r.Cookies()) != 0 {
		t.Fatalf("at +59m: %d, cookies %v", r.StatusCode, r.Cookies())
	}
	if _, s, _ := h.st.SessionUser(ctx, th, h.now); !s.LastUsed.Equal(t0) {
		t.Fatalf("last used moved at +59m: %v", s.LastUsed)
	}

	h.now = t0.Add(61 * time.Minute)
	r = h.do("GET", "/api/v1/machines", "", nil, c)
	if r.StatusCode != 200 {
		t.Fatalf("at +61m: %d", r.StatusCode)
	}
	if nc := cookieFrom(t, r); nc.Value != c.Value || nc.MaxAge != int(sessionTTL.Seconds()) {
		t.Fatalf("re-sent cookie %+v", nc)
	}
	_, s, _ := h.st.SessionUser(ctx, th, h.now)
	if !s.LastUsed.Equal(h.now) || !s.Expires.Equal(h.now.Add(sessionTTL)) {
		t.Fatalf("after refresh: %+v", s)
	}
}

func TestSessionExpires(t *testing.T) {
	h := newTestHub(t, nil)
	h.now = t0.Add(sessionTTL)
	if r := h.do("GET", "/api/v1/machines", "", nil); r.StatusCode != 401 {
		t.Fatalf("expired session: %d", r.StatusCode)
	}
}

type sessionInfo struct {
	AccountsExist bool `json:"accounts_exist"`
	LoggedIn      bool `json:"logged_in"`
	User          *struct {
		Name string `json:"name"`
		Role string `json:"role"`
	} `json:"user"`
	Version string `json:"version"`
}

func TestSessionEndpoint(t *testing.T) {
	h := newTestHub(t, nil)
	var anon, member sessionInfo
	decode(t, h.anon("GET", "/api/v1/session", nil), &anon)
	if !anon.AccountsExist || anon.LoggedIn || anon.User != nil || anon.Version == "" {
		t.Fatalf("anonymous %+v", anon)
	}
	decode(t, h.do("GET", "/api/v1/session", "", nil, h.as(RoleMember)), &member)
	if !member.LoggedIn || member.User == nil || member.User.Name != "member" || member.User.Role != "member" {
		t.Fatalf("member %+v", member)
	}
}

func TestNoAccountsLocked(t *testing.T) {
	h := newTestHub(t, nil)
	ctx := context.Background()
	h.st.DeleteUser(ctx, "member")
	if _, err := h.st.db.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	var s sessionInfo
	decode(t, h.anon("GET", "/api/v1/session", nil), &s)
	if s.AccountsExist || s.LoggedIn {
		t.Fatalf("empty hub %+v", s)
	}
	if r := h.anon("GET", "/api/v1/machines", nil); r.StatusCode != 401 {
		t.Fatalf("machines on a hub with no accounts: %d", r.StatusCode)
	}
}

func TestMemberCannotDelete(t *testing.T) {
	h := newTestHub(t, nil)
	ingest(t, h.st, sample("pc", "linux", 10), t0)
	if r := h.do("DELETE", "/api/v1/machines/pc", "", nil, h.as(RoleMember)); r.StatusCode != http.StatusForbidden {
		t.Fatalf("member delete: %d", r.StatusCode)
	}
	if r := h.do("DELETE", "/api/v1/machines/pc", "", nil, h.as(RoleAdmin)); r.StatusCode != http.StatusNoContent {
		t.Fatalf("admin delete: %d", r.StatusCode)
	}
}

func passwordBody(cur, next string) []byte {
	b, _ := json.Marshal(map[string]string{"current": cur, "new": next})
	return b
}

func TestChangePassword(t *testing.T) {
	h := newTestHub(t, nil)
	other := h.as(RoleMember)
	mine := cookieFrom(t, h.anon("POST", "/api/v1/login", loginBody("member", memberPassword)))

	if r := h.do("POST", "/api/v1/password", "", passwordBody("wrong-password-9", "brand-new-pass-1"), mine); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong current password: %d", r.StatusCode)
	}
	r := h.do("POST", "/api/v1/password", "", passwordBody(memberPassword, "short-pass1"), mine)
	if r.StatusCode != http.StatusBadRequest || body(t, r) == "" {
		t.Fatalf("11-character new password: %d", r.StatusCode)
	}
	if r := h.do("POST", "/api/v1/password", "", passwordBody(memberPassword, "brand-new-pass-1"), mine); r.StatusCode != http.StatusNoContent {
		t.Fatalf("change: %d %s", r.StatusCode, body(t, r))
	}
	if r := h.anon("POST", "/api/v1/login", loginBody("member", memberPassword)); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password still signs in: %d", r.StatusCode)
	}
	if r := h.anon("POST", "/api/v1/login", loginBody("member", "brand-new-pass-1")); r.StatusCode != http.StatusNoContent {
		t.Fatalf("new password: %d", r.StatusCode)
	}
	if r := h.do("GET", "/api/v1/machines", "", nil, other); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("other session survived the change: %d", r.StatusCode)
	}
	if r := h.do("GET", "/api/v1/machines", "", nil, mine); r.StatusCode != 200 {
		t.Fatalf("current session ended by the change: %d", r.StatusCode)
	}
}

func TestCrossOriginPostRefused(t *testing.T) {
	h := newTestHub(t, nil)
	ingest(t, h.st, sample("pc", "linux", 10), t0)
	r := h.send("DELETE", "/api/v1/machines/pc", "", nil, []*http.Cookie{h.as(RoleAdmin)}, "Origin", "https://evil.example")
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin delete: %d", r.StatusCode)
	}
	r = h.send("POST", "/api/v1/login", "", loginBody("admin", adminPassword), nil, "Origin", "https://evil.example")
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin login: %d", r.StatusCode)
	}
}

func TestMissingOriginOnlyForLogin(t *testing.T) {
	h := newTestHub(t, nil)
	if r := h.anon("POST", "/api/v1/login", loginBody("admin", adminPassword), "Origin", ""); r.StatusCode != http.StatusNoContent {
		t.Fatalf("login without Origin: %d", r.StatusCode)
	}
	if r := h.send("POST", "/api/v1/logout", "", nil, []*http.Cookie{h.as(RoleAdmin)}, "Origin", ""); r.StatusCode != http.StatusForbidden {
		t.Fatalf("logout without Origin: %d", r.StatusCode)
	}
	if r := h.send("POST", "/api/v1/ingest", "tok", []byte(`{}`), nil, "Origin", ""); r.StatusCode == http.StatusForbidden {
		t.Fatal("agent ingest refused for having no Origin")
	}
}

// Review focus 1: removing a friend closes their open live view.
func TestStreamClosesWhenSessionRemoved(t *testing.T) {
	old := streamSessionCheck
	streamSessionCheck = 50 * time.Millisecond
	t.Cleanup(func() { streamSessionCheck = old })

	h := newTestHub(t, nil)
	r := h.do("GET", "/api/v1/stream", "", nil, h.as(RoleMember))
	if r.StatusCode != 200 {
		t.Fatalf("stream: %d", r.StatusCode)
	}
	if err := h.st.DeleteUser(context.Background(), "member"); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		io.Copy(io.Discard, r.Body)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stream kept running after the user was removed")
	}
}

// A stolen session must not allow fast guessing of the current password.
func TestChangePasswordLimited(t *testing.T) {
	h := newTestHub(t, nil)
	for i := 0; i < userMaxFailures; i++ {
		r := h.do("POST", "/api/v1/password", "", passwordBody("wrong-password-9", "brand-new-pass-1"), h.as(RoleMember))
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i+1, r.StatusCode)
		}
	}
	r := h.do("POST", "/api/v1/password", "", passwordBody(memberPassword, "brand-new-pass-1"), h.as(RoleMember))
	if r.StatusCode != http.StatusTooManyRequests || r.Header.Get("Retry-After") == "" {
		t.Fatalf("after %d wrong guesses: %d", userMaxFailures, r.StatusCode)
	}
}
