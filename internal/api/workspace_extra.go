package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

// ---------------- team roles ----------------

func (s *Server) listRoles(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	roles, err := s.Store.Roles(r.Context(), team.ID)
	if err != nil {
		return err
	}
	// /roles/options is every role as an array; /roles is a page.
	if strings.HasSuffix(r.URL.Path, "/options") {
		return s.ok(w, roles)
	}
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	filtered := []store.Role{}
	for _, role := range roles {
		if search != "" && !strings.Contains(strings.ToLower(role.Name), search) {
			continue
		}
		filtered = append(filtered, role)
	}
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 50)
	total := len(filtered)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return s.ok(w, webPage(filtered[start:end], total, page, pageSize))
}

func (s *Server) createRole(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	if u, err := s.requireUser(r); err != nil {
		return err
	} else if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can change roles")
	}
	var in struct {
		Name string         `json:"name"`
		Perm map[string]any `json:"permissions"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Name the role")
	}
	id, err := s.Store.CreateRole(r.Context(), team.ID, in.Name, in.Perm)
	if err != nil {
		return err
	}
	role, _ := s.Store.RoleByID(r.Context(), id)
	return s.created(w, role)
}

// requireRoleManage asserts the caller runs the team whose roles are changed.
func (s *Server) requireRoleManage(r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can change roles")
	}
	return nil
}

func (s *Server) teamRoleFor(r *http.Request) (*store.Role, error) {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return nil, err
	}
	id, err := pathInt(r, "roleId")
	if err != nil {
		return nil, err
	}
	role, err := s.Store.RoleByID(r.Context(), id)
	if err != nil || (role.TeamID != nil && *role.TeamID != team.ID) {
		return nil, notFound("Role not found")
	}
	return role, nil
}

func (s *Server) getRole(w http.ResponseWriter, r *http.Request) error {
	role, err := s.teamRoleFor(r)
	if err != nil {
		return err
	}
	return s.ok(w, role)
}

func (s *Server) updateRole(w http.ResponseWriter, r *http.Request) error {
	role, err := s.teamRoleFor(r)
	if err != nil {
		return err
	}
	if err := s.requireRoleManage(r); err != nil {
		return err
	}
	var in struct {
		Name string         `json:"name"`
		Perm map[string]any `json:"permissions"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.UpdateRole(r.Context(), role.ID, in.Name, in.Perm); err != nil {
		return err
	}
	full, _ := s.Store.RoleByID(r.Context(), role.ID)
	return s.ok(w, full)
}

func (s *Server) deleteRole(w http.ResponseWriter, r *http.Request) error {
	role, err := s.teamRoleFor(r)
	if err != nil {
		return err
	}
	if err := s.requireRoleManage(r); err != nil {
		return err
	}
	if raw := r.URL.Query().Get("targetRoleId"); raw != "" {
		if target, err := strconv.Atoi(raw); err == nil && target != role.ID {
			if err := s.Store.ReassignRole(r.Context(), role.ID, target); err != nil {
				return err
			}
		}
	}
	if err := s.Store.DeleteRole(r.Context(), role.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) roleUsage(w http.ResponseWriter, r *http.Request) error {
	role, err := s.teamRoleFor(r)
	if err != nil {
		return err
	}
	usage, err := s.Store.RoleUsageFull(r.Context(), role.ID)
	if err != nil {
		return err
	}
	return s.ok(w, usage)
}

// ---------------- team invites ----------------

func (s *Server) listTeamInvites(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	items, err := s.Store.TeamInvites(r.Context(), team.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) inviteCandidates(w http.ResponseWriter, r *http.Request) error {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	if q == "" {
		q = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	}
	users, _ := s.Store.ListUsers(r.Context())
	out := []map[string]any{}
	for _, u := range users {
		if q == "" || strings.Contains(strings.ToLower(u.Name), q) || strings.Contains(strings.ToLower(u.Email), q) {
			out = append(out, map[string]any{"userId": u.ID, "name": u.Name, "email": u.Email, "image": store.AvatarImage(u.ID, u.Image)})
			if len(out) >= 20 {
				break
			}
		}
	}
	return s.ok(w, out)
}

func (s *Server) emailTeamInvite(w http.ResponseWriter, r *http.Request) error {
	team, ws, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "inviteId")
	if err != nil {
		return err
	}
	v, err := s.Store.InviteByID(r.Context(), id, team.ID)
	if err != nil {
		return notFound("Invite not found")
	}
	link := s.Cfg.AppURL + "/invite/" + v.Token
	go s.Mail.Send(v.Email, "Join "+team.Name+" on "+ws.Name, "You have been invited to "+team.Name+".\n\nJoin here: "+link, "")
	return s.ok(w, map[string]any{"emailQueued": s.Mail.Enabled()})
}

func (s *Server) renewTeamInvite(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "inviteId")
	if err != nil {
		return err
	}
	v, err := s.Store.InviteByID(r.Context(), id, team.ID)
	if err != nil {
		return notFound("Invite not found")
	}
	if v.Status != "pending" {
		return statusErr(http.StatusConflict, "This invite is no longer pending")
	}
	renewed, err := s.Store.RenewInvite(r.Context(), v.ID, security.NewID(), time.Now().Add(14*24*time.Hour))
	if err != nil {
		return notFound("Invite not found")
	}
	link := s.Cfg.AppURL + "/invite/" + renewed.Token
	go s.Mail.Send(renewed.Email, "Join "+team.Name, "You have been invited to "+team.Name+".\n\nJoin here: "+link, "")
	ctx, err := s.Store.InviteContextByID(r.Context(), renewed.ID)
	if err != nil {
		return err
	}
	return s.created(w, inviteResultMap(ctx, s.Mail.Enabled(), false))
}

func (s *Server) deleteTeamInvite(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "inviteId")
	if err != nil {
		return err
	}
	if _, err := s.Store.InviteByID(r.Context(), id, team.ID); err != nil {
		return notFound("Invite not found")
	}
	if err := s.Store.DeleteInvite(r.Context(), id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- team project extras ----------------

func (s *Server) teamProjectDefaults(w http.ResponseWriter, r *http.Request) error {
	id := mustInt(r.PathValue("teamId"))
	if _, _, err := s.team(r, id); err != nil {
		return err
	}
	ids, _ := s.Store.TeamDefaultAgentIDs(r.Context(), id)
	if ids == nil {
		ids = []int{}
	}
	return s.ok(w, map[string]any{"defaultAgentIds": ids})
}

func (s *Server) updateTeamProjectDefaults(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id := mustInt(r.PathValue("teamId"))
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team managers can change project defaults")
	}
	var in struct {
		DefaultAgentIDs []int `json:"defaultAgentIds"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.SetTeamDefaultAgentIDs(r.Context(), id, in.DefaultAgentIDs); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"defaultAgentIds": in.DefaultAgentIDs})
}

func (s *Server) teamProjectTemplates(w http.ResponseWriter, r *http.Request) error {
	team, ws, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	_ = team
	items, err := s.Store.ProjectTemplates(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) teamProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.team(r, mustInt(r.PathValue("teamId"))); err != nil {
		return err
	}
	id, err := pathInt(r, "templateId")
	if err != nil {
		return err
	}
	t, err := s.Store.ProjectTemplate(r.Context(), id)
	if err != nil {
		return notFound("Template not found")
	}
	return s.ok(w, t)
}

func (s *Server) teamProjectOptions(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	projects, _ := s.Store.TeamProjects(r.Context(), team.ID)
	ref := team.Slug
	if ref == "" {
		ref = strconv.Itoa(team.ID)
	}
	out := []map[string]any{}
	for _, p := range projects {
		out = append(out, map[string]any{
			"id": p.ID, "key": p.Key, "ref": ref + "." + p.Key,
			"name": p.Name, "mcpEnabled": p.MCPEnabled,
		})
	}
	return s.ok(w, out)
}

func (s *Server) teamProjectFor(r *http.Request) (*store.Project, error) {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return nil, err
	}
	p, err := s.Store.ProjectByID(r.Context(), mustInt(r.PathValue("projectId")))
	if err != nil || p.TeamID != team.ID {
		return nil, notFound("Project not found")
	}
	return p, nil
}

func (s *Server) teamProject(w http.ResponseWriter, r *http.Request) error {
	p, err := s.teamProjectFor(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	role := s.Store.ProjectRole(r.Context(), p.ID, u.ID)
	if role == "" {
		role = "member"
	}
	if role == "admin" {
		role = "owner"
	}
	return s.ok(w, map[string]any{
		"lastActivityAt": s.Store.ProjectLastActivity(r.Context(), p.ID),
		"stats":          map[string]any{},
		"viewer": map[string]any{
			"role": role, "via": "member", "source": "invite",
			"permissions": webFullPermissions(),
		},
	})
}

func (s *Server) updateTeamProject(w http.ResponseWriter, r *http.Request) error {
	p, err := s.teamProjectFor(r)
	if err != nil {
		return err
	}
	if err := s.requireProjectManage(r, p); err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	s.applyProjectSettings(p, in)
	if err := s.Store.UpdateProject(r.Context(), p); err != nil {
		return err
	}
	full, _ := s.Store.ProjectByID(r.Context(), p.ID)
	return s.ok(w, full)
}

func (s *Server) detachTeamProject(w http.ResponseWriter, r *http.Request) error {
	p, err := s.teamProjectFor(r)
	if err != nil {
		return err
	}
	if err := s.requireProjectManage(r, p); err != nil {
		return err
	}
	if err := s.Store.DeleteProject(r.Context(), p.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) teamProjectMembers(w http.ResponseWriter, r *http.Request) error {
	p, err := s.teamProjectFor(r)
	if err != nil {
		return err
	}
	members, _ := s.Store.ProjectMembersFull(r.Context(), p.ID)
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	kind := r.URL.Query().Get("kind")
	filtered := []map[string]any{}
	for _, m := range members {
		isAgent, _ := m["isAgent"].(bool)
		if kind == "agent" && !isAgent {
			continue
		}
		if kind == "human" && isAgent {
			continue
		}
		if search != "" {
			name, _ := m["name"].(string)
			email, _ := m["email"].(string)
			username, _ := m["username"].(string)
			if !strings.Contains(strings.ToLower(name), search) &&
				!strings.Contains(strings.ToLower(email), search) &&
				!strings.Contains(strings.ToLower(username), search) {
				continue
			}
		}
		filtered = append(filtered, m)
	}
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 50)
	total := len(filtered)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return s.ok(w, webPage(filtered[start:end], total, page, pageSize))
}

func (s *Server) archiveTeamProject(w http.ResponseWriter, r *http.Request) error {
	p, err := s.teamProjectFor(r)
	if err != nil {
		return err
	}
	if err := s.requireProjectManage(r, p); err != nil {
		return err
	}
	now := time.Now()
	p.ArchivedAt = &now
	if err := s.Store.UpdateProject(r.Context(), p); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) restoreTeamProject(w http.ResponseWriter, r *http.Request) error {
	p, err := s.teamProjectFor(r)
	if err != nil {
		return err
	}
	if err := s.requireProjectManage(r, p); err != nil {
		return err
	}
	p.ArchivedAt = nil
	if err := s.Store.UpdateProject(r.Context(), p); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) copyTeamProject(w http.ResponseWriter, r *http.Request) error {
	p, err := s.teamProjectFor(r)
	if err != nil {
		return err
	}
	if err := s.requireProjectManage(r, p); err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Name string `json:"name"`
		Key  string `json:"key"`
	}
	_ = decodeJSON(r, &in)
	cp := *p
	cp.ID = 0
	cp.Key = strings.ToUpper(firstNonEmpty(in.Key, p.Key+"C"))
	cp.Name = firstNonEmpty(in.Name, p.Name+" copy")
	cp.ArchivedAt = nil
	if err := s.Store.CreateProject(r.Context(), &cp, u.ID); err != nil {
		return err
	}
	return s.created(w, cp)
}

func (s *Server) updateTeamMCP(w http.ResponseWriter, r *http.Request) error {
	id := mustInt(r.PathValue("teamId"))
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team managers can change MCP settings")
	}
	var in struct {
		Enabled  *bool `json:"enabled"`
		Projects []struct {
			ProjectID int  `json:"projectId"`
			Enabled   bool `json:"enabled"`
		} `json:"projects"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Enabled != nil {
		t.MCPEnabled = *in.Enabled
		if err := s.Store.UpdateTeam(r.Context(), t); err != nil {
			return err
		}
	}
	for _, p := range in.Projects {
		_, _ = s.Store.Pool.Exec(r.Context(), `UPDATE project SET mcp_enabled=$3 WHERE id=$2 AND team_id=$1`,
			t.ID, p.ProjectID, p.Enabled)
	}
	return s.webGetTeamMCP(w, r)
}

// ---------------- team git ----------------

func (s *Server) teamGitConnections(w http.ResponseWriter, r *http.Request) error {
	_, ws, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	conns, err := s.Store.GitConnections(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, conns)
}

func (s *Server) createTeamGitConnection(w http.ResponseWriter, r *http.Request) error {
	_, ws, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	var in struct {
		Provider string `json:"provider"`
		BaseURL  string `json:"baseUrl"`
		Token    string `json:"token"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Provider == "" {
		in.Provider = "github"
	}
	id, err := s.Store.CreateGitConnection(r.Context(), ws.ID, in.Provider, in.BaseURL, s.encSecret(in.Token))
	if err != nil {
		return err
	}
	return s.created(w, map[string]any{"id": id, "provider": in.Provider})
}

func (s *Server) deleteTeamGitConnection(w http.ResponseWriter, r *http.Request) error {
	_, ws, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "connectionId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteGitConnection(r.Context(), id, ws.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) teamGitRepositories(w http.ResponseWriter, r *http.Request) error {
	teamID := mustInt(r.PathValue("teamId"))
	if _, _, err := s.team(r, teamID); err != nil {
		return err
	}
	connectionID, err := pathInt(r, "connectionId")
	if err != nil {
		return err
	}
	repos, err := s.Store.TeamSyncedRepositoriesForConnection(r.Context(), teamID, connectionID)
	if err != nil {
		return err
	}
	return s.ok(w, repos)
}

// ---------------- workspace extras ----------------

func (s *Server) managerCandidates(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	managers, _ := s.Store.WorkspaceManagers(r.Context(), ws.ID)
	isManager := map[string]bool{}
	for _, m := range managers {
		isManager[m.ID] = true
	}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, "", true)
	seen := map[string]bool{}
	out := []map[string]any{}
	for _, t := range teams {
		members, _ := s.Store.TeamMembers(r.Context(), t.ID)
		for _, m := range members {
			if !isManager[m.ID] && !seen[m.ID] {
				seen[m.ID] = true
				u := m.User
				out = append(out, map[string]any{"userId": u.ID, "name": u.Name,
					"email": u.Email, "image": store.AvatarImage(u.ID, u.Image)})
			}
		}
	}
	return s.ok(w, out)
}

// requireWorkspaceManager is upstream's workspaceManager guard for the
// workspace project-template and template-publisher routes: the workspace's
// owner and admins manage them, a plain member does not.
func (s *Server) requireWorkspaceManager(r *http.Request, ws *store.Workspace) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can manage project templates")
	}
	return nil
}

func (s *Server) listProjectTemplates(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	if err := s.requireWorkspaceManager(r, ws); err != nil {
		return err
	}
	items, err := s.Store.ProjectTemplates(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) createProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	if err := s.requireWorkspaceManager(r, ws); err != nil {
		return err
	}
	var in struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Snapshot    map[string]any `json:"snapshot"`
		AllTeams    bool           `json:"allTeams"`
		ProjectID   int            `json:"projectId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Name the template")
	}
	snapshot := in.Snapshot
	if snapshot == nil {
		snapshot = map[string]any{"projectId": in.ProjectID}
	}
	id, err := s.Store.CreateProjectTemplate(r.Context(), ws.ID, in.Name, in.Description, snapshot, in.AllTeams)
	if err != nil {
		return err
	}
	t, _ := s.Store.ProjectTemplate(r.Context(), id)
	return s.created(w, t)
}

func (s *Server) previewProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	if err := s.requireWorkspaceManager(r, ws); err != nil {
		return err
	}
	var in map[string]any
	_ = decodeJSON(r, &in)
	return s.ok(w, map[string]any{"name": in["name"], "description": in["description"], "snapshot": in["snapshot"], "projects": 1})
}

func (s *Server) importProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	if err := s.requireWorkspaceManager(r, ws); err != nil {
		return err
	}
	var in struct {
		Name      string         `json:"name"`
		Template  map[string]any `json:"template"`
		TeamID    int            `json:"teamId"`
		ProjectID int            `json:"projectId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if len(in.Template) == 0 {
		return badRequest("template is required")
	}
	name := firstNonEmpty(in.Name, strFromAny(in.Template["name"]), "Imported template")
	description := firstNonEmpty(strFromAny(in.Template["description"]), "")
	snapshot := in.Template
	if raw, ok := in.Template["snapshot"]; ok {
		snapshot = map[string]any{"snapshot": raw, "projectId": in.ProjectID, "teamId": in.TeamID}
	}
	id, err := s.Store.CreateProjectTemplate(r.Context(), ws.ID, name, description, snapshot, false)
	if err != nil {
		return err
	}
	t, err := s.Store.ProjectTemplate(r.Context(), id)
	if err != nil {
		return err
	}
	return s.created(w, t)
}

func (s *Server) workspaceTemplate(r *http.Request) (map[string]any, error) {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return nil, err
	}
	if err := s.requireWorkspaceManager(r, ws); err != nil {
		return nil, err
	}
	id, err := pathInt(r, "templateId")
	if err != nil {
		return nil, err
	}
	t, err := s.Store.ProjectTemplate(r.Context(), id)
	if err != nil {
		return nil, notFound("Template not found")
	}
	return t, nil
}

func (s *Server) getProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	t, err := s.workspaceTemplate(r)
	if err != nil {
		return err
	}
	return s.ok(w, t)
}

func (s *Server) updateProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	t, err := s.workspaceTemplate(r)
	if err != nil {
		return err
	}
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	id, _ := t["id"].(int)
	allTeams, _ := t["allTeams"].(bool)
	if err := s.Store.UpdateProjectTemplateRow(r.Context(), id, in.Name, in.Description, nil, allTeams); err != nil {
		return err
	}
	updated, err := s.Store.ProjectTemplate(r.Context(), id)
	if err != nil {
		return err
	}
	return s.ok(w, updated)
}

func (s *Server) deleteProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	t, err := s.workspaceTemplate(r)
	if err != nil {
		return err
	}
	id, _ := t["id"].(int)
	if err := s.Store.DeleteProjectTemplate(r.Context(), id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) exportProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	t, err := s.workspaceTemplate(r)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="template.json"`)
	_ = json.NewEncoder(w).Encode(t)
	return nil
}

func (s *Server) publishProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	t, err := s.workspaceTemplate(r)
	if err != nil {
		return err
	}
	id, _ := t["id"].(int)
	token := randomToken(20)
	publicURL := s.Cfg.AppURL + "/templates/" + token
	if err := s.Store.SetTemplatePublication(r.Context(), id, &token, &publicURL); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"publicationUrl": publicURL, "token": token})
}

func (s *Server) unpublishProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	t, err := s.workspaceTemplate(r)
	if err != nil {
		return err
	}
	id, _ := t["id"].(int)
	if err := s.Store.SetTemplatePublication(r.Context(), id, nil, nil); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) templatePublisher(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	if err := s.requireWorkspaceManager(r, ws); err != nil {
		return err
	}
	raw, _ := s.Store.Setting(r.Context(), "template-publisher:"+strconv.Itoa(ws.ID))
	out := map[string]any{}
	if raw != nil {
		_ = json.Unmarshal(raw, &out)
	}
	return s.ok(w, out)
}

func (s *Server) saveTemplatePublisher(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	if err := s.requireWorkspaceManager(r, ws); err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	_ = s.Store.SetSetting(r.Context(), "template-publisher:"+strconv.Itoa(ws.ID), in)
	return s.ok(w, in)
}

func (s *Server) workspaceIntegrationSettings(kind string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ws, err := s.pathWorkspace(r)
		if err != nil {
			return err
		}
		raw, _ := s.Store.Setting(r.Context(), "workspace-"+kind+":"+strconv.Itoa(ws.ID))
		out := map[string]any{}
		if raw != nil {
			_ = json.Unmarshal(raw, &out)
		}
		return s.ok(w, out)
	}
}

func (s *Server) saveWorkspaceIntegrationSettings(kind string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ws, err := s.pathWorkspace(r)
		if err != nil {
			return err
		}
		var in map[string]any
		if err := decodeJSON(r, &in); err != nil {
			return err
		}
		_ = s.Store.SetSetting(r.Context(), "workspace-"+kind+":"+strconv.Itoa(ws.ID), in)
		return s.ok(w, in)
	}
}

// sensitiveSettingKey reports setting keys that must never be echoed back.
func sensitiveSettingKey(k string) bool {
	switch strings.ToLower(strings.ReplaceAll(k, "_", "")) {
	case "token", "secret", "clientsecret", "apikey", "password", "privatekey", "bot token", "bottoken":
		return true
	}
	return false
}

func (s *Server) workspaceSCIM(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can manage SCIM")
	}
	raw, _ := s.Store.Setting(r.Context(), "workspace-scim:"+strconv.Itoa(ws.ID))
	out := map[string]any{}
	if raw != nil {
		_ = json.Unmarshal(raw, &out)
	}
	for k := range out {
		if sensitiveSettingKey(k) {
			delete(out, k)
		}
	}
	return s.ok(w, out)
}

func (s *Server) saveWorkspaceSCIM(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can manage SCIM")
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	// Secrets belong in the SCIM token endpoint, not workspace settings.
	for k := range in {
		if sensitiveSettingKey(k) {
			return badRequest("%s cannot be stored here; use the SCIM token endpoint", k)
		}
	}
	if err := s.Store.SetSetting(r.Context(), "workspace-scim:"+strconv.Itoa(ws.ID), in); err != nil {
		return err
	}
	return s.ok(w, in)
}
