package api

import (
	"encoding/json"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/auth"
	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

// better-auth compatibility layer. The upstream Next.js web uses better-auth's
// client under /api/auth/*, expects {user, session} payloads and the
// better-auth.session_token cookie. We mirror those shapes while keeping the
// local session table (hashed token) as the source of truth.

func (s *Server) baOriginAllowed(r *http.Request, origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	for _, raw := range s.Cfg.TrustedOrigins() {
		if tu, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/")); err == nil {
			if strings.EqualFold(tu.Host, u.Host) {
				return true
			}
		}
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	return false
}

func (s *Server) baCORS(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" && s.baOriginAllowed(r, origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, x-api-key, X-Workspace-ID, X-Workspace-Slug, X-Requested-With")
		w.Header().Set("Access-Control-Max-Age", "600")
	}
}

func (s *Server) baPreflight(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func baWriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v == nil {
		_, _ = w.Write([]byte("null\n"))
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func (s *Server) baFail(w http.ResponseWriter, status int, code, message string) error {
	body := map[string]any{"message": message, "error": message}
	if code != "" {
		body["code"] = code
	}
	baWriteJSON(w, status, body)
	return nil
}

func baDecodeOptional(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil && err != io.EOF {
		return err
	}
	return nil
}

func (s *Server) baSessionCookieNames() []string {
	names := []string{"better-auth.session_token"}
	if strings.HasPrefix(s.Cfg.AppURL, "https://") {
		names = append(names, "__Secure-better-auth.session_token", "__Host-better-auth.session_token")
	}
	return names
}

func (s *Server) baSetSessionCookies(w http.ResponseWriter, r *http.Request, token string) {
	secure := strings.HasPrefix(s.Cfg.AppURL, "https://")
	expires := time.Now().Add(s.Cfg.SessionTTL)
	maxAge := int(s.Cfg.SessionTTL.Seconds())
	domain := s.Cfg.CookieDomain
	// Legacy Go SPA / CLI cookie, so existing auth middleware keeps working.
	http.SetCookie(w, &http.Cookie{
		Name: auth.CookieName, Value: token, Path: "/", Expires: expires, MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure, Domain: domain,
	})
	// better-auth cookie names. The web proxy checks both the default prefix and
	// the __Host-better-auth prefix over HTTPS.
	http.SetCookie(w, &http.Cookie{
		Name: "better-auth.session_token", Value: token, Path: "/", Expires: expires, MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure, Domain: domain,
	})
	if secure {
		http.SetCookie(w, &http.Cookie{
			Name: "__Secure-better-auth.session_token", Value: token, Path: "/", Expires: expires, MaxAge: maxAge,
			HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: true,
		})
		http.SetCookie(w, &http.Cookie{
			Name: "__Host-better-auth.session_token", Value: token, Path: "/", Expires: expires, MaxAge: maxAge,
			HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: true,
		})
	}
}

func (s *Server) baClearSessionCookies(w http.ResponseWriter, r *http.Request) {
	secure := strings.HasPrefix(s.Cfg.AppURL, "https://")
	domain := s.Cfg.CookieDomain
	expired := time.Unix(1, 0)
	for _, name := range append([]string{auth.CookieName}, s.baSessionCookieNames()...) {
		secureCookie := secure || strings.HasPrefix(name, "__Secure-") || strings.HasPrefix(name, "__Host-")
		c := &http.Cookie{Name: name, Value: "", Path: "/", Expires: expired, MaxAge: -1,
			HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secureCookie}
		if !strings.HasPrefix(name, "__Host-") && !strings.HasPrefix(name, "__Secure-") {
			c.Domain = domain
		}
		http.SetCookie(w, c)
	}
}

func clientIPOf(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && ip != "" {
		return ip
	}
	return r.RemoteAddr
}

func (s *Server) baCreateSession(w http.ResponseWriter, r *http.Request, u *store.User) (string, *store.Session, error) {
	token := security.Token(32)
	id := security.NewID()
	sess, err := s.Store.CreateSession(r.Context(), id, security.HashToken(token), u.ID,
		clientIPOf(r), r.UserAgent(), s.Cfg.SessionTTL)
	if err != nil {
		return "", nil, err
	}
	s.baSetSessionCookies(w, r, token)
	return token, sess, nil
}

func (s *Server) baReadSession(r *http.Request) (*store.User, *store.Session) {
	if u := authUser(r); u != nil {
		return u, auth.SessionFrom(r.Context())
	}
	for _, name := range s.baSessionCookieNames() {
		c, err := r.Cookie(name)
		if err != nil || c.Value == "" {
			continue
		}
		val := c.Value
		if u, sess, err := s.Store.UserBySessionToken(r.Context(), security.HashToken(val)); err == nil {
			return u, sess
		}
		// better-auth may sign the cookie as token.signature.
		if i := strings.LastIndex(val, "."); i > 0 {
			if u, sess, err := s.Store.UserBySessionToken(r.Context(), security.HashToken(val[:i])); err == nil {
				return u, sess
			}
		}
	}
	return nil, nil
}

func (s *Server) baUserPayload(r *http.Request, u *store.User) map[string]any {
	prefs, _ := s.Store.PreferenceMap(r.Context(), u.ID)
	timezone := "UTC"
	if v, ok := prefs["timezone"].(string); ok && v != "" {
		timezone = v
	}
	role := "user"
	switch u.Role {
	case "admin", "owner", "god":
		role = "god"
	}
	if u.IsAgent {
		role = "user"
	}
	return map[string]any{
		"id": u.ID, "name": u.Name, "email": u.Email, "emailVerified": u.EmailVerified,
		"image": store.AvatarImage(u.ID, u.Image), "createdAt": u.CreatedAt, "updatedAt": u.UpdatedAt,
		"username": u.Username, "displayUsername": u.DisplayUsername, "role": role,
		"active": u.Active, "isAgent": u.IsAgent, "timezone": timezone,
	}
}

func (s *Server) baSessionPayload(r *http.Request, u *store.User, sess *store.Session) map[string]any {
	if sess != nil {
		return map[string]any{
			"id": sess.ID, "userId": u.ID, "expiresAt": sess.ExpiresAt,
			"createdAt": sess.CreatedAt, "updatedAt": sess.CreatedAt,
			"ipAddress": clientIPOf(r), "userAgent": r.UserAgent(),
		}
	}
	return map[string]any{
		"id": "api-key", "userId": u.ID, "expiresAt": time.Now().Add(s.Cfg.SessionTTL),
		"createdAt": u.CreatedAt, "updatedAt": u.UpdatedAt,
		"ipAddress": clientIPOf(r), "userAgent": r.UserAgent(),
	}
}

func (s *Server) baSettings(r *http.Request) map[string]any {
	out := map[string]any{}
	if raw, err := s.Store.Setting(r.Context(), "god:auth-settings"); err == nil && raw != nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (s *Server) baRegistrationMode(r *http.Request) string {
	mode := "open"
	if !s.Cfg.AllowSignup {
		mode = "closed"
	}
	settings := s.baSettings(r)
	if v, ok := settings["registration"].(string); ok && v != "" {
		mode = v
	}
	if v, ok := settings["allowSignup"].(bool); ok {
		if v {
			mode = "open"
		} else {
			mode = "closed"
		}
	}
	return mode
}

func (s *Server) baEmailPasswordEnabled(r *http.Request) bool {
	settings := s.baSettings(r)
	if v, ok := settings["emailPassword"].(bool); ok {
		return v
	}
	return true
}

func (s *Server) baRequireVerification(r *http.Request) bool {
	settings := s.baSettings(r)
	v, _ := settings["requireEmailVerification"].(bool)
	return v
}

func (s *Server) baMagicLinkEnabled(r *http.Request) bool {
	settings := s.baSettings(r)
	v, _ := settings["magicLink"].(bool)
	if !v {
		return false
	}
	return s.Mail != nil && s.Mail.Enabled()
}

func (s *Server) baPersonalWorkspaces(r *http.Request) bool {
	settings := s.baSettings(r)
	if v, ok := settings["personalWorkspaces"].(bool); ok {
		return v
	}
	return true
}

func (s *Server) baDomainAllowed(r *http.Request, email string) bool {
	settings := s.baSettings(r)
	raw, ok := settings["allowedEmailDomains"].([]any)
	if !ok || len(raw) == 0 {
		return true
	}
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return false
	}
	domain := strings.ToLower(email[at+1:])
	for _, v := range raw {
		if s, ok := v.(string); ok && strings.EqualFold(strings.TrimSpace(s), domain) {
			return true
		}
	}
	return false
}

func (s *Server) baPendingInvite(r *http.Request, email string) bool {
	invites, err := s.Store.InvitesForEmail(r.Context(), email)
	if err != nil {
		return false
	}
	for _, inv := range invites {
		if inv.Status == "pending" {
			return true
		}
	}
	return false
}

func (s *Server) baCheckRegistration(r *http.Request, email string, addressProven bool) (string, string) {
	if !s.baDomainAllowed(r, email) {
		return "EMAIL_DOMAIN_NOT_ALLOWED", "This instance does not admit addresses at this domain"
	}
	mode := s.baRegistrationMode(r)
	if mode == "closed" {
		return "REGISTRATION_CLOSED", "Registration is closed on this instance"
	}
	if mode == "invite" && !s.baPendingInvite(r, email) {
		return "INVITE_ONLY", "This instance is invite-only. Ask a project owner to invite this address."
	}
	return "", ""
}

func baValidUsername(name string) bool {
	if len(name) < 3 || len(name) > 30 {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

func (s *Server) baUsernameTaken(r *http.Request, username string) bool {
	if _, err := s.Store.UserByUsername(r.Context(), username); err == nil {
		return true
	}
	return s.Store.UserAgentHandleTaken(r.Context(), username)
}

func (s *Server) baGenerateUsername(r *http.Request, email string) string {
	local := strings.ToLower(strings.Split(email, "@")[0])
	var b strings.Builder
	for _, ch := range local {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '.' || ch == '_' {
			b.WriteRune(ch)
		}
	}
	stem := b.String()
	if len(stem) > 27 {
		stem = stem[:27]
	}
	if stem == "" {
		stem = "user"
	}
	candidate := stem
	if len(candidate) < 3 {
		candidate = stem + randomDigits()
	}
	for i := 0; i < 30; i++ {
		if !s.baUsernameTaken(r, candidate) {
			return candidate
		}
		candidate = stem + randomDigits()
	}
	return stem + randomDigits()
}

func randomDigits() string {
	n := rand.Intn(900) + 100
	return string([]byte{'0' + byte(n/100%10), '0' + byte(n/10%10), '0' + byte(n%10)})
}

func (s *Server) baFreeSlug(r *http.Request, base string) string {
	base = security.Slug(base)
	if base == "" || base == "item" {
		base = "workspace"
	}
	slug := base
	for i := 0; i < 20; i++ {
		if !s.Store.WorkspaceSlugTaken(r.Context(), slug, 0) {
			return slug
		}
		slug = base + "-" + strings.ToLower(security.Token(2))
	}
	return base + "-" + strings.ToLower(security.Token(3))
}

func (s *Server) baEnsurePersonalWorkspace(r *http.Request, u *store.User, email, name string, pendingInvite bool) {
	// Skip if the account already owns a workspace.
	var owned int
	_ = s.Store.DB().QueryRowContext(r.Context(), `SELECT count(*) FROM workspace_manager WHERE user_id=$1 AND role='owner'`, u.ID).Scan(&owned)
	if owned > 0 {
		return
	}
	local := strings.ToLower(strings.Split(email, "@")[0])
	if local == "" {
		local = "user"
	}
	if s.baPersonalWorkspaces(r) {
		wsName := strings.TrimSpace(name)
		if wsName == "" {
			wsName = local
		}
		if len(wsName) > 60 {
			wsName = wsName[:60]
		}
		ws := &store.Workspace{Name: wsName, Slug: s.baFreeSlug(r, local), Color: "#7c5cff",
			TeamCreation: "everyone", MaxConcurrentRuns: 4, SharingEnabled: true}
		if err := s.Store.CreateWorkspace(r.Context(), ws); err == nil {
			_ = s.Store.AddWorkspaceManager(r.Context(), ws.ID, u.ID, "owner")
			if !pendingInvite {
				teamName := local
				if len(teamName) > 60 {
					teamName = teamName[:60]
				}
				team := &store.Team{WorkspaceID: ws.ID, Name: teamName, Slug: s.baFreeSlug(r, local), MCPEnabled: true}
				_ = s.Store.TeamCreateWithRole(r.Context(), team, u.ID)
			}
		}
	}
}

func (s *Server) baRequireSession(w http.ResponseWriter, r *http.Request) (*store.User, *store.Session, bool) {
	u, sess := s.baReadSession(r)
	if u == nil {
		_ = s.baFail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		return nil, nil, false
	}
	if !u.Active {
		_ = s.baFail(w, http.StatusForbidden, "ACCOUNT_DEACTIVATED", "This account is deactivated")
		return nil, nil, false
	}
	return u, sess, true
}

func (s *Server) baRejectAPIKey(w http.ResponseWriter, r *http.Request) bool {
	if strings.TrimSpace(r.Header.Get("X-API-Key")) != "" {
		_ = s.baFail(w, http.StatusForbidden, "API_KEY_NOT_ALLOWED", "An API key cannot manage the account. Sign in to do this.")
		return true
	}
	return false
}

// ---------------- sign-up / sign-in / sessions ----------------

func (s *Server) baSignUpEmail(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	var in struct {
		Email           string  `json:"email"`
		Password        string  `json:"password"`
		Name            string  `json:"name"`
		Username        string  `json:"username"`
		DisplayUsername string  `json:"displayUsername"`
		CallbackURL     string  `json:"callbackURL"`
		Image           *string `json:"image"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !validEmail(email) {
		return s.baFail(w, http.StatusBadRequest, "INVALID_EMAIL", "Enter a valid email address")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	if err := validatePassword(in.Password); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_PASSWORD", err.Error())
	}
	count, _ := s.Store.CountUsers(r.Context())
	if count > 0 {
		if code, msg := s.baCheckRegistration(r, email, false); code != "" {
			return s.baFail(w, http.StatusForbidden, code, msg)
		}
	}
	if _, err := s.Store.UserByEmail(r.Context(), email); err == nil {
		return s.baFail(w, http.StatusUnprocessableEntity, "USER_ALREADY_EXISTS_USE_ANOTHER_EMAIL", "User already exists. Use another email.")
	}
	username := ""
	if strings.TrimSpace(in.Username) != "" {
		username = strings.ToLower(strings.TrimSpace(in.Username))
		if !baValidUsername(username) {
			return s.baFail(w, http.StatusBadRequest, "INVALID_USERNAME", "Username must be 3-30 characters of letters, digits, dots, underscores or dashes")
		}
		if s.baUsernameTaken(r, username) {
			return s.baFail(w, http.StatusBadRequest, "USERNAME_IS_ALREADY_TAKEN", "Username is already taken. Please try another.")
		}
	} else {
		username = s.baGenerateUsername(r, email)
	}
	role := "member"
	if count == 0 {
		role = "admin"
	}
	hash, err := security.HashPassword(in.Password)
	if err != nil {
		return err
	}
	u := &store.User{ID: security.NewID(), Name: name, Email: email, EmailVerified: true,
		Role: role, Active: true, PasswordHash: &hash}
	u.Username, u.DisplayUsername = &username, &username
	if strings.TrimSpace(in.DisplayUsername) != "" {
		dn := strings.TrimSpace(in.DisplayUsername)
		u.DisplayUsername = &dn
	}
	if in.Image != nil {
		setUserImage(u, in.Image)
	}
	if err := s.Store.CreateUser(r.Context(), u); err != nil {
		return err
	}
	pendingInvite := s.baPendingInvite(r, email)
	s.baEnsurePersonalWorkspace(r, u, email, name, pendingInvite)
	payload := map[string]any{"user": s.baUserPayload(r, u)}
	if !s.baRequireVerification(r) {
		token, _, err := s.baCreateSession(w, r, u)
		if err != nil {
			return err
		}
		payload["token"] = token
	}
	baWriteJSON(w, http.StatusOK, payload)
	return nil
}

func (s *Server) baSignInEmail(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || in.Password == "" {
		return s.baFail(w, http.StatusBadRequest, "INVALID_EMAIL_OR_PASSWORD", "Invalid email or password")
	}
	if !s.baEmailPasswordEnabled(r) {
		return s.baFail(w, http.StatusForbidden, "PASSWORD_AUTH_DISABLED", "Password sign-in is disabled on this instance")
	}
	return s.baPasswordSignIn(w, r, email, in.Password, true)
}

func (s *Server) baSignInUsername(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	username := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(in.Username)), "@")
	if username == "" || in.Password == "" {
		return s.baFail(w, http.StatusBadRequest, "INVALID_USERNAME_OR_PASSWORD", "Invalid username or password")
	}
	if !s.baEmailPasswordEnabled(r) {
		return s.baFail(w, http.StatusForbidden, "PASSWORD_AUTH_DISABLED", "Password sign-in is disabled on this instance")
	}
	return s.baPasswordSignIn(w, r, username, in.Password, false)
}

func (s *Server) baPasswordSignIn(w http.ResponseWriter, r *http.Request, identifier, password string, byEmail bool) error {
	key := clientIPOf(r) + "|" + strings.ToLower(identifier)
	if !authAllow(key) {
		return s.baFail(w, http.StatusTooManyRequests, "TOO_MANY_REQUESTS", "Too many attempts. Try again in 15 minutes.")
	}
	var u *store.User
	var err error
	if byEmail {
		u, err = s.Store.UserByEmail(r.Context(), identifier)
	} else {
		u, err = s.Store.UserByUsername(r.Context(), identifier)
	}
	if err != nil || u == nil || u.IsAgent || u.PasswordHash == nil || !security.CheckPassword(*u.PasswordHash, password) {
		authFail(key)
		code := "INVALID_EMAIL_OR_PASSWORD"
		msg := "Invalid email or password"
		if !byEmail {
			code = "INVALID_USERNAME_OR_PASSWORD"
			msg = "Invalid username or password"
		}
		return s.baFail(w, http.StatusUnauthorized, code, msg)
	}
	if !u.Active {
		return s.baFail(w, http.StatusForbidden, "ACCOUNT_DEACTIVATED", "This account is deactivated")
	}
	if s.baRequireVerification(r) && !u.EmailVerified {
		return s.baFail(w, http.StatusForbidden, "EMAIL_NOT_VERIFIED", "Confirm your email address before signing in")
	}
	authClear(key)
	token, _, err := s.baCreateSession(w, r, u)
	if err != nil {
		return err
	}
	baWriteJSON(w, http.StatusOK, map[string]any{
		"token": token, "user": s.baUserPayload(r, u),
	})
	return nil
}

func (s *Server) baSignOut(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if u, sess := s.baReadSession(r); sess != nil {
		_ = s.Store.DeleteSession(r.Context(), sess.ID)
	} else if u != nil {
		_ = u
	}
	s.Auth.Logout(w, r)
	s.baClearSessionCookies(w, r)
	baWriteJSON(w, http.StatusOK, map[string]any{"success": true})
	return nil
}

func (s *Server) baGetSession(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	u, sess := s.baReadSession(r)
	if u == nil || !u.Active {
		baWriteJSON(w, http.StatusOK, nil)
		return nil
	}
	baWriteJSON(w, http.StatusOK, map[string]any{
		"session": s.baSessionPayload(r, u, sess),
		"user":    s.baUserPayload(r, u),
	})
	return nil
}

func (s *Server) baUpdateUser(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	u, _, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	var in struct {
		Name            *string `json:"name"`
		Email           *string `json:"email"`
		Image           *string `json:"image"`
		Username        *string `json:"username"`
		DisplayUsername *string `json:"displayUsername"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return s.baFail(w, http.StatusBadRequest, "INVALID_NAME", "Name cannot be empty")
		}
		u.Name = name
	}
	if in.Username != nil {
		username := strings.ToLower(strings.TrimSpace(*in.Username))
		if username != "" {
			if !baValidUsername(username) {
				return s.baFail(w, http.StatusBadRequest, "INVALID_USERNAME", "Username must be 3-30 characters of letters, digits, dots, underscores or dashes")
			}
			if other, err := s.Store.UserByUsername(r.Context(), username); err == nil && other.ID != u.ID {
				return s.baFail(w, http.StatusBadRequest, "USERNAME_IS_ALREADY_TAKEN", "Username is already taken. Please try another.")
			}
			if s.Store.UserAgentHandleTaken(r.Context(), username) {
				return s.baFail(w, http.StatusBadRequest, "USERNAME_IS_ALREADY_TAKEN", "Username is already taken. Please try another.")
			}
			u.Username = &username
			if in.DisplayUsername == nil || strings.TrimSpace(*in.DisplayUsername) == "" {
				u.DisplayUsername = &username
			}
		}
	}
	if in.DisplayUsername != nil && strings.TrimSpace(*in.DisplayUsername) != "" {
		dn := strings.TrimSpace(*in.DisplayUsername)
		u.DisplayUsername = &dn
	}
	if in.Image != nil {
		setUserImage(u, in.Image)
	}
	if err := s.Store.UpdateUser(r.Context(), u); err != nil {
		return err
	}
	baWriteJSON(w, http.StatusOK, map[string]any{"status": true, "user": s.baUserPayload(r, u)})
	return nil
}

func (s *Server) baChangePassword(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	u, sess, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	var in struct {
		CurrentPassword     string `json:"currentPassword"`
		NewPassword         string `json:"newPassword"`
		RevokeOtherSessions *bool  `json:"revokeOtherSessions"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	if u.PasswordHash != nil && !security.CheckPassword(*u.PasswordHash, in.CurrentPassword) {
		return s.baFail(w, http.StatusBadRequest, "INVALID_PASSWORD", "Current password is incorrect")
	}
	if err := validatePassword(in.NewPassword); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_PASSWORD", err.Error())
	}
	hash, _ := security.HashPassword(in.NewPassword)
	if err := s.Store.SetPassword(r.Context(), u.ID, hash); err != nil {
		return err
	}
	revoke := true
	if in.RevokeOtherSessions != nil {
		revoke = *in.RevokeOtherSessions
	}
	if revoke {
		keep := ""
		if sess != nil {
			keep = sess.ID
		}
		_ = s.Store.DeleteOtherSessions(r.Context(), u.ID, keep)
	}
	baWriteJSON(w, http.StatusOK, map[string]any{"status": true})
	return nil
}

// ---------------- password reset / verification / magic link ----------------

func (s *Server) baRequestPasswordReset(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	if !s.baEmailPasswordEnabled(r) {
		return s.baFail(w, http.StatusForbidden, "PASSWORD_AUTH_DISABLED", "Password sign-in is disabled on this instance")
	}
	var in struct {
		Email       string `json:"email"`
		RedirectTo  string `json:"redirectTo"`
		CallbackURL string `json:"callbackURL"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if validEmail(email) {
		if u, err := s.Store.UserByEmail(r.Context(), email); err == nil && !u.IsAgent {
			token := security.Token(32)
			_ = s.Store.CreateVerification(r.Context(), security.NewID(), "reset", u.Email, token, time.Hour)
			redirect := in.RedirectTo
			if redirect == "" {
				redirect = in.CallbackURL
			}
			redirect = s.trustedRedirect(redirect, s.Cfg.AppURL+"/reset-password")
			sep := "?"
			if strings.Contains(redirect, "?") {
				sep = "&"
			}
			link := redirect + sep + "token=" + url.QueryEscape(token)
			go s.Mail.Send(u.Email, "Reset your password", "Reset your itsplan password:\n"+link,
				"<p>Open this link to reset your password: <a href=\""+link+"\">Reset password</a></p>")
		}
	}
	baWriteJSON(w, http.StatusOK, map[string]any{"status": true})
	return nil
}

func (s *Server) baSendVerificationEmail(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	var in struct {
		Email       string `json:"email"`
		CallbackURL string `json:"callbackURL"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if s.baRequireVerification(r) && validEmail(email) {
		if u, err := s.Store.UserByEmail(r.Context(), email); err == nil && !u.EmailVerified {
			token := security.Token(32)
			_ = s.Store.CreateVerification(r.Context(), security.NewID(), "verify", u.Email, token, 24*time.Hour)
			callback := s.trustedRedirect(in.CallbackURL, s.Cfg.AppURL+"/login?verified=1")
			link := s.Cfg.AppURL + "/api/auth/verify-email?token=" + url.QueryEscape(token) + "&callbackURL=" + url.QueryEscape(callback)
			go s.Mail.Send(u.Email, "Confirm your email address", "Confirm your email:\n"+link,
				"<p><a href=\""+link+"\">Confirm your email address</a></p>")
		}
	}
	baWriteJSON(w, http.StatusOK, map[string]any{"status": true})
	return nil
}

func (s *Server) baVerifyEmail(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	token := r.URL.Query().Get("token")
	callback := s.trustedRedirect(r.URL.Query().Get("callbackURL"), "")
	email, _, err := s.Store.ConsumeVerification(r.Context(), "verify", token)
	if err != nil {
		if callback != "" {
			http.Redirect(w, r, appendQuery(callback, "error", "INVALID_TOKEN"), http.StatusFound)
			return nil
		}
		return s.baFail(w, http.StatusBadRequest, "INVALID_TOKEN", "This verification link is invalid or has expired")
	}
	if u, err := s.Store.UserByEmail(r.Context(), email); err == nil {
		_ = s.Store.UserEmailVerifiedByID(r.Context(), u.ID)
	}
	if callback == "" {
		callback = s.Cfg.AppURL + "/login?verified=1"
	}
	http.Redirect(w, r, appendQuery(callback, "verified", "1"), http.StatusFound)
	return nil
}

func (s *Server) baSendMagicLink(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	if !s.baMagicLinkEnabled(r) {
		return s.baFail(w, http.StatusForbidden, "MAGIC_LINK_DISABLED", "Magic links are disabled on this instance")
	}
	var in struct {
		Email            string `json:"email"`
		CallbackURL      string `json:"callbackURL"`
		ErrorCallbackURL string `json:"errorCallbackURL"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !validEmail(email) {
		return s.baFail(w, http.StatusBadRequest, "INVALID_EMAIL", "Enter a valid email address")
	}
	if _, err := s.Store.UserByEmail(r.Context(), email); err != nil {
		if code, msg := s.baCheckRegistration(r, email, true); code != "" {
			if errorCallback := s.trustedRedirect(in.ErrorCallbackURL, ""); errorCallback != "" {
				// The better-auth client follows a redirect URL when one is returned.
				baWriteJSON(w, http.StatusOK, map[string]any{"url": appendQuery(errorCallback, "error", code), "redirect": true})
				return nil
			}
			return s.baFail(w, http.StatusForbidden, code, msg)
		}
	}
	token := security.Token(32)
	_ = s.Store.CreateVerification(r.Context(), security.NewID(), "magic", email, token, 10*time.Minute)
	callback := s.trustedRedirect(in.CallbackURL, s.Cfg.AppURL+"/")
	verify := s.Cfg.FirstOrigin() + "/api/auth/magic-link/verify?token=" + url.QueryEscape(token) + "&callbackURL=" + url.QueryEscape(callback)
	if in.ErrorCallbackURL != "" {
		verify += "&errorCallbackURL=" + url.QueryEscape(in.ErrorCallbackURL)
	}
	go s.Mail.Send(email, "Your sign-in link", "Sign in to itsplan:\n"+verify,
		"<p><a href=\""+verify+"\">Sign in</a></p>")
	baWriteJSON(w, http.StatusOK, map[string]any{"status": true})
	return nil
}

func appendQuery(raw, key, value string) string {
	sep := "?"
	if strings.Contains(raw, "?") {
		sep = "&"
	}
	return raw + sep + url.QueryEscape(key) + "=" + url.QueryEscape(value)
}

func (s *Server) baVerifyMagicLink(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	token := r.URL.Query().Get("token")
	callback := s.trustedRedirect(r.URL.Query().Get("callbackURL"), "")
	errorCallback := s.trustedRedirect(r.URL.Query().Get("errorCallbackURL"), s.Cfg.AppURL+"/login")
	email, _, err := s.Store.ConsumeVerification(r.Context(), "magic", token)
	if err != nil {
		http.Redirect(w, r, appendQuery(errorCallback, "error", "INVALID_TOKEN"), http.StatusFound)
		return nil
	}
	u, err := s.Store.UserByEmail(r.Context(), email)
	if err != nil {
		if code, _ := s.baCheckRegistration(r, email, true); code != "" {
			http.Redirect(w, r, appendQuery(errorCallback, "error", code), http.StatusFound)
			return nil
		}
		count, _ := s.Store.CountUsers(r.Context())
		role := "member"
		if count == 0 {
			role = "admin"
		}
		name := strings.Split(email, "@")[0]
		username := s.baGenerateUsername(r, email)
		hash, _ := security.HashPassword(security.Token(24))
		u = &store.User{ID: security.NewID(), Name: name, Email: email, EmailVerified: true,
			Role: role, Active: true, PasswordHash: &hash}
		u.Username, u.DisplayUsername = &username, &username
		if err := s.Store.CreateUser(r.Context(), u); err != nil {
			return err
		}
		s.baEnsurePersonalWorkspace(r, u, email, name, s.baPendingInvite(r, email))
	} else if !u.Active {
		http.Redirect(w, r, appendQuery(errorCallback, "error", "ACCOUNT_DEACTIVATED"), http.StatusFound)
		return nil
	}
	if _, _, err := s.baCreateSession(w, r, u); err != nil {
		return err
	}
	if callback == "" {
		callback = s.Cfg.FirstOrigin() + "/"
	}
	http.Redirect(w, r, callback, http.StatusFound)
	return nil
}

// ---------------- social / accounts / passkeys ----------------

// oidcConfig is the merged environment + admin-setting configuration for one
// federated sign-in provider.
type oidcConfig struct {
	Enabled      bool
	Issuer       string
	ClientID     string
	ClientSecret string
	Label        string
	Scopes       []string
	UsePKCE      bool
	RedirectURL  string
}

// issuerFromDiscovery accepts either an issuer URL or a full discovery URL and
// returns the issuer (the discovery suffix is stripped).
func issuerFromDiscovery(raw string) string {
	v := strings.TrimRight(strings.TrimSpace(raw), "/")
	if i := strings.Index(strings.ToLower(v), "/.well-known/"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimRight(v, "/")
}

func settingStrings(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v := stringValue(m[k]); strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// oidcConfigFor merges env defaults with the god:* settings row. A database
// value always wins over the environment so an admin can enable, disable or
// re-point a provider without restarting; a DB-enabled provider does NOT
// require the env issuer.
func (s *Server) oidcConfigFor(r *http.Request, provider string) oidcConfig {
	out := oidcConfig{
		Enabled:      s.Cfg.OIDCIssuer != "",
		Issuer:       s.Cfg.OIDCIssuer,
		ClientID:     s.Cfg.OIDCClientID,
		ClientSecret: s.Cfg.OIDCClientSecret,
		Label:        s.Cfg.OIDCName,
		Scopes:       s.Cfg.OIDCScopes,
		UsePKCE:      s.Cfg.OIDCUsePKCE,
		RedirectURL:  s.Cfg.OIDCRedirectURL,
	}
	settingKey := "god:oidc-settings"
	if provider == "google" {
		out = oidcConfig{
			Issuer:  "https://accounts.google.com",
			Label:   "Google",
			Scopes:  []string{"openid", "email", "profile"},
			UsePKCE: true,
		}
		settingKey = "god:google-settings"
	}
	raw, err := s.Store.Setting(r.Context(), settingKey)
	if err == nil && raw != nil {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil {
			if v, ok := m["enabled"].(bool); ok {
				out.Enabled = v
			}
			if v := issuerFromDiscovery(settingStrings(m, "discoveryUrl", "issuer", "issuerUrl")); v != "" {
				out.Issuer = v
			}
			if v := settingStrings(m, "clientId", "clientID"); v != "" {
				out.ClientID = v
			}
			if v := settingStrings(m, "clientSecret"); v != "" {
				out.ClientSecret = v
			}
			if v := settingStrings(m, "label", "name", "displayName"); v != "" {
				out.Label = v
			}
			if v := settingStrings(m, "redirectUrl", "redirectUri", "redirectURL"); v != "" {
				out.RedirectURL = v
			}
			if arr, ok := m["scopes"].([]any); ok && len(arr) > 0 {
				var scopes []string
				for _, item := range arr {
					if v := stringValue(item); v != "" {
						scopes = append(scopes, v)
					}
				}
				if len(scopes) > 0 {
					out.Scopes = scopes
				}
			}
			if v, ok := m["usePKCE"].(bool); ok {
				out.UsePKCE = v
			} else if v, ok := m["pkce"].(bool); ok {
				out.UsePKCE = v
			}
		}
	}
	if out.RedirectURL == "" {
		out.RedirectURL = s.Cfg.FirstOrigin() + "/api/auth/oauth2/callback/" + provider
	}
	return out
}

// oidcProviderReady reports whether a provider has the minimum settings.
func oidcProviderReady(c oidcConfig) bool {
	return c.Enabled && c.Issuer != "" && c.ClientID != ""
}

// oidcProviderFor builds the provider for a callback/sign-in request. A nil
// provider means the provider is disabled or incomplete.
func (s *Server) oidcProviderFor(r *http.Request, provider string) (*auth.OIDCProvider, oidcConfig) {
	cfg := s.oidcConfigFor(r, provider)
	if !oidcProviderReady(cfg) {
		return nil, cfg
	}
	return auth.NewOIDC(cfg.Issuer, cfg.ClientID, cfg.ClientSecret, cfg.Scopes, cfg.UsePKCE, cfg.RedirectURL), cfg
}

func (s *Server) baProviderConfigured(r *http.Request, provider string) (bool, string) {
	cfg := s.oidcConfigFor(r, provider)
	return oidcProviderReady(cfg), cfg.Label
}

// baSafeRedirect only returns local paths or same-origin URLs.
func (s *Server) baSafeRedirect(r *http.Request, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "/"
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return raw
	}
	if u, err := url.Parse(raw); err == nil && u.Host != "" && s.baOriginAllowed(r, u.Scheme+"://"+u.Host) {
		return raw
	}
	return "/"
}

func (s *Server) baSignInSocial(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	var in struct {
		Provider    string `json:"provider"`
		CallbackURL string `json:"callbackURL"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	switch provider {
	case "oidc", "google":
	default:
		return s.baFail(w, http.StatusBadRequest, "INVALID_PROVIDER", "Unknown sign-in provider")
	}
	p, cfg := s.oidcProviderFor(r, provider)
	if p == nil {
		code := "OIDC_DISABLED"
		if provider == "google" {
			code = "GOOGLE_DISABLED"
		}
		return s.baFail(w, http.StatusForbidden, code, "This sign-in provider is disabled on this instance")
	}
	state := security.Token(24)
	nonce := security.Token(24)
	verifier := ""
	if cfg.UsePKCE {
		verifier = auth.PKCEVerifier()
	}
	redirectTo := s.baSafeRedirect(r, in.CallbackURL)
	if err := s.Store.SaveOAuthState(r.Context(), store.OAuthState{
		State: state, Provider: provider, Nonce: nonce, Verifier: verifier, RedirectTo: redirectTo,
	}); err != nil {
		return err
	}
	authURL, err := p.AuthURL(r.Context(), state, nonce, verifier)
	if err != nil {
		s.Logger.Warn("oidc authorize url", "provider", provider, "err", err)
		return s.baFail(w, http.StatusBadGateway, "OAUTH_START_FAILED", "Could not reach the sign-in provider")
	}
	baWriteJSON(w, http.StatusOK, map[string]any{"url": authURL, "redirect": true})
	return nil
}

func (s *Server) baLinkSocial(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	u, _, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	var in struct {
		Provider    string `json:"provider"`
		CallbackURL string `json:"callbackURL"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	switch provider {
	case "oidc", "google":
	default:
		return s.baFail(w, http.StatusBadRequest, "INVALID_PROVIDER", "Unknown sign-in provider")
	}
	p, cfg := s.oidcProviderFor(r, provider)
	if p == nil {
		return s.baFail(w, http.StatusForbidden, "PROVIDER_DISABLED", "This sign-in provider is disabled on this instance")
	}
	state := security.Token(24)
	nonce := security.Token(24)
	verifier := ""
	if cfg.UsePKCE {
		verifier = auth.PKCEVerifier()
	}
	userID := u.ID
	if err := s.Store.SaveOAuthState(r.Context(), store.OAuthState{
		State: state, Provider: provider, Nonce: nonce, Verifier: verifier,
		RedirectTo: s.baSafeRedirect(r, in.CallbackURL), LinkUserID: &userID,
	}); err != nil {
		return err
	}
	authURL, err := p.AuthURL(r.Context(), state, nonce, verifier)
	if err != nil {
		return s.baFail(w, http.StatusBadGateway, "OAUTH_START_FAILED", "Could not reach the sign-in provider")
	}
	baWriteJSON(w, http.StatusOK, map[string]any{"url": authURL, "redirect": true})
	return nil
}

// baOAuthCallback completes the authorization-code flow for OIDC/Google.
func (s *Server) baOAuthCallback(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	provider := strings.ToLower(strings.TrimSpace(r.PathValue("provider")))
	fail := func(code string) error {
		target := s.Cfg.FirstOrigin() + "/login?error=" + url.QueryEscape(code)
		http.Redirect(w, r, target, http.StatusFound)
		return nil
	}
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		return fail("OAUTH_" + strings.ToUpper(errParam))
	}
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if state == "" || code == "" {
		return fail("INVALID_OAUTH_STATE")
	}
	st, err := s.Store.ConsumeOAuthState(r.Context(), state)
	if err != nil {
		return fail("INVALID_OAUTH_STATE")
	}
	if st.Provider != provider {
		return fail("PROVIDER_MISMATCH")
	}
	p, _ := s.oidcProviderFor(r, provider)
	if p == nil {
		return fail("PROVIDER_DISABLED")
	}
	tokens, err := p.Exchange(r.Context(), code, st.Verifier)
	if err != nil {
		s.Logger.Warn("oidc token exchange", "provider", provider, "err", err)
		return fail("TOKEN_EXCHANGE_FAILED")
	}
	if tokens.IDToken == "" {
		return fail("MISSING_ID_TOKEN")
	}
	claims, err := p.ValidateIDToken(r.Context(), tokens.IDToken, st.Nonce)
	if err != nil {
		s.Logger.Warn("oidc id token", "provider", provider, "err", err)
		return fail("INVALID_ID_TOKEN")
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	emailVerified := claims.EmailVerified
	name := strings.TrimSpace(claims.Name)
	picture := claims.Picture
	if tokens.AccessToken != "" {
		if info, err := p.UserInfo(r.Context(), tokens.AccessToken); err == nil {
			if v := stringValue(info["email"]); v != "" {
				email = strings.ToLower(strings.TrimSpace(v))
			}
			if v, ok := info["email_verified"].(bool); ok {
				emailVerified = v
			}
			if v := stringValue(info["name"]); v != "" {
				name = v
			}
			if v := stringValue(info["picture"]); v != "" {
				picture = v
			}
		}
	}
	if name == "" {
		if claims.PreferredUsername != "" {
			name = claims.PreferredUsername
		} else if email != "" {
			name = strings.Split(email, "@")[0]
		}
	}
	issuer := strings.TrimRight(claims.Issuer, "/")

	// Explicit linking from an authenticated session wins over sign-in.
	if st.LinkUserID != nil {
		u, err := s.Store.UserByID(r.Context(), *st.LinkUserID)
		if err != nil {
			return fail("ACCOUNT_NOT_FOUND")
		}
		if linked, err := s.Store.OIDCIdentityUser(r.Context(), issuer, claims.Sub); err == nil && linked != "" && linked != u.ID {
			return fail("IDENTITY_ALREADY_LINKED")
		}
		if err := s.Store.UpsertOIDCIdentity(r.Context(), u.ID, issuer, claims.Sub, email, name, picture); err != nil {
			return fail("LINK_FAILED")
		}
		http.Redirect(w, r, s.baSafeRedirect(r, st.RedirectTo), http.StatusFound)
		return nil
	}

	var u *store.User
	if userID, err := s.Store.OIDCIdentityUser(r.Context(), issuer, claims.Sub); err == nil && userID != "" {
		u, err = s.Store.UserByID(r.Context(), userID)
		if err != nil || u == nil {
			return fail("ACCOUNT_NOT_FOUND")
		}
	} else if email != "" {
		if existing, err := s.Store.UserByEmail(r.Context(), email); err == nil && existing != nil {
			if !emailVerified {
				return fail("EMAIL_NOT_VERIFIED")
			}
			u = existing
			_ = s.Store.UpsertOIDCIdentity(r.Context(), u.ID, issuer, claims.Sub, email, name, picture)
		}
	}
	if u == nil {
		if email == "" {
			return fail("EMAIL_REQUIRED")
		}
		if code, _ := s.baCheckRegistration(r, email, true); code != "" {
			return fail(code)
		}
		count, _ := s.Store.CountUsers(r.Context())
		role := "member"
		if count == 0 {
			role = "admin"
		}
		username := s.baGenerateUsername(r, email)
		u = &store.User{ID: security.NewID(), Name: name, Email: email, EmailVerified: emailVerified,
			Role: role, Active: true}
		u.Username, u.DisplayUsername = &username, &username
		if picture != "" {
			u.Image = &picture
		}
		if err := s.Store.CreateUser(r.Context(), u); err != nil {
			return fail("SIGNUP_FAILED")
		}
		if err := s.Store.UpsertOIDCIdentity(r.Context(), u.ID, issuer, claims.Sub, email, name, picture); err != nil {
			s.Logger.Warn("oidc identity link", "err", err)
		}
		s.baEnsurePersonalWorkspace(r, u, email, name, s.baPendingInvite(r, email))
	}
	if !u.Active {
		return fail("ACCOUNT_DEACTIVATED")
	}
	if _, _, err := s.baCreateSession(w, r, u); err != nil {
		return err
	}
	http.Redirect(w, r, s.baSafeRedirect(r, st.RedirectTo), http.StatusFound)
	return nil
}

func (s *Server) baListAccounts(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	u, _, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	out := []map[string]any{}
	if u.PasswordHash != nil {
		out = append(out, map[string]any{
			"id": "credential:" + u.ID, "providerId": "credential", "accountId": u.Email,
			"userId": u.ID, "createdAt": u.CreatedAt, "updatedAt": u.UpdatedAt,
		})
	}
	if identities, err := s.Store.OIDCIdentitiesForUser(r.Context(), u.ID); err == nil {
		out = append(out, identities...)
	}
	baWriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) baUnlinkAccount(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	u, _, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	var in struct {
		ProviderID string `json:"providerId"`
		AccountID  string `json:"accountId"`
	}
	_ = baDecodeOptional(r, &in)
	provider := strings.ToLower(strings.TrimSpace(in.ProviderID))
	identityProvider := provider == "oidc" || provider == "google" ||
		strings.Contains(provider, "oidc") || strings.Contains(provider, "google")
	if !identityProvider {
		return s.baFail(w, http.StatusBadRequest, "CANNOT_UNLINK_LAST_ACCOUNT", "Cannot unlink the last sign-in method")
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
		return s.baFail(w, http.StatusNotFound, "ACCOUNT_NOT_FOUND", "Account not found")
	}
	if u.PasswordHash == nil && len(identities) <= 1 {
		return s.baFail(w, http.StatusBadRequest, "CANNOT_UNLINK_LAST_ACCOUNT", "Cannot unlink the last sign-in method")
	}
	if err := s.Store.DeleteOIDCIdentity(r.Context(), u.ID, subject); err != nil {
		return err
	}
	baWriteJSON(w, http.StatusOK, map[string]any{"success": true})
	return nil
}

func (s *Server) baAccountInfo(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	u, _, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	id := r.URL.Query().Get("accountId")
	if id == "" {
		var body struct {
			AccountID string `json:"accountId"`
		}
		_ = baDecodeOptional(r, &body)
		id = body.AccountID
	}
	if id != "" && !strings.HasSuffix(id, u.Email) {
		return s.baFail(w, http.StatusNotFound, "ACCOUNT_NOT_FOUND", "Account not found")
	}
	baWriteJSON(w, http.StatusOK, map[string]any{"user": map[string]any{
		"id": u.ID, "email": u.Email, "name": u.Name,
	}})
	return nil
}

func (s *Server) baListPasskeys(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if _, _, ok := s.baRequireSession(w, r); !ok {
		return nil
	}
	baWriteJSON(w, http.StatusOK, []any{})
	return nil
}

func (s *Server) baPasskeyUnsupported(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	if _, _, ok := s.baRequireSession(w, r); !ok {
		return nil
	}
	return s.baFail(w, http.StatusBadRequest, "PASSKEYS_UNSUPPORTED", "Passkeys are not supported on this instance")
}

// ---------------- API key plugin ----------------

const baAPIKeyDefaultExpiresIn = 90 * 24 * 3600
const baAPIKeyMaxExpiresInDays = 365

func (s *Server) baAPIKeyPayload(k store.APIKey, key string) map[string]any {
	enabled := k.ExpiresAt == nil || k.ExpiresAt.After(time.Now())
	out := map[string]any{
		"id": k.ID, "userId": k.UserID, "name": k.Name, "start": k.Prefix,
		"prefix": k.Prefix, "createdAt": k.CreatedAt, "updatedAt": k.CreatedAt,
		"expiresAt": k.ExpiresAt, "enabled": enabled, "lastUsedAt": k.LastUsedAt,
	}
	if key != "" {
		out["key"] = key
	}
	return out
}

func (s *Server) authCreateAPIKey(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	u, _, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	var in struct {
		Name      string   `json:"name"`
		ExpiresIn *float64 `json:"expiresIn"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return s.baFail(w, http.StatusBadRequest, "INVALID_NAME", "Name the key")
	}
	expiresSec := float64(baAPIKeyDefaultExpiresIn)
	maxSec := float64(baAPIKeyMaxExpiresInDays) * 24 * 3600
	if in.ExpiresIn != nil {
		if *in.ExpiresIn <= 0 || *in.ExpiresIn > maxSec {
			return s.baFail(w, http.StatusBadRequest, "INVALID_EXPIRES_IN", "Key lifetime must be at most 365 days")
		}
		expiresSec = *in.ExpiresIn
	}
	expires := time.Now().Add(time.Duration(expiresSec) * time.Second)
	secret := "itp_" + security.Token(48)
	prefix := secret[:8]
	id := security.NewID()
	if err := s.Store.CreateAPIKey(r.Context(), id, u.ID, name, prefix, security.HashToken(secret), &expires); err != nil {
		return err
	}
	k, err := s.Store.APIKeyByID(r.Context(), id, u.ID)
	if err != nil {
		return err
	}
	baWriteJSON(w, http.StatusOK, s.baAPIKeyPayload(*k, secret))
	return nil
}

func (s *Server) authListAPIKeys(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	u, _, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	keys, err := s.Store.ListAPIKeys(r.Context(), u.ID)
	if err != nil {
		return err
	}
	// better-auth api-key list shape: {apiKeys,total,page,pageSize,totalPages}.
	limit := 10
	offset := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	total := len(keys)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	pageKeys := keys[offset:end]
	list := make([]map[string]any, 0, len(pageKeys))
	for _, k := range pageKeys {
		list = append(list, s.baAPIKeyPayload(k, ""))
	}
	totalPages := 1
	if limit > 0 && total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	baWriteJSON(w, http.StatusOK, map[string]any{
		"apiKeys": list, "total": total, "page": offset/limit + 1, "pageSize": limit,
		"totalPages": totalPages,
	})
	return nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (s *Server) authGetAPIKey(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	u, _, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	id := r.URL.Query().Get("keyId")
	if id == "" {
		id = r.URL.Query().Get("id")
	}
	if id == "" && r.Method == http.MethodPost {
		var in struct {
			KeyID string `json:"keyId"`
			ID    string `json:"id"`
		}
		_ = baDecodeOptional(r, &in)
		id = in.KeyID
		if id == "" {
			id = in.ID
		}
	}
	if id == "" {
		return s.baFail(w, http.StatusBadRequest, "INVALID_KEY_ID", "keyId is required")
	}
	k, err := s.Store.APIKeyByID(r.Context(), id, u.ID)
	if err != nil {
		return s.baFail(w, http.StatusNotFound, "API_KEY_NOT_FOUND", "API key not found")
	}
	baWriteJSON(w, http.StatusOK, s.baAPIKeyPayload(*k, ""))
	return nil
}

func (s *Server) authDeleteAPIKey(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	u, _, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	var in struct {
		KeyID string `json:"keyId"`
		ID    string `json:"id"`
	}
	if err := baDecodeOptional(r, &in); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	id := in.KeyID
	if id == "" {
		id = in.ID
	}
	if id == "" {
		return s.baFail(w, http.StatusBadRequest, "INVALID_KEY_ID", "keyId is required")
	}
	if err := s.Store.DeleteAPIKey(r.Context(), id, u.ID); err != nil {
		if store.IsNotFound(err) {
			return s.baFail(w, http.StatusNotFound, "API_KEY_NOT_FOUND", "API key not found")
		}
		return err
	}
	baWriteJSON(w, http.StatusOK, map[string]any{"success": true})
	return nil
}

func (s *Server) authUpdateAPIKey(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	if s.baRejectAPIKey(w, r) {
		return nil
	}
	u, _, ok := s.baRequireSession(w, r)
	if !ok {
		return nil
	}
	var raw map[string]any
	if err := baDecodeOptional(r, &raw); err != nil {
		return s.baFail(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
	}
	if _, has := raw["expiresIn"]; has {
		return s.baFail(w, http.StatusForbidden, "API_KEY_EXPIRY_IMMUTABLE", "The expiry of an API key cannot be changed. Create a new key instead.")
	}
	id := ""
	if v, ok := raw["keyId"].(string); ok {
		id = v
	}
	if id == "" {
		if v, ok := raw["id"].(string); ok {
			id = v
		}
	}
	if id == "" {
		return s.baFail(w, http.StatusBadRequest, "INVALID_KEY_ID", "keyId is required")
	}
	if name, ok := raw["name"].(string); ok && strings.TrimSpace(name) != "" {
		if err := s.Store.UpdateAPIKeyName(r.Context(), id, u.ID, strings.TrimSpace(name)); err != nil {
			if store.IsNotFound(err) {
				return s.baFail(w, http.StatusNotFound, "API_KEY_NOT_FOUND", "API key not found")
			}
			return err
		}
	}
	k, err := s.Store.APIKeyByID(r.Context(), id, u.ID)
	if err != nil {
		return s.baFail(w, http.StatusNotFound, "API_KEY_NOT_FOUND", "API key not found")
	}
	baWriteJSON(w, http.StatusOK, s.baAPIKeyPayload(*k, ""))
	return nil
}
