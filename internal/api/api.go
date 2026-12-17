// Package api implements the It's a Plan REST API.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/auth"
	"github.com/neurorune/itsaplan/internal/config"
	"github.com/neurorune/itsaplan/internal/mailer"
	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/storage"
	"github.com/neurorune/itsaplan/internal/store"
)

// Server holds API dependencies.
type Server struct {
	Store   *store.Store
	Cfg     *config.Config
	Auth    *auth.Authenticator
	Cipher  *security.Cipher
	Storage storage.BlobStore
	Mail    *mailer.Mailer
	Logger  *slog.Logger
	// Web serves the browser application shell for HTML requests.
	Web http.Handler
}

// New builds the API server.
func New(st *store.Store, cfg *config.Config, au *auth.Authenticator, ci *security.Cipher, blob storage.BlobStore, mail *mailer.Mailer, log *slog.Logger) *Server {
	return &Server{Store: st, Cfg: cfg, Auth: au, Cipher: ci, Storage: blob, Mail: mail, Logger: log}
}

// Handler returns the complete API handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.registerAuth(mux)
	s.registerWorkspaces(mux)
	s.registerProjects(mux)
	s.registerIssues(mux)
	s.registerPlanning(mux)
	s.registerDocuments(mux)
	s.registerAgents(mux)
	s.registerMisc(mux)
	s.registerBackendC(mux)
	s.registerParity(mux)

	root := http.NewServeMux()
	root.Handle("/api/", http.StripPrefix("/api", mux))
	if s.Web != nil {
		root.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := r.URL.Path
			apiOnly := p == "/healthz" || p == "/docs" || strings.HasPrefix(p, "/docs/") ||
				strings.HasPrefix(p, "/.well-known/") || p == "/mcp" || strings.HasPrefix(p, "/scim/")
			if !apiOnly && (isAssetPath(p) || wantsHTML(r)) {
				s.Web.ServeHTTP(w, r)
				return
			}
			mux.ServeHTTP(w, r)
		}))
	} else {
		root.Handle("/", mux)
	}
	return s.middleware(root)
}

// rewriteConflictingPaths keeps the upstream URL shape while avoiding
// net/http ServeMux patterns that cannot be disambiguated (for-issue vs
// {documentId}/issues share the same two-segment shape).
func rewriteConflictingPaths(r *http.Request) {
	p := r.URL.Path
	switch {
	case strings.Contains(p, "/documents/for-issue/"):
		r.URL.Path = strings.Replace(p, "/documents/for-issue/", "/document-links/issue/", 1)
		r.URL.RawPath = ""
	case strings.Contains(p, "/documents/for-initiative/"):
		r.URL.Path = strings.Replace(p, "/documents/for-initiative/", "/document-links/initiative/", 1)
		r.URL.RawPath = ""
	case strings.HasPrefix(p, "/webhooks/github/"), strings.HasPrefix(p, "/webhooks/git/"):
		r.URL.Path = "/incoming-webhooks/" + strings.TrimPrefix(p, "/webhooks/")
		r.URL.RawPath = ""
	}
	if strings.Contains(p, "/import-jobs/") {
		last := p[strings.LastIndex(p, "/")+1:]
		if strings.HasSuffix(last, "-preview") && last != "preview" {
			r.URL.Path = strings.TrimSuffix(p, "-preview") + "/preview"
			r.URL.RawPath = ""
		} else if strings.HasSuffix(last, "-test-connection") && last != "test-connection" {
			r.URL.Path = strings.TrimSuffix(p, "-test-connection") + "/test-connection"
			r.URL.RawPath = ""
		}
	}
}

// isAssetPath reports paths that are always served by the web application.
func isAssetPath(p string) bool {
	switch {
	case strings.HasPrefix(p, "/static/"), p == "/favicon.ico", p == "/favicon.svg", p == "/apple-touch-icon.png", p == "/robots.txt", p == "/manifest.webmanifest":
		return true
	}
	return false
}

// wantsHTML reports whether a request is a browser navigation.
func wantsHTML(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	accept := r.Header.Get("Accept")
	return strings.Contains(accept, "text/html")
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() {
			if rec := recover(); rec != nil {
				s.Logger.Error("panic", "err", rec, "path", r.URL.Path, "stack", string(debug.Stack()))
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Internal server error"})
			}
			s.Logger.Debug("request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(start).String())
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if !auth.CheckOrigin(r, s.Cfg.AppURL) && r.Header.Get("X-API-Key") == "" && !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Cross-origin request refused"})
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !strings.HasPrefix(r.URL.Path, "/raw") {
			r.Body = http.MaxBytesReader(w, r.Body, s.Cfg.MaxUploadSize+1<<20)
		}
		rewriteConflictingPaths(r)
		s.Auth.Optional(next).ServeHTTP(w, r)
	})
}

// handler lets endpoints return errors instead of writing them by hand.
type handlerFunc func(http.ResponseWriter, *http.Request) error

func (s *Server) h(fn handlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			s.err(w, r, err)
		}
	}
}

type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

func statusErr(status int, format string, args ...any) error {
	return &httpError{status: status, msg: fmt.Sprintf(format, args...)}
}

func notFound(msg string) error { return statusErr(http.StatusNotFound, "%s", msg) }
func badRequest(format string, args ...any) error {
	return statusErr(http.StatusBadRequest, format, args...)
}
func forbidden(msg string) error { return statusErr(http.StatusForbidden, "%s", msg) }

func (s *Server) err(w http.ResponseWriter, r *http.Request, err error) {
	var he *httpError
	if errors.As(err, &he) {
		writeJSON(w, he.status, map[string]any{"error": he.msg})
		return
	}
	if store.IsNotFound(err) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Not found"})
		return
	}
	s.Logger.Error("api error", "err", err, "method", r.Method, "path", r.URL.Path)
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Internal server error"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
	}
}

func (s *Server) ok(w http.ResponseWriter, v any) error {
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) created(w http.ResponseWriter, v any) error {
	writeJSON(w, http.StatusCreated, v)
	return nil
}

func decodeJSON(r *http.Request, v any) error {
	defer io.Copy(io.Discard, r.Body)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		return badRequest("Invalid JSON body: %v", err)
	}
	return nil
}

func pathInt(r *http.Request, name string) (int, error) {
	v := r.PathValue(name)
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, badRequest("Invalid %s", name)
	}
	return n, nil
}

// mustInt converts a path segment to an int, returning 0 when it is not numeric.
func mustInt(v string) int {
	n, _ := strconv.Atoi(v)
	return n
}

func queryInt(r *http.Request, name string, def int) int {
	if v := r.URL.Query().Get(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func queryBool(r *http.Request, name string) bool {
	v := r.URL.Query().Get(name)
	return v == "1" || v == "true" || v == "yes"
}

func (s *Server) requireUser(r *http.Request) (*store.User, error) {
	if u := auth.UserFrom(r.Context()); u != nil {
		return u, nil
	}
	return nil, statusErr(http.StatusUnauthorized, "Authentication required")
}

// Workspace resolves the request's workspace from headers, query, or cookie.
func (s *Server) workspace(r *http.Request) (*store.Workspace, error) {
	if id := r.Header.Get("X-Workspace-ID"); id != "" {
		n, _ := strconv.Atoi(id)
		if ws, err := s.Store.WorkspaceByID(r.Context(), n); err == nil {
			return ws, nil
		}
	}
	if slug := r.Header.Get("X-Workspace-Slug"); slug != "" {
		if ws, err := s.Store.WorkspaceBySlug(r.Context(), slug); err == nil {
			return ws, nil
		}
	}
	if slug := r.URL.Query().Get("workspace"); slug != "" {
		if ws, err := s.Store.WorkspaceBySlug(r.Context(), slug); err == nil {
			return ws, nil
		}
	}
	if c, err := r.Cookie("itsaplan_ws"); err == nil && c.Value != "" {
		if ws, err := s.Store.WorkspaceBySlug(r.Context(), c.Value); err == nil {
			return ws, nil
		}
	}
	ws, err := s.Store.FirstWorkspace(r.Context())
	if err != nil {
		return nil, notFound("Workspace not found")
	}
	return ws, nil
}

// canAdminWorkspace checks workspace administration.
func (s *Server) canAdminWorkspace(r *http.Request, u *store.User, ws *store.Workspace) bool {
	if u == nil || ws == nil {
		return false
	}
	return s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
}

// canAccessWorkspace allows managers and members of any team in the workspace.
func (s *Server) canAccessWorkspace(r *http.Request, u *store.User, ws *store.Workspace) bool {
	if u == nil || ws == nil {
		return false
	}
	if u.Role == "admin" || s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID) {
		return true
	}
	return s.Store.IsWorkspaceMember(r.Context(), ws.ID, u.ID)
}

// project resolves a project ref and asserts the user can see it.
func (s *Server) project(r *http.Request, ref string) (*store.Project, *store.Team, *store.Workspace, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, nil, err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return nil, nil, nil, err
	}
	p, err := s.Store.ProjectByKey(r.Context(), ws.ID, ref)
	if err != nil {
		return nil, nil, nil, notFound("Project not found")
	}
	team, err := s.Store.TeamByID(r.Context(), p.TeamID)
	if err != nil {
		return nil, nil, nil, notFound("Project not found")
	}
	if !s.canAccessProject(r, u, p, team, ws) {
		return nil, nil, nil, notFound("Project not found")
	}
	return p, team, ws, nil
}

func (s *Server) canAccessProject(r *http.Request, u *store.User, p *store.Project, team *store.Team, ws *store.Workspace) bool {
	if s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID) {
		return true
	}
	if s.Store.TeamRole(r.Context(), team.ID, u.ID) != "" {
		return true
	}
	return s.Store.ProjectRole(r.Context(), p.ID, u.ID) != ""
}

// canManageProject allows team admins, workspace managers, and project admins.
func (s *Server) canManageProject(r *http.Request, u *store.User, p *store.Project) bool {
	if team, err := s.Store.TeamByID(r.Context(), p.TeamID); err == nil {
		if s.Store.IsWorkspaceManager(r.Context(), team.WorkspaceID, u.ID) {
			return true
		}
	}
	return s.Store.ProjectRole(r.Context(), p.ID, u.ID) == "admin"
}

// requireProjectManage asserts the caller may change a project's settings,
// archive it or remove it: a project admin, team manager or workspace manager.
func (s *Server) requireProjectManage(r *http.Request, p *store.Project) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if s.canManageProject(r, u, p) {
		return nil
	}
	return forbidden("Only project admins can change this project")
}

func (s *Server) team(r *http.Request, id int) (*store.Team, *store.Workspace, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, err
	}
	team, err := s.Store.TeamByID(r.Context(), id)
	if err != nil {
		return nil, nil, notFound("Team not found")
	}
	ws, err := s.Store.WorkspaceByID(r.Context(), team.WorkspaceID)
	if err != nil {
		return nil, nil, notFound("Team not found")
	}
	if !s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID) && s.Store.TeamRole(r.Context(), team.ID, u.ID) == "" {
		return nil, nil, notFound("Team not found")
	}
	return team, ws, nil
}

func (s *Server) canManageTeam(r *http.Request, u *store.User, team *store.Team) bool {
	if s.Store.IsWorkspaceManager(r.Context(), team.WorkspaceID, u.ID) {
		return true
	}
	role := s.Store.TeamRole(r.Context(), team.ID, u.ID)
	return role == "admin" || role == "owner"
}

// dispatch records notifications and webhook deliveries for an issue event.
func (s *Server) dispatch(r *http.Request, p *store.Project, issue *store.IssueWithMeta, event string, actor *store.User, extra map[string]any) {
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}
	payload := map[string]any{
		"event": event,
		"issue": map[string]any{"id": issue.ID, "key": issue.Key, "title": issue.Title,
			"state": issue.ColumnName, "priority": issue.Priority, "url": s.Cfg.AppURL + "/issues/" + strconv.Itoa(issue.ID)},
		"project": map[string]any{"id": p.ID, "key": p.Key, "name": p.Name},
		"actor":   map[string]any{"id": actor.ID, "name": actor.Name},
	}
	for k, v := range extra {
		payload[k] = v
	}
	hooks, _ := s.Store.ActiveWebhooksForEvent(ctx, p.ID, event)
	for _, h := range hooks {
		s.Store.EnqueueWebhookDelivery(ctx, h.ID, event, payload)
	}
	// In-app notifications: assignee and watchers, except the actor.
	recipients := map[string]bool{}
	if issue.AssigneeUserID != nil && *issue.AssigneeUserID != actor.ID {
		recipients[*issue.AssigneeUserID] = true
	}
	if ids, err := s.Store.WatcherIDs(ctx, issue.ID); err == nil {
		for _, id := range ids {
			if id != actor.ID {
				recipients[id] = true
			}
		}
	}
	for id := range recipients {
		s.Store.CreateNotification(ctx, id, &p.ID, &issue.ID, event, actor)
	}
}

// mentionUsers returns user ids referenced as @username in a body.
func (s *Server) mentionUsers(ctx context.Context, body string) []string {
	users, err := s.Store.ListUsers(ctx)
	if err != nil {
		return nil
	}
	var out []string
	lower := strings.ToLower(body)
	for _, u := range users {
		name := ""
		if u.Username != nil {
			name = *u.Username
		}
		if name != "" && strings.Contains(lower, "@"+strings.ToLower(name)) {
			out = append(out, u.ID)
		}
	}
	return out
}
