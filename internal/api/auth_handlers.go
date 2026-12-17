package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/auth"
	"github.com/neurorune/itsaplan/internal/mailer"
	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerAuth(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", s.h(s.health))
	mux.HandleFunc("GET /auth-config", s.h(s.authConfig))
	mux.HandleFunc("POST /auth/setup", s.h(s.setup))
	mux.HandleFunc("POST /auth/login", s.h(s.login))
	mux.HandleFunc("POST /auth/register", s.h(s.register))
	mux.HandleFunc("POST /auth/logout", s.h(s.logout))
	mux.HandleFunc("GET /me", s.h(s.me))
	mux.HandleFunc("PATCH /me", s.h(s.updateMe))
	mux.HandleFunc("PATCH /me/password", s.h(s.changePassword))
	mux.HandleFunc("GET /me/preferences", s.h(s.getPreferences))
	mux.HandleFunc("PATCH /me/preferences", s.h(s.updatePreferences))
	mux.HandleFunc("GET /me/home/counts", s.h(s.homeCounts))
	mux.HandleFunc("GET /me/api-keys", s.h(s.listAPIKeys))
	mux.HandleFunc("POST /me/api-keys", s.h(s.createAPIKey))
	mux.HandleFunc("DELETE /me/api-keys/{id}", s.h(s.deleteAPIKey))
	mux.HandleFunc("POST /auth/forgot-password", s.h(s.forgotPassword))
	mux.HandleFunc("POST /auth/reset-password", s.h(s.resetPassword))
	mux.HandleFunc("GET /auth/invite/{token}", s.h(s.inviteInfo))
	mux.HandleFunc("POST /auth/invite/{token}", s.h(s.acceptInvite))
	mux.HandleFunc("POST /teams/{teamId}/invites", s.h(s.createInvite))

	// Better Auth-compatible endpoints used by the upstream Next.js web client.
	// The API root strips /api, so these are reachable as both /api/auth/* and /auth/*.
	mux.HandleFunc("OPTIONS /{path...}", s.h(s.baPreflight))
	mux.HandleFunc("OPTIONS /auth/{rest...}", s.h(s.baPreflight))
	mux.HandleFunc("POST /auth/sign-in/email", s.h(s.baSignInEmail))
	mux.HandleFunc("POST /auth/sign-in/username", s.h(s.baSignInUsername))
	mux.HandleFunc("POST /auth/sign-up/email", s.h(s.baSignUpEmail))
	mux.HandleFunc("POST /auth/sign-out", s.h(s.baSignOut))
	mux.HandleFunc("GET /auth/get-session", s.h(s.baGetSession))
	mux.HandleFunc("POST /auth/get-session", s.h(s.baGetSession))
	mux.HandleFunc("POST /auth/update-user", s.h(s.baUpdateUser))
	mux.HandleFunc("POST /auth/change-password", s.h(s.baChangePassword))
	mux.HandleFunc("POST /auth/forget-password", s.h(s.forgotPassword))
	mux.HandleFunc("POST /auth/request-password-reset", s.h(s.baRequestPasswordReset))
	mux.HandleFunc("POST /auth/send-verification-email", s.h(s.baSendVerificationEmail))
	mux.HandleFunc("GET /auth/verify-email", s.h(s.baVerifyEmail))
	mux.HandleFunc("POST /auth/sign-in/magic-link", s.h(s.baSendMagicLink))
	mux.HandleFunc("GET /auth/magic-link/verify", s.h(s.baVerifyMagicLink))
	mux.HandleFunc("POST /auth/sign-in/social", s.h(s.baSignInSocial))
	mux.HandleFunc("POST /auth/link-social", s.h(s.baLinkSocial))
	mux.HandleFunc("GET /auth/callback/{provider}", s.h(s.baOAuthCallback))
	mux.HandleFunc("GET /auth/oauth2/callback/{provider}", s.h(s.baOAuthCallback))
	mux.HandleFunc("POST /auth/list-accounts", s.h(s.baListAccounts))
	mux.HandleFunc("GET /auth/list-accounts", s.h(s.baListAccounts))
	mux.HandleFunc("POST /auth/unlink-account", s.h(s.baUnlinkAccount))
	mux.HandleFunc("GET /auth/account-info", s.h(s.baAccountInfo))
	mux.HandleFunc("POST /auth/account-info", s.h(s.baAccountInfo))
	mux.HandleFunc("GET /auth/passkey/list-user-passkeys", s.h(s.baListPasskeys))
	mux.HandleFunc("POST /auth/passkey/list-user-passkeys", s.h(s.baListPasskeys))
	mux.HandleFunc("POST /auth/passkey/generate-register-options", s.h(s.baPasskeyUnsupported))
	mux.HandleFunc("POST /auth/passkey/generate-authenticate-options", s.h(s.baPasskeyUnsupported))
	mux.HandleFunc("POST /auth/passkey/verify-registration", s.h(s.baPasskeyUnsupported))
	mux.HandleFunc("POST /auth/passkey/verify-authentication", s.h(s.baPasskeyUnsupported))
	mux.HandleFunc("POST /auth/passkey/delete-passkey", s.h(s.baPasskeyUnsupported))
	mux.HandleFunc("POST /auth/passkey/update-passkey", s.h(s.baPasskeyUnsupported))
	mux.HandleFunc("POST /auth/api-key/create", s.h(s.authCreateAPIKey))
	mux.HandleFunc("GET /auth/api-key/list", s.h(s.authListAPIKeys))
	mux.HandleFunc("POST /auth/api-key/list", s.h(s.authListAPIKeys))
	mux.HandleFunc("POST /auth/api-key/delete", s.h(s.authDeleteAPIKey))
	mux.HandleFunc("POST /auth/api-key/update", s.h(s.authUpdateAPIKey))
	mux.HandleFunc("GET /auth/api-key/get", s.h(s.authGetAPIKey))
	mux.HandleFunc("POST /auth/api-key/get", s.h(s.authGetAPIKey))
}

func (s *Server) authSettingsMap(r *http.Request) map[string]any {
	out := map[string]any{}
	if raw, err := s.Store.Setting(r.Context(), "god:auth-settings"); err == nil && raw != nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) error {
	if err := s.Store.Ping(r.Context()); err != nil {
		return statusErr(http.StatusServiceUnavailable, "database unavailable")
	}
	var users int
	users, _ = s.Store.CountUsers(r.Context())
	return s.ok(w, map[string]any{"ok": true, "service": "itsaplan", "setupRequired": users == 0})
}

func (s *Server) authConfig(w http.ResponseWriter, r *http.Request) error {
	n, _ := s.Store.CountUsers(r.Context())
	settings := s.authSettingsMap(r)
	registration := "open"
	if !s.Cfg.AllowSignup {
		registration = "closed"
	}
	if v, ok := settings["registration"].(string); ok && v != "" {
		registration = v
	}
	if v, ok := settings["allowSignup"].(bool); ok {
		if v {
			registration = "open"
		} else {
			registration = "closed"
		}
	}
	if n == 0 {
		registration = "open"
	}
	oidcCfg := s.oidcConfigFor(r, "oidc")
	oidcEnabled := oidcProviderReady(oidcCfg)
	oidcLabel := oidcCfg.Label
	googleCfg := s.oidcConfigFor(r, "google")
	googleEnabled := oidcProviderReady(googleCfg)
	emailEnabled := s.Mail != nil && s.Mail.Enabled()
	emailPassword := true
	if v, ok := settings["emailPassword"].(bool); ok {
		emailPassword = v
	}
	requireVerification, _ := settings["requireEmailVerification"].(bool)
	magicLink, _ := settings["magicLink"].(bool)
	return s.ok(w, map[string]any{
		// Upstream auth-config shape.
		"registration":             registration,
		"magicLink":                magicLink && emailEnabled,
		"requireEmailVerification": requireVerification,
		"emailEnabled":             emailEnabled,
		"emailPassword":            emailPassword,
		"google":                   googleEnabled,
		"oidc":                     oidcEnabled,
		"oidcLabel":                oidcLabel,
		"hasUsers":                 n > 0,
		// Local web compatibility fields.
		"setupRequired": n == 0,
		"allowSignup":   s.Cfg.AllowSignup,
		"oidcName":      oidcLabel,
		"passkeys":      false,
		"appUrl":        s.Cfg.AppURL,
	})
}

type credentials struct {
	Name          string `json:"name"`
	Email         string `json:"email"`
	Login         string `json:"login"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	WorkspaceName string `json:"workspaceName"`
	Workspace     string `json:"workspace"`
	TeamName      string `json:"teamName"`
	// Optional profile photo sent by setup/sign-up clients: an absolute URL or
	// a data URL. Uploaded files go through /me/avatar once signed in.
	Image *string `json:"image"`
}

func validEmail(email string) bool {
	ok, _ := regexp.MatchString(`^[^@\s]+@[^@\s]+\.[^@\s]+$`, email)
	return ok
}

func (s *Server) uniqueUsername(ctx context.Context, email string) string {
	base := strings.ToLower(strings.Split(email, "@")[0])
	base = regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(base, "")
	if base == "" {
		base = "user"
	}
	if len(base) > 24 {
		base = base[:24]
	}
	name := base
	for i := 0; i < 50; i++ {
		if _, err := s.Store.UserByUsername(ctx, name); err != nil {
			return name
		}
		name = base + strconv.Itoa(i+2)
	}
	return base + security.Token(4)
}

func validatePassword(p string) error {
	if len(p) < 8 {
		return badRequest("Password must be at least 8 characters")
	}
	if len(p) > 200 {
		return badRequest("Password is too long")
	}
	return nil
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) error {
	n, err := s.Store.CountUsers(r.Context())
	if err != nil {
		return err
	}
	if n > 0 {
		return forbidden("This instance is already set up")
	}
	var in credentials
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	if !validEmail(in.Email) {
		return badRequest("Enter a valid email address")
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Your name is required")
	}
	if err := validatePassword(in.Password); err != nil {
		return err
	}
	hash, err := security.HashPassword(in.Password)
	if err != nil {
		return err
	}
	wsName := strings.TrimSpace(in.WorkspaceName)
	if wsName == "" {
		wsName = "itsplan"
	}
	u := &store.User{ID: security.NewID(), Name: strings.TrimSpace(in.Name), Email: in.Email,
		EmailVerified: true, Role: "admin", Active: true, PasswordHash: &hash}
	if in.Username != "" {
		uname := security.Slug(in.Username)
		u.Username = &uname
	} else {
		uname := s.uniqueUsername(r.Context(), in.Email)
		u.Username = &uname
	}
	u.DisplayUsername = u.Username
	if in.Image != nil {
		setUserImage(u, in.Image)
	}
	if err := s.Store.CreateUser(r.Context(), u); err != nil {
		return err
	}
	ws := &store.Workspace{Name: wsName, Slug: security.Slug(wsName), Color: "#7c5cff", TeamCreation: "everyone",
		MaxConcurrentRuns: 4, SharingEnabled: true}
	if err := s.Store.CreateWorkspace(r.Context(), ws); err != nil {
		return err
	}
	if err := s.Store.AddWorkspaceManager(r.Context(), ws.ID, u.ID, "owner"); err != nil {
		return err
	}
	team := &store.Team{WorkspaceID: ws.ID, Name: "General", Slug: "general", MCPEnabled: true}
	if err := s.Store.CreateTeam(r.Context(), team, u.ID); err != nil {
		return err
	}
	// Seed a starter project, a welcome doc, and a first issue so the app is not empty.
	proj := &store.Project{TeamID: team.ID, Key: "PLAN", Name: "Getting Started", Description: "Your first project", NextSequence: 1,
		MCPEnabled: true, InitiativesEnabled: true, DashboardsEnabled: true, DocumentsEnabled: true, NotesEnabled: true,
		CyclesEnabled: true, SubtasksEnabled: true, ChecklistsEnabled: true, IssueStatsEnabled: true,
		PointsEstimateEnabled: true, TimeEstimateEnabled: true}
	if err := s.Store.CreateProject(r.Context(), proj, u.ID); err != nil {
		return err
	}
	doc := &store.Document{ProjectID: proj.ID, Title: "Welcome to itsplan", Content: welcomeDoc}
	if err := s.Store.CreateDocument(r.Context(), doc, u.ID); err != nil {
		return err
	}
	cols, _ := s.Store.Columns(r.Context(), proj.ID)
	if len(cols) > 0 {
		issue := &store.Issue{ProjectID: proj.ID, Title: "Give this issue to an agent, or resolve it yourself",
			Description: "This is a real work item. Open it, then try comments, labels, cycles, and the board.",
			ColumnID:    cols[1].ID, Priority: strPtr("medium")}
		_ = s.Store.CreateIssue(r.Context(), issue, cols[1].ID, u.ID)
	}
	if err := s.Auth.CreateSession(w, r, u); err != nil {
		return err
	}
	setWorkspaceCookie(w, r, ws.Slug)
	return s.ok(w, map[string]any{"user": s.Store.UserByIDMap(r.Context(), u), "workspace": ws, "team": team, "project": proj})
}

const welcomeDoc = `# Welcome to itsplan

This is your instance. Everything lives in one Go binary and one SQLite database file.

## Start here

- Create a project in **General**, then add issues from the **+ New issue** button.
- Drag cards between columns on the board; the change is saved immediately.
- Open Settings → Workflow to rename states, set WIP limits, and add labels.
- Invite teammates from Team settings → Members.
- Connect an agent in AI Team, or run an external agent with the runner API.

## Markdown

Docs and issue descriptions support **bold**, _italic_, ` + "`code`" + `, lists, task lists, tables, quotes, and links.

> Tip: press Ctrl/⌘ K anywhere to search issues and docs.
`

func strPtr(s string) *string { return &s }

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var in credentials
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	login := strings.TrimSpace(in.Login)
	if login == "" {
		login = in.Email
	}
	if login == "" || in.Password == "" {
		return badRequest("Enter your email or username and password")
	}
	ip := r.RemoteAddr
	key := ip + "|" + strings.ToLower(login)
	if !authAllow(key) {
		return statusErr(http.StatusTooManyRequests, "Too many attempts. Try again in 15 minutes.")
	}
	u, err := s.Store.UserByLogin(r.Context(), login)
	if err != nil || u.PasswordHash == nil || u.IsAgent || !u.Active || !security.CheckPassword(*u.PasswordHash, in.Password) {
		authFail(key)
		return statusErr(http.StatusUnauthorized, "Incorrect email or password")
	}
	authClear(key)
	if err := s.Auth.CreateSession(w, r, u); err != nil {
		return err
	}
	if ws, err := s.Store.FirstWorkspace(r.Context()); err == nil {
		setWorkspaceCookie(w, r, ws.Slug)
	}
	return s.ok(w, map[string]any{"user": s.Store.UserByIDMap(r.Context(), u)})
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	var in credentials
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	n, _ := s.Store.CountUsers(r.Context())
	if n == 0 {
		return s.setup(w, r)
	}
	settings := s.authSettingsMap(r)
	registration := "open"
	if !s.Cfg.AllowSignup {
		registration = "closed"
	}
	if v, ok := settings["registration"].(string); ok && v != "" {
		registration = v
	}
	if v, ok := settings["allowSignup"].(bool); ok {
		if v {
			registration = "open"
		} else {
			registration = "closed"
		}
	}
	if registration == "closed" {
		return forbidden("Sign-ups are closed on this instance. Ask an admin for an invite.")
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	if !validEmail(in.Email) {
		return badRequest("Enter a valid email address")
	}
	if registration == "invite" {
		hasInvite := false
		if raw, err := s.Store.Setting(r.Context(), "invite:"+in.Email); err == nil && raw != nil {
			hasInvite = true
		}
		if invites, err := s.Store.InvitesForEmail(r.Context(), in.Email); err == nil && len(invites) > 0 {
			hasInvite = true
		}
		if !hasInvite {
			return forbidden("Sign-ups are invite-only on this instance.")
		}
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Your name is required")
	}
	if err := validatePassword(in.Password); err != nil {
		return err
	}
	if _, err := s.Store.UserByEmail(r.Context(), in.Email); err == nil {
		return statusErr(http.StatusConflict, "An account with this email already exists")
	}
	hash, _ := security.HashPassword(in.Password)
	u := &store.User{ID: security.NewID(), Name: strings.TrimSpace(in.Name), Email: in.Email, EmailVerified: true,
		Role: "member", Active: true, PasswordHash: &hash}
	uname := s.uniqueUsername(r.Context(), in.Email)
	u.Username, u.DisplayUsername = &uname, &uname
	if in.Image != nil {
		setUserImage(u, in.Image)
	}
	if err := s.Store.CreateUser(r.Context(), u); err != nil {
		return err
	}
	// Join the first workspace's first team so a new account is useful immediately.
	ws, err := s.Store.FirstWorkspace(r.Context())
	if err == nil {
		teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, true)
		if len(teams) == 0 {
			teams, _ = s.Store.Teams(r.Context(), ws.ID, u.ID, true)
		}
		if len(teams) > 0 {
			_ = s.Store.AddTeamMember(r.Context(), teams[0].ID, u.ID, "member")
		}
	}
	if err := s.Auth.CreateSession(w, r, u); err != nil {
		return err
	}
	if ws != nil {
		setWorkspaceCookie(w, r, ws.Slug)
	}
	return s.created(w, map[string]any{"user": s.Store.UserByIDMap(r.Context(), u)})
}

func setWorkspaceCookie(w http.ResponseWriter, r *http.Request, slug string) {
	http.SetCookie(w, &http.Cookie{Name: "itsaplan_ws", Value: slug, Path: "/", HttpOnly: false,
		SameSite: http.SameSiteLaxMode, MaxAge: 365 * 24 * 3600})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	s.Auth.Logout(w, r)
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) error {
	u := authUser(r)
	if u == nil {
		return s.ok(w, map[string]any{"authenticated": false})
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	all := s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
	workspaces, _ := s.Store.WorkspacesForUser(r.Context(), u.ID, u.Role == "admin")
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, all)
	prefs, _ := s.Store.PreferenceMap(r.Context(), u.ID)
	prefs = normalizePreferences(prefs)
	unread, _ := s.Store.UnreadNotificationCount(r.Context(), u.ID)
	userMap := s.Store.UserByIDMap(r.Context(), u)
	return s.ok(w, map[string]any{"authenticated": true, "user": userMap, "workspace": ws,
		"workspaces": workspaces, "teams": teams, "preferences": prefs, "unread": unread})
}

// authGetSession returns the better-auth style session payload.
func (s *Server) authGetSession(w http.ResponseWriter, r *http.Request) error {
	u := authUser(r)
	if u == nil {
		return s.ok(w, nil)
	}
	ws, _ := s.workspace(r)
	sess := map[string]any{
		"id": "", "userId": u.ID, "expiresAt": time.Now().Add(s.Cfg.SessionTTL),
		"createdAt": u.CreatedAt, "updatedAt": u.UpdatedAt,
	}
	if st := auth.SessionFrom(r.Context()); st != nil {
		sess["id"] = st.ID
		sess["expiresAt"] = st.ExpiresAt
		sess["createdAt"] = st.CreatedAt
	}
	return s.ok(w, map[string]any{
		"session":   sess,
		"user":      s.Store.UserByIDMap(r.Context(), u),
		"workspace": ws,
	})
}

func (s *Server) updateMe(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Name     *string `json:"name"`
		Username *string `json:"username"`
		Image    *string `json:"image"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil {
		if strings.TrimSpace(*in.Name) == "" {
			return badRequest("Name cannot be empty")
		}
		u.Name = strings.TrimSpace(*in.Name)
	}
	if in.Username != nil {
		raw := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(*in.Username)), "@")
		if raw == "" {
			u.Username = nil
			u.DisplayUsername = nil
		} else {
			name := security.Slug(raw)
			if len(name) < 2 || len(name) > 32 {
				return badRequest("Username must be 2–32 characters")
			}
			if other, err := s.Store.UserByUsername(r.Context(), name); err == nil && other.ID != u.ID {
				return statusErr(http.StatusConflict, "That username is taken")
			}
			u.Username, u.DisplayUsername = &name, &name
		}
	}
	if in.Image != nil {
		setUserImage(u, in.Image)
	}
	if err := s.Store.UpdateUser(r.Context(), u); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"user": s.Store.UserByIDMap(r.Context(), u)})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if u.PasswordHash != nil && !security.CheckPassword(*u.PasswordHash, in.CurrentPassword) {
		return badRequest("Current password is incorrect")
	}
	if err := validatePassword(in.NewPassword); err != nil {
		return err
	}
	hash, _ := security.HashPassword(in.NewPassword)
	if err := s.Store.SetPassword(r.Context(), u.ID, hash); err != nil {
		return err
	}
	keepID := ""
	if st := auth.SessionFrom(r.Context()); st != nil {
		keepID = st.ID
	}
	_ = s.Store.DeleteOtherSessions(r.Context(), u.ID, keepID)
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) getPreferences(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	prefs, err := s.Store.PreferenceMap(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, normalizePreferences(prefs))
}

func (s *Server) updatePreferences(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if tz, ok := in["timezone"].(string); ok && tz != "" {
		if _, err := time.LoadLocation(tz); err != nil {
			return badRequest("Unknown timezone")
		}
	}
	if in["defaultView"] != nil && in["startPage"] == nil {
		if v, ok := in["defaultView"].(string); ok && v != "" {
			in["startPage"] = strings.ToLower(v)
		}
	}
	if v, ok := in["lastProjectId"].(float64); ok && v > 0 {
		if _, _, _, err := s.projectByID(r, int(v)); err != nil {
			return forbidden("You do not have access to this project")
		}
	}
	if err := s.Store.UpdatePreferenceMap(r.Context(), u.ID, in); err != nil {
		return err
	}
	prefs, _ := s.Store.PreferenceMap(r.Context(), u.ID)
	return s.ok(w, normalizePreferences(prefs))
}

func (s *Server) homeCounts(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	dueTo := r.URL.Query().Get("dueTo")
	if dueTo != "" {
		if _, err := time.Parse("2006-01-02", dueTo); err != nil {
			return badRequest("dueTo must be a date (YYYY-MM-DD)")
		}
	}
	cycleEndFrom := r.URL.Query().Get("cycleEndFrom")
	cycleEndTo := r.URL.Query().Get("cycleEndTo")
	for _, v := range []string{cycleEndFrom, cycleEndTo} {
		if v != "" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				return badRequest("cycleEndFrom and cycleEndTo must be dates (YYYY-MM-DD)")
			}
		}
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	ids := make([]int, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}
	if raw, ok := r.URL.Query()["projectIds"]; ok {
		allowed := map[int]bool{}
		for _, id := range ids {
			allowed[id] = true
		}
		ids = []int{}
		if raw[0] != "" {
			for _, part := range strings.Split(raw[0], ",") {
				if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && allowed[n] {
					ids = append(ids, n)
				}
			}
		}
	}
	c, err := s.Store.HomeCounts(r.Context(), u.ID, ids)
	if err != nil {
		return err
	}
	up, err := s.Store.HomeCountsUpstream(r.Context(), u.ID, ids, dueTo, cycleEndFrom, cycleEndTo)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{
		"forYou": up["forYou"], "myIssues": up["myIssues"], "invites": up["invites"],
		"assigned": c.Assigned, "created": c.Created, "watching": c.Watching,
		"overdue": c.Overdue, "completed": c.Completed,
	})
}

func (s *Server) listAPIKeys(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	keys, err := s.Store.ListAPIKeys(r.Context(), u.ID)
	if err != nil {
		return err
	}
	if keys == nil {
		keys = []store.APIKey{}
	}
	return s.ok(w, keys)
}

func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Name string `json:"name"`
	}
	_ = decodeJSON(r, &in)
	secret := "plan_" + security.Token(24)
	prefix := secret[:12]
	id := security.NewID()
	if err := s.Store.CreateAPIKey(r.Context(), id, u.ID, strings.TrimSpace(in.Name), prefix, security.HashToken(secret), nil); err != nil {
		return err
	}
	return s.created(w, map[string]any{"id": id, "name": in.Name, "prefix": prefix, "key": secret,
		"createdAt": time.Now()})
}

func (s *Server) deleteAPIKey(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteAPIKey(r.Context(), r.PathValue("id"), u.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) forgotPassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	// Bound reset mail per address and per caller, with the same generic answer
	// whether or not the address exists: no enumeration, no mail flood.
	emailKey := "reset|" + email
	ipKey := "reset-ip|" + clientIPOf(r)
	if !authAllow(emailKey) || !authAllow(ipKey) {
		return s.ok(w, map[string]any{"ok": true})
	}
	authFail(emailKey)
	authFail(ipKey)
	if u, err := s.Store.UserByEmail(r.Context(), email); err == nil && !u.IsAgent {
		token := security.Token(32)
		_ = s.Store.CreateVerification(r.Context(), security.NewID(), "reset", u.Email, token, time.Hour)
		link := s.Cfg.AppURL + "/reset-password?token=" + token
		text := "Someone asked to reset your itsplan password.\n\nOpen this link to choose a new one (valid for one hour):\n" + link +
			"\n\nIf this was not you, ignore this email."
		go s.Mail.Send(u.Email, "Reset your itsplan password", text,
			mailer.Wrap("Reset your password", `<p>Someone asked to reset your itsplan password.</p><p><a href="`+link+`" style="display:inline-block;background:#7c5cff;color:#fff;padding:10px 18px;border-radius:8px;text-decoration:none">Choose a new password</a></p><p style="color:#8a8a93">This link is valid for one hour. If this was not you, ignore this email.</p>`, s.Cfg.AppURL))
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) error {
	s.baCORS(w, r)
	var in struct {
		Token       string `json:"token"`
		Password    string `json:"password"`
		NewPassword string `json:"newPassword"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Password == "" {
		in.Password = in.NewPassword
	}
	if err := validatePassword(in.Password); err != nil {
		return err
	}
	identifier, _, err := s.Store.ConsumeVerification(r.Context(), "reset", in.Token)
	if err != nil {
		return badRequest("This reset link is invalid or has expired")
	}
	u, err := s.Store.UserByEmail(r.Context(), identifier)
	if err != nil {
		return badRequest("This reset link is invalid or has expired")
	}
	hash, _ := security.HashPassword(in.Password)
	if err := s.Store.SetPassword(r.Context(), u.ID, hash); err != nil {
		return err
	}
	_ = s.Store.DeleteOtherSessions(r.Context(), u.ID, "")
	return s.ok(w, map[string]any{"ok": true, "status": true})
}

func (s *Server) createInvite(w http.ResponseWriter, r *http.Request) error {
	teamID, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	team, ws, err := s.team(r, teamID)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can invite people")
	}
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	if !validEmail(in.Email) {
		return badRequest("Enter a valid email address")
	}
	if in.Role == "" {
		in.Role = "member"
	}
	switch in.Role {
	case "member", "admin", "manager", "owner":
	default:
		return badRequest("Role must be member, manager or owner")
	}
	invite, err := s.Store.CreateInvite(r.Context(), team.ID, nil, in.Email, in.Role, nil, nil, u.ID)
	if err != nil {
		if errors.Is(err, store.ErrInvitePending) {
			return statusErr(http.StatusConflict, "A pending invite for this email already exists")
		}
		return err
	}
	_ = s.Store.SetInviteExpiry(r.Context(), invite.ID, time.Now().Add(14*24*time.Hour))
	link := s.Cfg.AppURL + "/invite/" + invite.Token
	text := "You have been invited to " + team.Name + " in " + ws.Name + ".\n\nJoin here: " + link
	go s.Mail.Send(in.Email, "Join "+ws.Name+" on itsplan", text,
		mailer.Wrap("You're invited", `<p>You have been invited to <b>`+team.Name+`</b> in <b>`+ws.Name+`</b>.</p><p><a href="`+link+`" style="display:inline-block;background:#7c5cff;color:#fff;padding:10px 18px;border-radius:8px;text-decoration:none">Accept the invite</a></p>`, s.Cfg.AppURL))
	ctx, err := s.Store.InviteContextByID(r.Context(), invite.ID)
	if err != nil {
		return err
	}
	return s.created(w, inviteResultMap(ctx, s.Mail.Enabled(), false))
}

func (s *Server) inviteInfo(w http.ResponseWriter, r *http.Request) error {
	token := r.PathValue("token")
	raw, err := s.Store.PeekVerification(r.Context(), "invite", token)
	if err != nil {
		// The upstream invite flow keeps its grants in team_invite; the legacy
		// verification token is only the older shape of the same link.
		v, verr := s.Store.InviteContextByToken(r.Context(), token)
		if verr != nil {
			return notFound("This invite is invalid or has expired")
		}
		exists := s.Store.UserEmailExists(r.Context(), v.Email)
		return s.ok(w, map[string]any{"email": v.Email, "teamName": v.TeamName,
			"workspaceName": v.WorkspaceName, "role": v.TeamRole,
			"existingAccount": exists, "userExists": exists})
	}
	var p struct {
		Email     string `json:"email"`
		TeamID    int    `json:"teamId"`
		Role      string `json:"role"`
		Workspace string `json:"workspace"`
	}
	_ = json.Unmarshal([]byte(raw), &p)
	team, _ := s.Store.TeamByID(r.Context(), p.TeamID)
	name := ""
	wsName := ""
	if team != nil {
		name = team.Name
		if ws, err := s.Store.WorkspaceByID(r.Context(), team.WorkspaceID); err == nil {
			wsName = ws.Name
		}
	}
	exists := false
	if _, err := s.Store.UserByEmail(r.Context(), p.Email); err == nil {
		exists = true
	}
	return s.ok(w, map[string]any{"email": p.Email, "teamName": name, "workspaceName": wsName,
		"role": p.Role, "existingAccount": exists})
}

func (s *Server) acceptInvite(w http.ResponseWriter, r *http.Request) error {
	token := r.PathValue("token")
	raw, err := s.Store.PeekVerification(r.Context(), "invite", token)
	var legacy bool
	var p struct {
		Email     string `json:"email"`
		TeamID    int    `json:"teamId"`
		Role      string `json:"role"`
		Workspace string `json:"workspace"`
	}
	var grant *store.InviteContext
	if err != nil {
		// The upstream invite flow keeps its grants in team_invite; the legacy
		// verification token is only the older shape of the same link.
		v, verr := s.Store.InviteContextByToken(r.Context(), token)
		if verr != nil {
			return notFound("This invite is invalid or has expired")
		}
		grant = v
		p.Email, p.TeamID, p.Role, p.Workspace = v.Email, v.TeamID, v.TeamRole, v.WorkspaceSlug
	} else {
		legacy = true
		_ = json.Unmarshal([]byte(raw), &p)
	}
	var in credentials
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	var u *store.User
	if session, _ := s.requireUser(r); session != nil && strings.EqualFold(session.Email, p.Email) {
		u = session
	} else if existing, err := s.Store.UserByEmail(r.Context(), p.Email); err == nil {
		if !security.CheckPassword(deref(existing.PasswordHash), in.Password) {
			return statusErr(http.StatusUnauthorized, "Incorrect password for this account")
		}
		u = existing
	} else {
		if strings.TrimSpace(in.Name) == "" {
			return badRequest("Your name is required")
		}
		if err := validatePassword(in.Password); err != nil {
			return err
		}
		hash, _ := security.HashPassword(in.Password)
		u = &store.User{ID: security.NewID(), Name: strings.TrimSpace(in.Name), Email: p.Email, EmailVerified: true,
			Role: "member", Active: true, PasswordHash: &hash}
		uname := s.uniqueUsername(r.Context(), p.Email)
		u.Username, u.DisplayUsername = &uname, &uname
		if err := s.Store.CreateUser(r.Context(), u); err != nil {
			return err
		}
	}
	if legacy {
		_, _, _ = s.Store.ConsumeVerification(r.Context(), "invite", token)
		if err := s.Store.AddTeamMember(r.Context(), p.TeamID, u.ID, p.Role); err != nil {
			return err
		}
	} else {
		if grant.Status != "pending" {
			return notFound("Invite not found")
		}
		if _, err := s.Store.RespondInvite(r.Context(), grant.ID, u.ID, "accepted"); err != nil {
			return err
		}
	}
	if err := s.Auth.CreateSession(w, r, u); err != nil {
		return err
	}
	if team, err := s.Store.TeamByID(r.Context(), p.TeamID); err == nil {
		if ws, err := s.Store.WorkspaceByID(r.Context(), team.WorkspaceID); err == nil {
			setWorkspaceCookie(w, r, ws.Slug)
		}
	}
	return s.ok(w, map[string]any{"user": s.Store.UserByIDMap(r.Context(), u)})
}

func authAllow(key string) bool { return auth.AllowLogin(key) }
func authFail(key string)       { auth.RecordFailure(key) }
func authClear(key string)      { auth.ClearFailures(key) }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
