package api

import (
	"net/http"
	"time"

	"github.com/neurorune/itsaplan/internal/auth"
)

// registerAuthCompat wires the better-auth path aliases the upstream web
// client calls onto handlers this edition already has. The native routes stay
// authoritative; these are the same operations under the names the client
// uses. Endpoints with no implementation here (magic link, email
// verification, unlink-account, passkeys) still answer 404 rather than a fake
// success.
func (s *Server) registerAuthCompat(mux *http.ServeMux) {
	mux.HandleFunc("OPTIONS /auth/{rest...}", s.h(s.authPreflight))
	mux.HandleFunc("POST /auth/sign-in/email", s.h(s.login))
	mux.HandleFunc("POST /auth/sign-in/username", s.h(s.login))
	mux.HandleFunc("POST /auth/sign-up/email", s.h(s.register))
	mux.HandleFunc("POST /auth/sign-out", s.h(s.logout))
	mux.HandleFunc("GET /auth/get-session", s.h(s.authGetSession))
	mux.HandleFunc("POST /auth/get-session", s.h(s.authGetSession))
	mux.HandleFunc("POST /auth/update-user", s.h(s.updateMe))
	mux.HandleFunc("POST /auth/change-password", s.h(s.changePassword))
	mux.HandleFunc("POST /auth/forget-password", s.h(s.forgotPassword))
	mux.HandleFunc("POST /auth/request-password-reset", s.h(s.forgotPassword))
	mux.HandleFunc("GET /auth/account-info", s.h(s.oidcListAccounts))
	mux.HandleFunc("POST /auth/account-info", s.h(s.oidcListAccounts))
}

func (s *Server) authPreflight(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Allow", "GET, POST, OPTIONS")
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// authGetSession is better-auth's session read: null without a session, and
// the session plus its user otherwise.
func (s *Server) authGetSession(w http.ResponseWriter, r *http.Request) error {
	u := authUser(r)
	if u == nil {
		return s.ok(w, nil)
	}
	sess := map[string]any{"userId": u.ID, "expiresAt": time.Now().Add(s.Cfg.SessionTTL)}
	if st := auth.SessionFrom(r.Context()); st != nil {
		sess["id"] = st.ID
		sess["expiresAt"] = st.ExpiresAt
		sess["createdAt"] = st.CreatedAt
	}
	return s.ok(w, map[string]any{"session": sess, "user": publicUser(u)})
}
