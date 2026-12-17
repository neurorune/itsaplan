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
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	raw, _ := s.Store.Setting(r.Context(), "team-defaults:"+strconv.Itoa(team.ID))
	out := map[string]any{}
	if raw != nil {
		_ = json.Unmarshal(raw, &out)
	}
	return s.ok(w, out)
}

func (s *Server) updateTeamProjectDefaults(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	_ = s.Store.SetSetting(r.Context(), "team-defaults:"+strconv.Itoa(team.ID), in)
	return s.ok(w, in)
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
	type option struct {
		ID   int    `json:"id"`
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	out := []option{}
	for _, p := range projects {
		out = append(out, option{p.ID, p.Key, p.Name})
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
	return s.ok(w, p)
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
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Enabled != nil {
		team.MCPEnabled = *in.Enabled
		if err := s.Store.UpdateTeam(r.Context(), team); err != nil {
			return err
		}
	}
	return s.ok(w, team)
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
	return s.ok(w, map[string]any{"ok": true, "name": in.Name})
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
	_ = t
	return s.ok(w, in)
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
	if _, err := s.workspaceTemplate(r); err != nil {
		return err
	}
	token := randomToken(20)
	return s.ok(w, map[string]any{"publicationUrl": s.Cfg.AppURL + "/templates/" + token, "token": token})
}

func (s *Server) unpublishProjectTemplate(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.workspaceTemplate(r); err != nil {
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
		u, err := s.requireUser(r)
		if err != nil {
			return err
		}
		if !s.canAdminWorkspace(r, u, ws) {
			return forbidden("Only workspace admins can change integration settings")
		}
		var in map[string]any
		if err := decodeJSON(r, &in); err != nil {
			return err
		}
		_ = s.Store.SetSetting(r.Context(), "workspace-"+kind+":"+strconv.Itoa(ws.ID), in)
		return s.ok(w, in)
	}
}

func (s *Server) workspaceSCIM(w http.ResponseWriter, r *http.Request) error {
	return s.workspaceIntegrationSettings("scim")(w, r)
}

func (s *Server) saveWorkspaceSCIM(w http.ResponseWriter, r *http.Request) error {
	return s.saveWorkspaceIntegrationSettings("scim")(w, r)
}
