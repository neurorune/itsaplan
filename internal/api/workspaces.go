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
	mux.HandleFunc("GET /teams/{teamId}/members/candidates", s.h(s.teamMemberCandidates))
	mux.HandleFunc("POST /teams/{teamId}/members", s.h(s.addTeamMember))
	mux.HandleFunc("PATCH /teams/{teamId}/members/{userId}", s.h(s.updateTeamMember))
	mux.HandleFunc("DELETE /teams/{teamId}/members/{userId}", s.h(s.removeTeamMember))
	mux.HandleFunc("POST /teams/{teamId}/leave", s.h(s.leaveTeam))
	mux.HandleFunc("GET /teams/{teamId}/projects", s.h(s.listTeamProjects))
	mux.HandleFunc("POST /teams/{teamId}/projects", s.h(s.createProject))
	mux.HandleFunc("GET /teams/{teamId}/notification-settings", s.h(s.getNotificationSettings))
	mux.HandleFunc("PUT /teams/{teamId}/notification-settings", s.h(s.updateNotificationSettings))
	mux.HandleFunc("GET /workspaces/{workspaceId}/members", s.h(s.listWorkspaceMembers))
	mux.HandleFunc("GET /workspaces/{workspaceId}/teams", s.h(s.listWorkspaceTeams))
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
	ws, err := s.Store.WorkspacesForUser(r.Context(), u.ID, u.Role == "admin")
	if err != nil {
		return err
	}
	for _, m := range ws {
		addWorkspaceWebFields(m, &store.Workspace{})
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
	return s.created(w, s.webWorkspaceMap(r, ws, u))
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
	return s.ok(w, s.webWorkspaceMap(r, ws, u))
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
		Name                    *string   `json:"name"`
		Slug                    *string   `json:"slug"`
		Color                   *string   `json:"color"`
		TeamCreation            *string   `json:"teamCreation"`
		MaxConcurrent           *int      `json:"maxConcurrentRuns"`
		SharingEnabled          *bool     `json:"sharingEnabled"`
		SharingTeamsOnly        *bool     `json:"sharingTeamsOnly"`
		JoinRequestResponders   *string   `json:"joinRequestResponders"`
		JoinRequestResponderIDs *[]string `json:"joinRequestResponderIds"`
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
	if in.JoinRequestResponders != nil {
		switch *in.JoinRequestResponders {
		case "owner", "managers", "chosen":
			ws.JoinRequestResponders = *in.JoinRequestResponders
		default:
			return badRequest("Pick who answers requests to join")
		}
	}
	if err := s.Store.UpdateWorkspace(r.Context(), ws); err != nil {
		return err
	}
	if in.JoinRequestResponders != nil || in.JoinRequestResponderIDs != nil {
		chosen := []string{}
		if in.JoinRequestResponderIDs != nil {
			chosen = *in.JoinRequestResponderIDs
		}
		mode := ws.JoinRequestResponders
		if mode == "" {
			mode = "owner"
		}
		if err := s.Store.SetJoinRequestResponders(r.Context(), ws.ID, mode, chosen); err != nil {
			return err
		}
	}
	return s.ok(w, s.webWorkspaceMap(r, ws, u))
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
	managers, err := s.Store.WorkspaceManagersFull(r.Context(), ws.ID)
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
	managers, err := s.Store.WorkspaceManagersFull(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, managers)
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
			role := m.MemberRole
			if role == "admin" {
				role = "owner"
			}
			if m.User.IsAgent {
				role = "agent"
			}
			user := m.User
			user.Image = store.AvatarImage(user.ID, user.Image)
			out = append(out, map[string]any{"user": user, "role": role})
		}
	}
	return s.ok(w, out)
}

// listWorkspaceTeams lists the teams of one workspace, using the same web
// shape as GET /teams.
func (s *Server) listWorkspaceTeams(w http.ResponseWriter, r *http.Request) error {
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
	teams, err := s.Store.Teams(r.Context(), ws.ID, u.ID, all)
	if err != nil {
		return err
	}
	out := make([]map[string]any, 0, len(teams))
	for i := range teams {
		out = append(out, s.webTeamMap(r, &teams[i], u))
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
	out := make([]map[string]any, 0, len(teams))
	for i := range teams {
		out = append(out, s.webTeamMap(r, &teams[i], u))
	}
	return s.ok(w, out)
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
	var in struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		WorkspaceID int    `json:"workspaceId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.WorkspaceID != 0 && in.WorkspaceID != ws.ID {
		other, err := s.Store.WorkspaceByID(r.Context(), in.WorkspaceID)
		if err != nil {
			return notFound("Workspace not found")
		}
		if !s.canAccessWorkspace(r, u, other) {
			return forbidden("You may not create a team in this workspace")
		}
		ws = other
	}
	// Upstream requires a role in the workspace (manager or a member of one of
	// its teams) before a team can be created in it.
	if !s.canAccessWorkspace(r, u, ws) {
		return forbidden("You may not create a team in this workspace")
	}
	if ws.TeamCreation == "admins" && !s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID) {
		return forbidden("Only workspace admins can create teams")
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Team name is required")
	}
	slug := security.Slug(in.Slug)
	if slug == "" {
		slug = security.Slug(in.Name)
	}
	if _, err := s.Store.TeamBySlug(r.Context(), ws.ID, slug); err == nil {
		slug += "-" + security.Token(3)
	}
	t := &store.Team{WorkspaceID: ws.ID, Name: strings.TrimSpace(in.Name), Slug: slug, MCPEnabled: true}
	if err := s.Store.CreateTeam(r.Context(), t, u.ID); err != nil {
		return err
	}
	return s.created(w, s.webTeamMap(r, t, u))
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
	m := s.webTeamMap(r, t, u)
	m["workspace"] = ws
	m["canManage"] = s.canManageTeam(r, u, t)
	return s.ok(w, m)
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
		Slug       *string `json:"slug"`
		MCPEnabled *bool   `json:"mcpEnabled"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		t.Name = strings.TrimSpace(*in.Name)
	}
	if in.Slug != nil && strings.TrimSpace(*in.Slug) != "" {
		t.Slug = security.Slug(*in.Slug)
	}
	if in.MCPEnabled != nil {
		t.MCPEnabled = *in.MCPEnabled
	}
	if err := s.Store.UpdateTeam(r.Context(), t); err != nil {
		return err
	}
	return s.ok(w, s.webTeamMap(r, t, u))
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
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 50)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	kind := r.URL.Query().Get("kind")
	items, total, err := s.Store.TeamMembersPage(r.Context(), id, search, kind, pageSize, (page-1)*pageSize)
	if err != nil {
		// Fall back to the simple member list for databases without the rich columns.
		members, ferr := s.Store.TeamMembers(r.Context(), id)
		if ferr != nil {
			return err
		}
		out := make([]map[string]any, 0, len(members))
		for _, m := range members {
			role := m.MemberRole
			if role == "admin" {
				role = "owner"
			}
			if m.User.IsAgent {
				role = "agent"
			}
			out = append(out, map[string]any{
				"userId": m.User.ID, "name": m.User.Name, "email": m.User.Email,
				"image": store.AvatarImage(m.User.ID, m.User.Image), "role": role, "source": "invite", "agentId": nil,
				"username": m.User.Username, "joinedAt": m.JoinedAt,
			})
		}
		return s.ok(w, webPage(out, len(out), page, pageSize))
	}
	if items == nil {
		items = []map[string]any{}
	}
	return s.ok(w, webPage(items, total, page, pageSize))
}

// teamMemberCandidates lists people who are not on the team yet, as the add
// member dialog shows them.
func (s *Server) teamMemberCandidates(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	members, _ := s.Store.TeamMembers(r.Context(), t.ID)
	already := map[string]bool{}
	for _, m := range members {
		already[m.User.ID] = true
	}
	users, _ := s.Store.ListUsers(r.Context())
	out := []map[string]any{}
	for _, u := range users {
		if already[u.ID] {
			continue
		}
		out = append(out, map[string]any{
			"userId": u.ID, "name": u.Name, "email": u.Email, "username": u.Username,
			"image": store.AvatarImage(u.ID, u.Image), "isAgent": u.IsAgent,
		})
	}
	return s.ok(w, out)
}

// normalizeTeamRole maps the web's team ranks onto the stored ones. The old
// 'admin' rank is the owner.
func normalizeTeamRole(raw string) (string, bool) {
	switch raw {
	case "", "member":
		return "member", true
	case "manager":
		return "manager", true
	case "owner", "admin":
		return "owner", true
	}
	return "", false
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
	role, ok := normalizeTeamRole(in.Role)
	if !ok {
		role = "member"
	}
	if role == "owner" && !s.canGrantTeamOwner(r, u, t) {
		return forbidden("Only a team owner can grant the owner rank")
	}
	if err := s.Store.AddTeamMember(r.Context(), t.ID, target, role); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// canGrantTeamOwner reports whether the caller may hand out or take away the
// owner rank: a workspace manager or an owner of the team itself, as upstream.
func (s *Server) canGrantTeamOwner(r *http.Request, u *store.User, t *store.Team) bool {
	if s.Store.IsWorkspaceManager(r.Context(), t.WorkspaceID, u.ID) {
		return true
	}
	return s.Store.TeamRole(r.Context(), t.ID, u.ID) == "owner"
}

// teamOwnerCount counts a team's owners. A team keeps at least one: without
// one nobody could rename it or hand the rank out again.
func (s *Server) teamOwnerCount(r *http.Request, teamID int) int {
	members, err := s.Store.TeamMembers(r.Context(), teamID)
	if err != nil {
		return 0
	}
	n := 0
	for _, m := range members {
		if m.MemberRole == "owner" {
			n++
		}
	}
	return n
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
	role, ok := normalizeTeamRole(in.Role)
	if !ok {
		return badRequest("Role must be owner, manager or member")
	}
	target := r.PathValue("userId")
	if target == u.ID {
		return statusErr(http.StatusConflict, "You cannot change your own rank")
	}
	current := s.Store.TeamRole(r.Context(), t.ID, target)
	if (role == "owner" || current == "owner") && !s.canGrantTeamOwner(r, u, t) {
		return forbidden("Only a team owner can grant or take the owner rank")
	}
	if current == "owner" && role != "owner" && s.teamOwnerCount(r, t.ID) <= 1 {
		return statusErr(http.StatusConflict, "A team must keep at least one owner")
	}
	return s.ok(w, map[string]any{"ok": s.Store.UpdateTeamMember(r.Context(), t.ID, target, role) == nil})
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
	if s.Store.TeamRole(r.Context(), t.ID, target) == "owner" && s.teamOwnerCount(r, t.ID) <= 1 {
		return statusErr(http.StatusConflict, "A team must keep at least one owner")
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
	if s.Store.TeamRole(r.Context(), id, u.ID) == "owner" && s.teamOwnerCount(r, id) <= 1 {
		return statusErr(http.StatusConflict, "The last owner cannot leave the team")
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
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 50)
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	items := []map[string]any{}
	for _, p := range projects {
		if search != "" && !strings.Contains(strings.ToLower(p.Key), search) && !strings.Contains(strings.ToLower(p.Name), search) {
			continue
		}
		items = append(items, map[string]any{
			"id": p.ID, "key": p.Key, "ref": p.Key, "name": p.Name,
			"description": p.Description, "mcpEnabled": p.MCPEnabled,
			"memberCount": 0, "owners": []any{}, "isMember": true,
			"archivedAt": p.ArchivedAt, "createdAt": p.CreatedAt,
		})
	}
	total := len(items)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return s.ok(w, webPage(items[start:end], total, page, pageSize))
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
	ws, err := s.Store.WorkspaceByID(r.Context(), t.WorkspaceID)
	if err != nil {
		return s.created(w, p)
	}
	m, err := s.projectDTOFor(r, p, t, ws, u)
	if err != nil {
		return s.created(w, p)
	}
	return s.created(w, m)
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

func notificationSettingsDTO(saved map[string]any) map[string]any {
	str := func(m map[string]any, k string) string {
		if v, ok := m[k].(string); ok {
			return v
		}
		return ""
	}
	boolv := func(m map[string]any, k string) bool {
		if v, ok := m[k].(bool); ok {
			return v
		}
		return false
	}
	numOrNil := func(m map[string]any, k string) any {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
		return nil
	}
	section := func(k string) map[string]any {
		if v, ok := saved[k].(map[string]any); ok {
			return v
		}
		return map[string]any{}
	}
	sys := section("system")
	smtp := section("smtp")
	resend := section("resend")
	telegram := section("telegram")
	enc := str(smtp, "encryption")
	if enc != "none" && enc != "ssl" && enc != "tls" {
		enc = "none"
	}
	out := map[string]any{
		"system":          map[string]any{"enabled": boolv(sys, "enabled")},
		"systemAvailable": false,
		"smtp": map[string]any{
			"enabled": boolv(smtp, "enabled"), "host": str(smtp, "host"),
			"port": numOrNil(smtp, "port"), "encryption": enc,
			"username": str(smtp, "username"), "hasPassword": str(smtp, "password") != "",
			"timeout": numOrNil(smtp, "timeout"),
		},
		"resend": map[string]any{"enabled": boolv(resend, "enabled"), "hasApiKey": str(resend, "apiKey") != ""},
		"from":   str(saved, "from"),
		"telegram": map[string]any{
			"enabled": boolv(telegram, "enabled"), "hasBotToken": str(telegram, "botToken") != "",
		},
	}
	if cfg, ok := saved["_systemAvailable"].(bool); ok {
		out["systemAvailable"] = cfg
	}
	return out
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
	return s.ok(w, notificationSettingsDTO(settings))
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
	saved, _ := s.Store.TeamNotificationSettings(r.Context(), id)
	if saved == nil {
		saved = map[string]any{}
	}
	mergeSection := func(key string, mergeSecrets ...string) {
		nv, ok := in[key].(map[string]any)
		if !ok {
			return
		}
		cur, _ := saved[key].(map[string]any)
		if cur == nil {
			cur = map[string]any{}
		}
		for k, v := range nv {
			isSecret := false
			for _, sec := range mergeSecrets {
				if k == sec {
					isSecret = true
				}
			}
			if isSecret {
				if sv, ok := v.(string); !ok || sv == "" {
					continue
				}
			}
			cur[k] = v
		}
		saved[key] = cur
	}
	mergeSection("system")
	mergeSection("smtp", "password")
	mergeSection("resend", "apiKey")
	mergeSection("telegram", "botToken")
	if v, ok := in["from"].(string); ok {
		saved["from"] = strings.TrimSpace(v)
	}
	if smtp, ok := saved["smtp"].(map[string]any); ok {
		if enabled, _ := smtp["enabled"].(bool); enabled {
			if host, _ := smtp["host"].(string); strings.TrimSpace(host) == "" {
				return badRequest("SMTP host is required")
			}
			username, _ := smtp["username"].(string)
			password, _ := smtp["password"].(string)
			if username != "" && password == "" {
				return badRequest("SMTP password is required for this username")
			}
		}
	}
	if resend, ok := saved["resend"].(map[string]any); ok {
		if enabled, _ := resend["enabled"].(bool); enabled {
			if key, _ := resend["apiKey"].(string); key == "" {
				return badRequest("A Resend API key is required")
			}
		}
	}
	if err := s.Store.SetSetting(r.Context(), "team-notify:"+strconv.Itoa(id), saved); err != nil {
		return err
	}
	return s.ok(w, notificationSettingsDTO(saved))
}
