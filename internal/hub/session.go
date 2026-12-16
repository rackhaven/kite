package hub

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/retransmit/kite/internal/version"
)

const (
	sessionCookie = "kite_session"
	sessionTTL    = 30 * 24 * time.Hour
	// sessionRefreshEvery limits how often using the dashboard writes the
	// session's new expiry to the database.
	sessionRefreshEvery = time.Hour
	loginFailed         = "wrong username or password"
)

type ctxKey struct{}

type signedIn struct {
	user      User
	tokenHash []byte
}

// userFrom returns the signed-in user and their session's token hash, as
// put on the request by requireUser.
func userFrom(ctx context.Context) (User, []byte) {
	v, _ := ctx.Value(ctxKey{}).(signedIn)
	return v.user, v.tokenHash
}

func (s *Server) setSessionCookie(w http.ResponseWriter, tok string, maxAge time.Duration, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    tok,
		Path:     "/",
		MaxAge:   int(maxAge.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	})
}

// session looks up the request's session without changing it.
func (s *Server) session(r *http.Request) (User, Session, []byte, string, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return User{}, Session{}, nil, "", ErrNoSession
	}
	th := hashToken(c.Value)
	u, sess, err := s.st.SessionUser(r.Context(), th, s.now())
	return u, sess, th, c.Value, err
}

// requireUser lets a request through only with a valid session, renews the
// session at most once an hour, and puts the user on the request context.
func (s *Server) requireUser(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, sess, th, tok, err := s.session(r)
		if errors.Is(err, ErrNoSession) {
			httpError(w, http.StatusUnauthorized, "login required")
			return
		}
		if err != nil {
			s.storeError(w, err)
			return
		}
		now := s.now()
		if now.Sub(sess.LastUsed) >= sessionRefreshEvery {
			if err := s.st.TouchSession(r.Context(), th, now, now.Add(sessionTTL)); err != nil {
				log.Printf("renew session: %v", err)
			} else {
				_, https := s.clientInfo(r)
				s.setSessionCookie(w, tok, sessionTTL, https)
			}
		}
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, signedIn{u, th})))
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	http.NewResponseController(w).SetReadDeadline(time.Now().Add(bodyReadTimeout))
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	ip, https := s.clientInfo(r)
	if !https && !isPrivateAddr(ip) {
		httpError(w, http.StatusForbidden, "sign in over HTTPS")
		return
	}
	if ok, retry := s.limiter.Allow(ip, body.Username); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httpError(w, http.StatusTooManyRequests, "too many attempts; try again later")
		return
	}
	ctx := r.Context()
	u, hash, err := s.st.UserByName(ctx, body.Username)
	switch {
	case errors.Is(err, ErrNoUser):
		checkNoUser(body.Password)
	case err != nil:
		s.storeError(w, err)
		return
	}
	if err != nil || !CheckPassword(hash, body.Password) {
		log.Printf("sign-in failed for %q from %s", body.Username, ip)
		httpError(w, http.StatusUnauthorized, loginFailed)
		return
	}
	s.limiter.Success(ip, body.Username)
	now := s.now()
	tok, th := newSessionToken()
	if err := s.st.CreateSession(ctx, u.ID, th, now, now.Add(sessionTTL)); err != nil {
		s.storeError(w, err)
		return
	}
	if err := s.st.SetLastLogin(ctx, u.ID, now); err != nil {
		log.Printf("record sign-in: %v", err)
	}
	log.Printf("%s signed in from %s", u.Name, ip)
	s.setSessionCookie(w, tok, sessionTTL, https)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if err := s.st.DeleteSession(r.Context(), hashToken(c.Value)); err != nil {
			log.Printf("sign out: %v", err)
		}
	}
	_, https := s.clientInfo(r)
	s.setSessionCookie(w, "", -time.Second, https)
	w.WriteHeader(http.StatusNoContent)
}

// handleSession tells the page whether the hub has accounts at all, whether
// this browser is signed in, and as whom. It never requires a session.
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	n, err := s.st.CountUsers(r.Context())
	if err != nil {
		s.storeError(w, err)
		return
	}
	out := map[string]any{"accounts_exist": n > 0, "logged_in": false, "user": nil, "version": version.Version}
	if u, _, _, _, err := s.session(r); err == nil {
		out["logged_in"] = true
		out["user"] = map[string]string{"name": u.Name, "role": string(u.Role)}
	}
	writeJSON(w, out)
}

// requireAdmin lets only admins through. It goes inside requireUser.
func (s *Server) requireAdmin(h http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := userFrom(r.Context()); u.Role != RoleAdmin {
			httpError(w, http.StatusForbidden, "only an admin can do that")
			return
		}
		h(w, r)
	})
}

// handlePassword changes the signed-in person's own password. Their other
// sessions end; the one making the change stays signed in.
func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	http.NewResponseController(w).SetReadDeadline(time.Now().Add(bodyReadTimeout))
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	ctx := r.Context()
	u, th := userFrom(ctx)
	_, hash, err := s.st.UserByName(ctx, u.Name)
	if err != nil {
		s.storeError(w, err)
		return
	}
	// Guessing the current password through a stolen session is limited
	// exactly like signing in.
	ip, _ := s.clientInfo(r)
	if ok, retry := s.limiter.Allow(ip, u.Name); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httpError(w, http.StatusTooManyRequests, "too many attempts; try again later")
		return
	}
	if !CheckPassword(hash, body.Current) {
		log.Printf("wrong current password for %s from %s", u.Name, ip)
		httpError(w, http.StatusUnauthorized, "current password is wrong")
		return
	}
	s.limiter.Success(ip, u.Name)
	if err := CheckPasswordRules(body.New); err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	nh, err := HashPassword(body.New)
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.st.SetPassword(ctx, u.ID, nh); err != nil {
		s.storeError(w, err)
		return
	}
	if err := s.st.DeleteUserSessions(ctx, u.ID, th); err != nil {
		s.storeError(w, err)
		return
	}
	log.Printf("%s changed their password", u.Name)
	w.WriteHeader(http.StatusNoContent)
}

// sameOrigin refuses state-changing requests made from another site, as a
// second guard next to the SameSite cookie. Agents (ingest) send no Origin
// and are exempt; sign-in may come without one (scripts, older browsers);
// every other POST or DELETE must name this hub as its Origin.
func (s *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodPost || r.Method == http.MethodDelete) && r.URL.Path != "/api/v1/ingest" {
			origin := r.Header.Get("Origin")
			switch {
			case origin == "" && r.URL.Path == "/api/v1/login":
			case origin == "" || !originMatches(origin, r.Host):
				httpError(w, http.StatusForbidden, "request from another site refused")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func originMatches(origin, host string) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, host)
}
