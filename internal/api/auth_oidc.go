package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/auth"
	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

// oidcCallbackPath is registered with the identity provider. The API root
// strips /api, and the same route is also reachable without the prefix.
const oidcCallbackPath = "/api/auth/callback/oidc"

func (s *Server) registerAuthOIDC(mux *http.ServeMux) {
	mux.HandleFunc("POST /auth/sign-in/social", s.h(s.oidcSignInSocial))
	mux.HandleFunc("POST /auth/link-social", s.h(s.oidcLinkSocial))
	mux.HandleFunc("GET /auth/callback/{provider}", s.h(s.oidcCallback))
	mux.HandleFunc("GET /auth/oauth2/callback/{provider}", s.h(s.oidcCallback))
	mux.HandleFunc("GET /auth/list-accounts", s.h(s.oidcListAccounts))
	mux.HandleFunc("POST /auth/list-accounts", s.h(s.oidcListAccounts))
	mux.HandleFunc("POST /auth/unlink-account", s.h(s.oidcUnlinkAccount))
}

// oidcListAccounts reports the sign-in methods attached to the session user in
// the shape the better-auth account UI expects.
func (s *Server) oidcListAccounts(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	if u.PasswordHash != nil {
		out = append(out, map[string]any{
			"id": "credential:" + u.ID, "providerId": "credential", "accountId": u.Email,
			"userId": u.ID, "createdAt": u.CreatedAt, "updatedAt": u.UpdatedAt,
		})
	}
	if ids, err := s.Store.OIDCIdentitiesForUser(r.Context(), u.ID); err == nil {
		out = append(out, ids...)
	}
	return s.ok(w, out)
}

// oidcUnlinkAccount removes one linked provider identity from the session
// user, refusing to leave the account without any sign-in method.
func (s *Server) oidcUnlinkAccount(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		ProviderID string `json:"providerId"`
		AccountID  string `json:"accountId"`
	}
	_ = decodeOptionalJSON(r, &in)
	provider := strings.ToLower(strings.TrimSpace(in.ProviderID))
	identityProvider := provider == "oidc" || provider == "google" ||
		strings.Contains(provider, "oidc") || strings.Contains(provider, "google")
	if !identityProvider {
		baError(w, http.StatusBadRequest, "CANNOT_UNLINK_LAST_ACCOUNT", "Cannot unlink the last sign-in method")
		return nil
	}
	identities, err := s.Store.OIDCIdentitiesForUser(r.Context(), u.ID)
	if err != nil {
		return err
	}
	subject := ""
	for _, id := range identities {
		if in.AccountID == "" || stringValue(id["subject"]) == in.AccountID ||
			strings.HasSuffix(in.AccountID, ":"+stringValue(id["subject"])) {
			subject = stringValue(id["subject"])
			break
		}
	}
	if subject == "" {
		baError(w, http.StatusNotFound, "ACCOUNT_NOT_FOUND", "Account not found")
		return nil
	}
	if u.PasswordHash == nil && len(identities) <= 1 {
		baError(w, http.StatusBadRequest, "CANNOT_UNLINK_LAST_ACCOUNT", "Cannot unlink the last sign-in method")
		return nil
	}
	if err := s.Store.DeleteOIDCIdentity(r.Context(), u.ID, subject); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
	return nil
}

func (s *Server) oidcSettings(r *http.Request) auth.OIDCSettings {
	raw, _ := s.Store.Setting(r.Context(), "god:oidc-settings")
	return auth.LoadOIDCSettings(s.Cfg, raw)
}

func (s *Server) oidcRedirectURI() string {
	return strings.TrimRight(s.Cfg.AppURL, "/") + oidcCallbackPath
}

func decodeOptionalJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return badRequest("Invalid JSON body")
	}
	return nil
}

// safeRedirect only allows a relative path or a same-origin absolute URL.
func safeRedirect(raw, fallback string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fallback
	}
	f, err := url.Parse(fallback)
	if err == nil && strings.EqualFold(u.Host, f.Host) {
		return raw
	}
	return fallback
}

func baError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"code": code, "message": message})
}

const oidcStateCookie = "itsaplan_oidc_state"

// setOIDCStateCookie binds the authorization request to this browser, which
// prevents login CSRF from a callback URL minted in another browser.
func (s *Server) setOIDCStateCookie(w http.ResponseWriter, state string) {
	http.SetCookie(w, &http.Cookie{
		Name: oidcStateCookie, Value: state, Path: "/", Domain: s.Cfg.CookieDomain, MaxAge: 600,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: strings.HasPrefix(s.Cfg.AppURL, "https://"),
	})
}

func (s *Server) clearOIDCStateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: oidcStateCookie, Value: "", Path: "/", Domain: s.Cfg.CookieDomain, MaxAge: -1, HttpOnly: true})
}

func oidcStateMatches(r *http.Request, state string) bool {
	c, err := r.Cookie(oidcStateCookie)
	return err == nil && c.Value != "" && auth.ConstantTimeEqual(c.Value, state)
}

func (s *Server) oidcSignInSocial(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Provider    string `json:"provider"`
		CallbackURL string `json:"callbackURL"`
	}
	if err := decodeOptionalJSON(r, &in); err != nil {
		baError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
		return nil
	}
	if in.Provider != "" && in.Provider != "oidc" {
		baError(w, http.StatusBadRequest, "INVALID_PROVIDER", "Unknown sign-in provider")
		return nil
	}
	settings := s.oidcSettings(r)
	if !settings.Available() {
		baError(w, http.StatusForbidden, "OIDC_DISABLED", "Single sign-on is disabled on this instance")
		return nil
	}
	state := security.Token(32)
	nonce := security.Token(16)
	verifier := ""
	if settings.UsePKCE {
		verifier = auth.PKCEVerifier()
	}
	redirect := safeRedirect(in.CallbackURL, strings.TrimRight(s.Cfg.AppURL, "/")+"/")
	if err := s.Store.CreateOIDCState(r.Context(), store.OIDCState{
		State: state, Nonce: nonce, CodeVerifier: verifier, RedirectTo: redirect,
	}, 10*time.Minute); err != nil {
		return err
	}
	s.setOIDCStateCookie(w, state)
	authURL, err := settings.Provider(s.oidcRedirectURI()).AuthURL(r.Context(), state, nonce, verifier)
	if err != nil {
		s.Logger.Warn("oidc auth url", "err", err)
		baError(w, http.StatusBadGateway, "OIDC_UNAVAILABLE", "Could not reach the identity provider")
		return nil
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": authURL, "redirect": true})
	return nil
}

func (s *Server) oidcLinkSocial(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Provider    string `json:"provider"`
		CallbackURL string `json:"callbackURL"`
	}
	if err := decodeOptionalJSON(r, &in); err != nil {
		baError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
		return nil
	}
	if in.Provider != "" && in.Provider != "oidc" {
		baError(w, http.StatusBadRequest, "INVALID_PROVIDER", "Unknown sign-in provider")
		return nil
	}
	settings := s.oidcSettings(r)
	if !settings.Available() {
		baError(w, http.StatusForbidden, "OIDC_DISABLED", "Single sign-on is disabled on this instance")
		return nil
	}
	state := security.Token(32)
	nonce := security.Token(16)
	verifier := ""
	if settings.UsePKCE {
		verifier = auth.PKCEVerifier()
	}
	redirect := safeRedirect(in.CallbackURL, strings.TrimRight(s.Cfg.AppURL, "/")+"/settings/account")
	if err := s.Store.CreateOIDCState(r.Context(), store.OIDCState{
		State: state, Nonce: nonce, CodeVerifier: verifier, RedirectTo: redirect, LinkUserID: &u.ID,
	}, 10*time.Minute); err != nil {
		return err
	}
	s.setOIDCStateCookie(w, state)
	authURL, err := settings.Provider(s.oidcRedirectURI()).AuthURL(r.Context(), state, nonce, verifier)
	if err != nil {
		s.Logger.Warn("oidc link url", "err", err)
		baError(w, http.StatusBadGateway, "OIDC_UNAVAILABLE", "Could not reach the identity provider")
		return nil
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": authURL, "redirect": true})
	return nil
}

func (s *Server) oidcFail(w http.ResponseWriter, r *http.Request, code string) {
	target := strings.TrimRight(s.Cfg.AppURL, "/") + "/login?error=" + url.QueryEscape(code)
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) error {
	if p := r.PathValue("provider"); p != "" && p != "oidc" {
		s.oidcFail(w, r, "UNKNOWN_PROVIDER")
		return nil
	}
	if e := r.URL.Query().Get("error"); e != "" {
		s.oidcFail(w, r, "OAUTH_DENIED")
		return nil
	}
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if state == "" || code == "" {
		s.oidcFail(w, r, "INVALID_CALLBACK")
		return nil
	}
	if !oidcStateMatches(r, state) {
		s.oidcFail(w, r, "INVALID_STATE")
		return nil
	}
	s.clearOIDCStateCookie(w)
	st, err := s.Store.ConsumeOIDCState(r.Context(), state)
	if err != nil {
		s.oidcFail(w, r, "INVALID_STATE")
		return nil
	}
	if st.LinkUserID != nil {
		// Linking must happen in the same browser session that started it.
		if cur := auth.UserFrom(r.Context()); cur == nil || cur.ID != *st.LinkUserID {
			s.oidcFail(w, r, "SESSION_MISMATCH")
			return nil
		}
	}
	settings := s.oidcSettings(r)
	if !settings.Available() {
		s.oidcFail(w, r, "OIDC_DISABLED")
		return nil
	}
	provider := settings.Provider(s.oidcRedirectURI())
	tokens, err := provider.Exchange(r.Context(), code, st.CodeVerifier)
	if err != nil {
		s.Logger.Warn("oidc token exchange", "err", err)
		s.oidcFail(w, r, "OAUTH_FAILED")
		return nil
	}
	claims, err := provider.ValidateIDToken(r.Context(), tokens.IDToken, st.Nonce)
	if err != nil {
		s.Logger.Warn("oidc id token", "err", err)
		s.oidcFail(w, r, "OAUTH_FAILED")
		return nil
	}
	if strings.TrimSpace(claims.Email) == "" && tokens.AccessToken != "" {
		if info, ierr := provider.UserInfo(r.Context(), tokens.AccessToken); ierr == nil {
			fillOIDCClaimsFromUserInfo(claims, info)
		}
	}
	u, code2 := s.oidcResolveUser(r.Context(), settings, claims, st.LinkUserID)
	if code2 != "" {
		s.oidcFail(w, r, code2)
		return nil
	}
	if err := s.Auth.CreateSession(w, r, u); err != nil {
		return err
	}
	if ws, err := s.Store.FirstWorkspace(r.Context()); err == nil {
		setWorkspaceCookie(w, r, ws.Slug)
	}
	http.Redirect(w, r, safeRedirect(st.RedirectTo, strings.TrimRight(s.Cfg.AppURL, "/")+"/"), http.StatusFound)
	return nil
}

func fillOIDCClaimsFromUserInfo(claims *auth.OIDCClaims, info map[string]any) {
	get := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := info[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	if claims.Email == "" {
		claims.Email = get("email")
	}
	if claims.Name == "" {
		claims.Name = get("name", "preferred_username")
	}
	if claims.PreferredUsername == "" {
		claims.PreferredUsername = get("preferred_username")
	}
	if claims.Picture == "" {
		claims.Picture = get("picture")
	}
	if v, ok := info["email_verified"].(bool); ok {
		claims.EmailVerified = v
	}
}

// oidcResolveUser maps verified claims to a local user, creating or linking an
// account when registration policy allows it. The second return value is a
// better-auth style error code, empty on success.
func (s *Server) oidcResolveUser(ctx context.Context, settings auth.OIDCSettings, claims *auth.OIDCClaims, linkUserID *string) (*store.User, string) {
	issuer := settings.Issuer
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	upsert := func(userID string) {
		if err := s.Store.UpsertOIDCIdentity(ctx, userID, issuer, claims.Sub, email, claims.Name, claims.Picture); err != nil {
			s.Logger.Warn("oidc identity upsert", "err", err)
		}
	}

	if userID, err := s.Store.OIDCIdentityUser(ctx, issuer, claims.Sub); err == nil {
		if linkUserID != nil && *linkUserID != userID {
			return nil, "ACCOUNT_ALREADY_LINKED"
		}
		u, uerr := s.Store.UserByID(ctx, userID)
		if uerr != nil {
			return nil, "ACCOUNT_NOT_FOUND"
		}
		if !u.Active {
			return nil, "ACCOUNT_DEACTIVATED"
		}
		upsert(u.ID)
		return u, ""
	} else if !store.IsNotFound(err) {
		s.Logger.Warn("oidc identity lookup", "err", err)
		return nil, "OIDC_FAILED"
	}

	if linkUserID != nil {
		u, err := s.Store.UserByID(ctx, *linkUserID)
		if err != nil {
			return nil, "ACCOUNT_NOT_FOUND"
		}
		if !u.Active {
			return nil, "ACCOUNT_DEACTIVATED"
		}
		upsert(u.ID)
		return u, ""
	}

	if email == "" {
		return nil, "EMAIL_REQUIRED"
	}
	if u, err := s.Store.UserByEmail(ctx, email); err == nil {
		// Never attach a provider identity to an existing account unless the
		// provider vouches for the email address; otherwise anyone controlling
		// an unverified claim could take over the account.
		if !claims.EmailVerified {
			return nil, "EMAIL_NOT_VERIFIED"
		}
		if !u.Active {
			return nil, "ACCOUNT_DEACTIVATED"
		}
		upsert(u.ID)
		return u, ""
	}
	if !s.registrationOpen(ctx) {
		return nil, "REGISTRATION_CLOSED"
	}
	count, _ := s.Store.CountUsers(ctx)
	role := "member"
	if count == 0 {
		role = "admin"
	}
	name := strings.TrimSpace(claims.Name)
	if name == "" {
		name = strings.TrimSpace(claims.PreferredUsername)
	}
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	u := &store.User{ID: security.NewID(), Name: name, Email: email,
		EmailVerified: claims.EmailVerified, Role: role, Active: true}
	if claims.Picture != "" {
		pic := claims.Picture
		u.Image = &pic
	}
	uname := s.uniqueUsername(ctx, email)
	u.Username, u.DisplayUsername = &uname, &uname
	if err := s.Store.CreateUser(ctx, u); err != nil {
		s.Logger.Warn("oidc create user", "err", err)
		return nil, "USER_CREATE_FAILED"
	}
	if count == 0 {
		// First account on the instance: bootstrap a workspace and team the
		// same way /auth/setup does, so OIDC-only deployments are usable.
		ws := &store.Workspace{Name: "It's a Plan", Slug: security.Slug("It's a Plan"), Color: "#7c5cff",
			TeamCreation: "everyone", MaxConcurrentRuns: 4, SharingEnabled: true}
		if err := s.Store.CreateWorkspace(ctx, ws); err == nil {
			_ = s.Store.AddWorkspaceManager(ctx, ws.ID, u.ID, "owner")
			team := &store.Team{WorkspaceID: ws.ID, Name: "General", Slug: "general", MCPEnabled: true}
			_ = s.Store.CreateTeam(ctx, team, u.ID)
		}
	}
	// Join the first workspace's first team so the new account is useful.
	if ws, err := s.Store.FirstWorkspace(ctx); err == nil {
		if teams, _ := s.Store.Teams(ctx, ws.ID, u.ID, true); len(teams) > 0 && s.Store.TeamRole(ctx, teams[0].ID, u.ID) == "" {
			_ = s.Store.AddTeamMember(ctx, teams[0].ID, u.ID, "member")
		}
	}
	upsert(u.ID)
	return u, ""
}

// registrationOpen applies auth-settings over the environment default.
func (s *Server) registrationOpen(ctx context.Context) bool {
	count, _ := s.Store.CountUsers(ctx)
	if count == 0 {
		return true
	}
	settings := s.authSettings(ctx)
	if v, ok := settings["registration"].(string); ok && v != "" {
		return v == "open"
	}
	if v, ok := settings["allowSignup"].(bool); ok {
		return v
	}
	return s.Cfg.AllowSignup
}
