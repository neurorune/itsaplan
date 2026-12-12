package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerWorkspaces(mux *http.ServeMux) {
	mux.HandleFunc("GET /workspaces", s.h(s.listWorkspaces))
	mux.HandleFunc("POST /workspaces", s.h(s.createWorkspace))
	mux.HandleFunc("GET /workspaces/{workspaceId}", s.h(s.getWorkspace))
	mux.HandleFunc("PATCH /workspaces/{workspaceId}", s.h(s.updateWorkspace))
	mux.HandleFunc("DELETE /workspaces/{workspaceId}", s.h(s.deleteWorkspace))
	mux.HandleFunc("GET /workspaces/{workspaceId}/managers", s.h(s.listManagers))
	mux.HandleFunc("POST /workspaces/{workspaceId}/managers", s.h(s.addManager))
	mux.HandleFunc("DELETE /workspaces/{workspaceId}/managers/{userId}", s.h(s.removeManager))

	mux.HandleFunc("GET /teams", s.h(s.listTeams))
	mux.HandleFunc("POST /teams", s.h(s.createTeam))
	mux.HandleFunc("GET /teams/{teamId}", s.h(s.getTeam))
	mux.HandleFunc("PATCH /teams/{teamId}", s.h(s.updateTeam))
	mux.HandleFunc("DELETE /teams/{teamId}", s.h(s.deleteTeam))
	mux.HandleFunc("GET /teams/{teamId}/members", s.h(s.listTeamMembers))
	mux.HandleFunc("POST /teams/{teamId}/members", s.h(s.addTeamMember))
	mux.HandleFunc("PATCH /teams/{teamId}/members/{userId}", s.h(s.updateTeamMember))
	mux.HandleFunc("DELETE /teams/{teamId}/members/{userId}", s.h(s.removeTeamMember))
	mux.HandleFunc("POST /teams/{teamId}/leave", s.h(s.leaveTeam))
	mux.HandleFunc("GET /teams/{teamId}/projects", s.h(s.listTeamProjects))
	mux.HandleFunc("POST /teams/{teamId}/projects", s.h(s.createProject))
	mux.HandleFunc("GET /teams/{teamId}/notification-settings", s.h(s.getNotificationSettings))
	mux.HandleFunc("PUT /teams/{teamId}/notification-settings", s.h(s.updateNotificationSettings))
	mux.HandleFunc("GET /workspaces/{workspaceId}/members", s.h(s.listWorkspaceMembers))
}

// workspaceRef resolves {workspaceId} which may be an id or a slug.
func (s *Server) workspaceRef(r *http.Request) (*store.Workspace, error) {
	ref := r.PathValue("workspaceId")
	if n, err := strconv.Atoi(ref); err == nil {
		return s.Store.WorkspaceByID(r.Context(), n)
	}
	return s.Store.WorkspaceBySlug(r.Context(), ref)
}

func (s *Server) listWorkspaces(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.Store.Workspaces(r.Context(), u.ID, u.Role == "admin")
	if err != nil {
		return err
	}
	return s.ok(w, ws)
}

func (s *Server) createWorkspace(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Name  string `json:"name"`
		Slug  string `json:"slug"`
		Color string `json:"color"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Workspace name is required")
	}
	slug := security.Slug(in.Slug)
	if in.Slug != "" {
		slug = security.Slug(in.Slug)
	} else {
		slug = security.Slug(in.Name)
	}
	if _, err := s.Store.WorkspaceBySlug(r.Context(), slug); err == nil {
		slug += "-" + security.Token(3)
	}
	if in.Color == "" {
		in.Color = "#7c5cff"
	}
	ws := &store.Workspace{Name: strings.TrimSpace(in.Name), Slug: slug, Color: in.Color, TeamCreation: "everyone",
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
	return s.created(w, map[string]any{"workspace": ws, "team": team})
}

func (s *Server) getWorkspace(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	all := s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, all)
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, all)
	return s.ok(w, map[string]any{"workspace": ws, "teams": teams, "projects": projects,
		"canManage": all})
}

func (s *Server) updateWorkspace(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can change these settings")
	}
	var in struct {
		Name             *string `json:"name"`
		Slug             *string `json:"slug"`
		Color            *string `json:"color"`
		TeamCreation     *string `json:"teamCreation"`
		MaxConcurrent    *int    `json:"maxConcurrentRuns"`
		SharingEnabled   *bool   `json:"sharingEnabled"`
		SharingTeamsOnly *bool   `json:"sharingTeamsOnly"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		ws.Name = strings.TrimSpace(*in.Name)
	}
	if in.Slug != nil && strings.TrimSpace(*in.Slug) != "" {
		ws.Slug = security.Slug(*in.Slug)
	}
	if in.Color != nil {
		ws.Color = *in.Color
	}
	if in.TeamCreation != nil {
		ws.TeamCreation = *in.TeamCreation
	}
	if in.MaxConcurrent != nil && *in.MaxConcurrent > 0 {
		ws.MaxConcurrentRuns = *in.MaxConcurrent
	}
	if in.SharingEnabled != nil {
		ws.SharingEnabled = *in.SharingEnabled
	}
	if in.SharingTeamsOnly != nil {
		ws.SharingTeamsOnly = *in.SharingTeamsOnly
	}
	if err := s.Store.UpdateWorkspace(r.Context(), ws); err != nil {
		return err
	}
	return s.ok(w, ws)
}

func (s *Server) deleteWorkspace(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can delete a workspace")
	}
	if err := s.Store.DeleteWorkspace(r.Context(), ws.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) listManagers(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	managers, err := s.Store.WorkspaceManagers(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, managers)
}

func (s *Server) addManager(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can add admins")
	}
	var in struct {
		UserID string `json:"userId"`
		Email  string `json:"email"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	target := in.UserID
	if target == "" && in.Email != "" {
		tu, err := s.Store.UserByEmail(r.Context(), in.Email)
		if err != nil {
			return notFound("No account with that email")
		}
		target = tu.ID
	}
	if target == "" {
		return badRequest("Choose a person to promote")
	}
	if err := s.Store.AddWorkspaceManager(r.Context(), ws.ID, target, "admin"); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) removeManager(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can remove admins")
	}
	if err := s.Store.RemoveWorkspaceManager(r.Context(), ws.ID, r.PathValue("userId")); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) listWorkspaceMembers(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, true)
	seen := map[string]bool{}
	var out []map[string]any
	for _, t := range teams {
		members, _ := s.Store.TeamMembers(r.Context(), t.ID)
		for _, m := range members {
			if seen[m.User.ID] {
				continue
			}
			seen[m.User.ID] = true
			out = append(out, map[string]any{"user": m.User, "role": m.MemberRole})
		}
	}
	return s.ok(w, out)
}

// ---------------- teams ----------------

func (s *Server) listTeams(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	all := s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
	teams, err := s.Store.Teams(r.Context(), ws.ID, u.ID, all)
	if err != nil {
		return err
	}
	return s.ok(w, teams)
}

func (s *Server) createTeam(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	if ws.TeamCreation == "admins" && !s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID) {
		return forbidden("Only workspace admins can create teams")
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Team name is required")
	}
	slug := security.Slug(in.Name)
	if _, err := s.Store.TeamBySlug(r.Context(), ws.ID, slug); err == nil {
		slug += "-" + security.Token(3)
	}
	t := &store.Team{WorkspaceID: ws.ID, Name: strings.TrimSpace(in.Name), Slug: slug, MCPEnabled: true}
	if err := s.Store.CreateTeam(r.Context(), t, u.ID); err != nil {
		return err
	}
	return s.created(w, t)
}

func (s *Server) getTeam(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, ws, err := s.team(r, id)
	if err != nil {
		return err
	}
	projects, _ := s.Store.TeamProjects(r.Context(), t.ID)
	members, _ := s.Store.TeamMembers(r.Context(), t.ID)
	agents, _ := s.Store.Agents(r.Context(), t.ID)
	return s.ok(w, map[string]any{"team": t, "workspace": ws, "projects": projects, "members": members,
		"agents": agents, "canManage": s.canManageTeam(r, u, t)})
}

func (s *Server) updateTeam(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team admins can change these settings")
	}
	var in struct {
		Name       *string `json:"name"`
		MCPEnabled *bool   `json:"mcpEnabled"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		t.Name = strings.TrimSpace(*in.Name)
	}
	if in.MCPEnabled != nil {
		t.MCPEnabled = *in.MCPEnabled
	}
	if err := s.Store.UpdateTeam(r.Context(), t); err != nil {
		return err
	}
	return s.ok(w, t)
}

func (s *Server) deleteTeam(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team admins can delete a team")
	}
	if err := s.Store.DeleteTeam(r.Context(), t.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) listTeamMembers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	if _, _, err := s.team(r, id); err != nil {
		return err
	}
	members, err := s.Store.TeamMembers(r.Context(), id)
	if err != nil {
		return err
	}
	return s.ok(w, members)
}

func (s *Server) addTeamMember(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team admins can add members")
	}
	var in struct {
		UserID string `json:"userId"`
		Email  string `json:"email"`
		Role   string `json:"role"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	target := in.UserID
	if target == "" && in.Email != "" {
		tu, err := s.Store.UserByEmail(r.Context(), in.Email)
		if err != nil {
			return notFound("No account with that email. Invite them instead.")
		}
		target = tu.ID
	}
	if target == "" {
		return badRequest("Choose a person to add")
	}
	role := in.Role
	if role != "admin" && role != "member" {
		role = "member"
	}
	if err := s.Store.AddTeamMember(r.Context(), t.ID, target, role); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) updateTeamMember(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team admins can change roles")
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Role != "admin" && in.Role != "member" {
		return badRequest("Role must be admin or member")
	}
	return s.ok(w, map[string]any{"ok": s.Store.UpdateTeamMember(r.Context(), t.ID, r.PathValue("userId"), in.Role) == nil})
}

func (s *Server) removeTeamMember(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	target := r.PathValue("userId")
	if target != u.ID && !s.canManageTeam(r, u, t) {
		return forbidden("Only team admins can remove members")
	}
	if err := s.Store.RemoveTeamMember(r.Context(), t.ID, target); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) leaveTeam(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if _, _, err := s.team(r, id); err != nil {
		return err
	}
	if err := s.Store.RemoveTeamMember(r.Context(), id, u.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) listTeamProjects(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	if _, _, err := s.team(r, id); err != nil {
		return err
	}
	projects, err := s.Store.TeamProjects(r.Context(), id)
	if err != nil {
		return err
	}
	return s.ok(w, projects)
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) error {
	teamID, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, _, err := s.team(r, teamID)
	if err != nil {
		return err
	}
	if s.Store.TeamRole(r.Context(), t.ID, u.ID) == "" && !s.Store.IsWorkspaceManager(r.Context(), t.WorkspaceID, u.ID) {
		return forbidden("Join the team before creating projects")
	}
	var in struct {
		Name        string `json:"name"`
		Key         string `json:"key"`
		Description string `json:"description"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Project name is required")
	}
	key := strings.ToUpper(strings.TrimSpace(in.Key))
	if key == "" {
		key = projectKeyFromName(in.Name)
	}
	if len(key) < 1 || len(key) > 10 {
		return badRequest("Project key must be 1–10 characters")
	}
	p := &store.Project{TeamID: t.ID, Key: key, Name: strings.TrimSpace(in.Name), Description: in.Description,
		NextSequence: 1, MCPEnabled: true, InitiativesEnabled: true, DashboardsEnabled: true, DocumentsEnabled: true,
		NotesEnabled: true, CyclesEnabled: true, SubtasksEnabled: true, ChecklistsEnabled: true,
		IssueStatsEnabled: true, PointsEstimateEnabled: true, TimeEstimateEnabled: true}
	if err := s.Store.CreateProject(r.Context(), p, u.ID); err != nil {
		if strings.Contains(err.Error(), "unique") {
			return statusErr(http.StatusConflict, "That project key is already used in this team")
		}
		return err
	}
	return s.created(w, p)
}

func projectKeyFromName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(name) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
		if b.Len() >= 4 {
			break
		}
	}
	if b.Len() == 0 {
		return "PROJ"
	}
	return b.String()
}

func (s *Server) getNotificationSettings(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	if _, _, err := s.team(r, id); err != nil {
		return err
	}
	settings, _ := s.Store.TeamNotificationSettings(r.Context(), id)
	return s.ok(w, settings)
}

func (s *Server) updateNotificationSettings(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team admins can change notification settings")
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.SetSetting(r.Context(), "team-notify:"+strconv.Itoa(id), in); err != nil {
		return err
	}
	return s.ok(w, in)
}
