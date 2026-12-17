// Package auth implements sessions, API keys and request authentication.
package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/neurorune/itsaplan/internal/config"
	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

// CookieName is the session cookie shared by the web UI and the API.
const CookieName = "itsaplan_session"

// Authenticator resolves requests to users.
type Authenticator struct {
	Store *store.Store
	Cfg   *config.Config
}

// New builds an authenticator.
func New(s *store.Store, cfg *config.Config) *Authenticator {
	return &Authenticator{Store: s, Cfg: cfg}
}

type ctxKey int

const (
	userKey ctxKey = iota
	sessionKey
)

// WithUser stores the authenticated user in a context.
func WithUser(ctx context.Context, u *store.User) context.Context {
	return context.WithValue(ctx, userKey, u)
}

// UserFrom returns the authenticated user, or nil.
func UserFrom(ctx context.Context) *store.User {
	u, _ := ctx.Value(userKey).(*store.User)
	return u
}

// UserOrError panics with a sentinel handled by the API layer when unauthenticated.
var ErrUnauthorized = errors.New("authentication required")

// CreateSession creates a DB session and sets the cookie.
func (a *Authenticator) CreateSession(w http.ResponseWriter, r *http.Request, u *store.User) error {
	token := security.Token(32)
	id := security.NewID()
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip == "" {
		ip = r.RemoteAddr
	}
	_, err := a.Store.CreateSession(r.Context(), id, security.HashToken(token), u.ID, ip, r.UserAgent(), a.Cfg.SessionTTL)
	if err != nil {
		return err
	}
	secure := strings.HasPrefix(a.Cfg.FirstOrigin(), "https://")
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		Domain:   a.Cfg.CookieDomain,
		Expires:  time.Now().Add(a.Cfg.SessionTTL),
		MaxAge:   int(a.Cfg.SessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	})
	return nil
}

// Logout deletes the session and clears the cookie.
func (a *Authenticator) Logout(w http.ResponseWriter, r *http.Request) {
	if token, err := r.Cookie(CookieName); err == nil {
		if _, sess, err := a.Store.UserBySessionToken(r.Context(), security.HashToken(token.Value)); err == nil && sess != nil {
			a.Store.DeleteSession(r.Context(), sess.ID)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		Domain:   a.Cfg.CookieDomain,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.HasPrefix(a.Cfg.FirstOrigin(), "https://"),
	})
}

// CurrentUser resolves the user from the session cookie, a bearer API key or
// the x-api-key header.
func (a *Authenticator) CurrentUser(r *http.Request) (*store.User, *store.Session) {
	ctx := r.Context()
	if token, err := r.Cookie(CookieName); err == nil && token.Value != "" {
		u, sess, err := a.Store.UserBySessionToken(ctx, security.HashToken(token.Value))
		if err == nil {
			return u, sess
		}
	}
	key := ""
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		key = strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	if key == "" {
		key = r.Header.Get("X-API-Key")
	}
	if key != "" {
		if u, err := a.Store.UserByAPIKeyHash(ctx, security.HashToken(key)); err == nil {
			return u, nil
		}
	}
	return nil, nil
}

// Middleware requires authentication and injects the user into the context.
func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, sess := a.CurrentUser(r)
		if u == nil {
			if wantsJSON(r) {
				WriteError(w, http.StatusUnauthorized, "Authentication required")
				return
			}
			login := "/login?next=" + url.QueryEscape(r.URL.RequestURI())
			http.Redirect(w, r, login, http.StatusSeeOther)
			return
		}
		ctx := WithUser(r.Context(), u)
		if sess != nil {
			ctx = context.WithValue(ctx, sessionKey, sess)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Optional resolves the user when present but does not require one.
func (a *Authenticator) Optional(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, sess := a.CurrentUser(r); u != nil {
			ctx := WithUser(r.Context(), u)
			if sess != nil {
				ctx = context.WithValue(ctx, sessionKey, sess)
			}
			r = r.WithContext(ctx)
		}
		next.ServeHTTP(w, r)
	})
}

// SessionFrom returns the DB session, when cookie-authenticated.
func SessionFrom(ctx context.Context) *store.Session {
	s, _ := ctx.Value(sessionKey).(*store.Session)
	return s
}

// wantsJSON reports whether the client is an API/JS caller.
func wantsJSON(r *http.Request) bool {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/mcp") {
		return true
	}
	if r.Header.Get("Accept") == "application/json" || strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return true
	}
	if r.Header.Get("X-Requested-With") == "XMLHttpRequest" {
		return true
	}
	if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || r.Header.Get("X-API-Key") != "" {
		return true
	}
	return false
}

// WriteError writes the standard {"error": ...} body.
func WriteError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	writeJSONBody(w, map[string]any{"error": msg})
}

func writeJSONBody(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	w.Write(b)
}

// CheckOrigin rejects cross-site mutations. SameSite=Lax already blocks most
// CSRF; this closes the gaps for API-key and fetch callers. APP_URL may list
// multiple comma-separated trusted origins, matching upstream.
func CheckOrigin(r *http.Request, appURL string) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	// Fetch metadata is set by browsers and cannot be forged by a page.
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))) {
	case "cross-site":
		return false
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		// Some browsers omit Origin on GET/HEAD; for writes check Referer
		// when it is present, but still allow non-browser clients (curl,
		// runners) that send neither.
		if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" {
			u, err := url.Parse(ref)
			if err != nil {
				return false
			}
			origin = u.Scheme + "://" + u.Host
		} else {
			return true
		}
	}
	if strings.EqualFold(origin, "null") {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	for _, part := range strings.Split(appURL, ",") {
		allowed, err := url.Parse(strings.TrimRight(strings.TrimSpace(part), "/"))
		if err != nil || allowed.Host == "" {
			continue
		}
		if strings.EqualFold(u.Host, allowed.Host) {
			return true
		}
	}
	// Also allow the request's own host (covers custom domains and proxies).
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	return false
}

// ClientIP resolves the caller address, honouring CLIENT_IP_HEADER and
// TRUSTED_PROXIES when configured behind a reverse proxy.
func ClientIP(r *http.Request, trustedProxies []string, header string) string {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remote = r.RemoteAddr
	}
	trusted := len(trustedProxies) == 0
	if !trusted {
		for _, p := range trustedProxies {
			if strings.TrimSpace(p) == remote {
				trusted = true
				break
			}
		}
	}
	if !trusted {
		return remote
	}
	if header != "" {
		if v := strings.TrimSpace(strings.Split(r.Header.Get(header), ",")[0]); v != "" {
			return v
		}
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if v := strings.TrimSpace(strings.Split(xff, ",")[0]); v != "" {
			return v
		}
	}
	return remote
}

// ---------------- login throttling ----------------

type attempt struct {
	count int
	until time.Time
}

var (
	attemptMu sync.Mutex
	attempts  = map[string]attempt{}
)

// AllowLogin tracks failures per IP and login.
func AllowLogin(key string) bool {
	attemptMu.Lock()
	defer attemptMu.Unlock()
	now := time.Now()
	a, ok := attempts[key]
	if !ok {
		return true
	}
	if now.After(a.until) {
		delete(attempts, key)
		return true
	}
	return a.count < 10
}

// RecordFailure increments the throttle counter. The in-memory map is pruned
// and capped so a distributed guessing attack cannot exhaust memory.
func RecordFailure(key string) {
	attemptMu.Lock()
	defer attemptMu.Unlock()
	now := time.Now()
	if len(attempts) > 5000 {
		for k, v := range attempts {
			if now.After(v.until) {
				delete(attempts, k)
			}
		}
		if len(attempts) > 20000 {
			for k := range attempts {
				delete(attempts, k)
				if len(attempts) <= 10000 {
					break
				}
			}
		}
	}
	a := attempts[key]
	a.count++
	a.until = now.Add(15 * time.Minute)
	attempts[key] = a
}

// ClearFailures resets the counter after a successful login.
func ClearFailures(key string) {
	attemptMu.Lock()
	defer attemptMu.Unlock()
	delete(attempts, key)
}

// ConstantTimeEqual compares secrets without leaking length timing.
func ConstantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
