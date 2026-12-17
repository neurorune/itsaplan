package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerWebCompat(mux *http.ServeMux) {
	// Workspace-level cycle lists used by Home and the Cycles section.
	mux.HandleFunc("GET /workspaces/{workspaceId}/cycles", s.h(s.webWorkspaceCycles))
	mux.HandleFunc("GET /workspaces/{workspaceId}/cycles/groups", s.h(s.webWorkspaceCycleGroups))
	mux.HandleFunc("GET /workspaces/{workspaceId}/cycles/completed", s.h(s.webWorkspaceCompletedCycles))
	mux.HandleFunc("GET /workspaces/{workspaceId}/cycles/permissions", s.h(s.webCyclePermissions))

	// Team settings used by upstream team pages and project creation.
	mux.HandleFunc("GET /teams/{teamId}/cycle-mode", s.h(s.webGetCycleMode))
	mux.HandleFunc("PUT /teams/{teamId}/cycle-mode", s.h(s.webSetCycleMode))
	mux.HandleFunc("PATCH /teams/{teamId}/cycle-mode", s.h(s.webSetCycleMode))
	mux.HandleFunc("POST /teams/{teamId}/cycles", s.h(s.webCreateTeamCycle))
	mux.HandleFunc("GET /teams/{teamId}/cycles/velocity", s.h(s.webTeamCycleVelocity))
}

func (s *Server) webWorkspaceCyclesFlat(r *http.Request, ws *store.Workspace) ([]map[string]any, []map[string]any, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, err
	}
	all := s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
	teams, err := s.Store.Teams(r.Context(), ws.ID, u.ID, all)
	if err != nil {
		return nil, nil, err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, all)
	teamByID := map[int]store.Team{}
	for _, t := range teams {
		teamByID[t.ID] = t
	}
	planned := r.URL.Query().Get("status") == "planned"
	filterIDs := map[int]bool{}
	if raw := r.URL.Query().Get("ids"); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
				filterIDs[n] = true
			}
		}
	}
	out := []map[string]any{}
	projectList := []map[string]any{}
	for _, p := range projects {
		if len(filterIDs) > 0 && !filterIDs[p.ID] {
			continue
		}
		projectList = append(projectList, map[string]any{
			"id": p.ID, "key": p.Key, "name": p.Name, "ref": p.Key,
		})
		cycles, err := s.Store.Cycles(r.Context(), p.ID, true)
		if err != nil {
			continue
		}
		team := teamByID[p.TeamID]
		for i := range cycles {
			c := cycles[i]
			status := webCycleStatus(c.StartDate, c.EndDate, c.CompletedAt)
			if planned && status == "completed" {
				continue
			}
			teamRef := team.Slug
			if teamRef == "" && team.ID != 0 {
				teamRef = strconv.Itoa(team.ID)
			}
			m := s.cycleResponseMap(r.Context(), &c)
			m["overCapacity"] = s.cycleOverCapacity(r.Context(), &c, cycles)
			m["teamName"], m["teamRef"] = team.Name, teamRef
			m["projectRef"], m["projectKey"], m["projectName"] = teamRef+"."+p.Key, p.Key, p.Name
			out = append(out, m)
		}
	}
	for _, t := range teams {
		if !s.Store.TeamRunsTeamCycles(r.Context(), t.ID) {
			continue
		}
		inFilter := len(filterIDs) == 0
		for _, p := range projects {
			if p.TeamID == t.ID && filterIDs[p.ID] {
				inFilter = true
			}
		}
		if !inFilter {
			continue
		}
		teamRef := t.Slug
		if teamRef == "" {
			teamRef = strconv.Itoa(t.ID)
		}
		cycles, _ := s.Store.TeamCycles(r.Context(), t.ID, true)
		for i := range cycles {
			c := cycles[i]
			status := webCycleStatus(c.StartDate, c.EndDate, c.CompletedAt)
			if planned && status == "completed" {
				continue
			}
			m := s.cycleResponseMap(r.Context(), &c)
			m["overCapacity"] = s.cycleOverCapacity(r.Context(), &c, cycles)
			m["teamName"], m["teamRef"] = t.Name, teamRef
			m["projectRef"], m["projectKey"], m["projectName"] = nil, nil, nil
			out = append(out, m)
		}
	}
	return out, projectList, nil
}

func (s *Server) webWorkspaceCycles(w http.ResponseWriter, r *http.Request) error {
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
	out, _, err := s.webWorkspaceCyclesFlat(r, ws)
	if err != nil {
		return err
	}
	return s.ok(w, out)
}

func (s *Server) webWorkspaceCycleGroups(w http.ResponseWriter, r *http.Request) error {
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
	all, _, err := s.webWorkspaceCyclesFlat(r, ws)
	if err != nil {
		return err
	}
	key := r.URL.Query().Get("key")
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 20)
	groups := []map[string]any{}
	for _, st := range []string{"active", "upcoming", "completed"} {
		if key != "" && key != st {
			continue
		}
		items := []map[string]any{}
		for _, c := range all {
			if c["status"] != st {
				continue
			}
			c["movedOn"] = 0
			items = append(items, c)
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
		groups = append(groups, map[string]any{"key": st, "items": items[start:end], "total": total})
	}
	return s.ok(w, groups)
}

func (s *Server) webWorkspaceCompletedCycles(w http.ResponseWriter, r *http.Request) error {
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
	all, _, err := s.webWorkspaceCyclesFlat(r, ws)
	if err != nil {
		return err
	}
	filtered := []map[string]any{}
	for _, c := range all {
		if c["status"] == "completed" {
			filtered = append(filtered, c)
		}
	}
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 20)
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

func (s *Server) webCyclePermissions(w http.ResponseWriter, r *http.Request) error {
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
	teamIDs := []int{}
	for _, t := range teams {
		teamIDs = append(teamIDs, t.ID)
	}
	projectIDs := []int{}
	for _, p := range projects {
		projectIDs = append(projectIDs, p.ID)
	}
	return s.ok(w, map[string]any{
		"createTeams": teamIDs, "editTeams": teamIDs, "deleteTeams": teamIDs,
		"createProjects": projectIDs, "editProjects": projectIDs, "deleteProjects": projectIDs,
	})
}

func (s *Server) webGetCycleMode(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	teamCycles := s.Store.TeamRunsTeamCycles(r.Context(), t.ID)
	finishing, deleting, moving, _ := s.Store.CycleModePreview(r.Context(), t.ID, !teamCycles)
	return s.ok(w, map[string]any{"teamCycles": teamCycles, "finishing": finishing, "deleting": deleting, "moving": moving})
}

func (s *Server) webSetCycleMode(w http.ResponseWriter, r *http.Request) error {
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
		return forbidden("Only team managers can change cycle mode")
	}
	var in struct {
		TeamCycles bool `json:"teamCycles"`
		FirstCycle *struct {
			Name      string `json:"name"`
			Goal      string `json:"goal"`
			StartDate string `json:"startDate"`
			EndDate   string `json:"endDate"`
		} `json:"firstCycle"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	current := s.Store.TeamRunsTeamCycles(r.Context(), t.ID)
	if current == in.TeamCycles {
		return s.ok(w, map[string]any{"teamCycles": in.TeamCycles, "cycle": nil, "moved": 0})
	}
	if in.TeamCycles && in.FirstCycle == nil {
		return badRequest("Set up the first team cycle to switch")
	}
	start := time.Now()
	end := start.AddDate(0, 0, 14)
	if in.FirstCycle != nil {
		if in.FirstCycle.StartDate != "" {
			start = parseDate(in.FirstCycle.StartDate)
		}
		if in.FirstCycle.EndDate != "" {
			end = parseDate(in.FirstCycle.EndDate)
		}
	}
	if end.Before(start) {
		return badRequest("The cycle ends before it starts")
	}
	if in.TeamCycles && webCycleStatus(start, end, nil) == "completed" {
		return badRequest("The first team cycle must not have ended")
	}
	running, upcoming, _ := s.Store.CyclesLeavingMode(r.Context(), t.ID, in.TeamCycles)
	for _, c := range running {
		_ = s.Store.FinishCycle(r.Context(), c.ID)
	}
	for _, c := range upcoming {
		_ = s.Store.DeleteCycle(r.Context(), c.ID)
	}
	if err := s.Store.SetTeamCycles(r.Context(), t.ID, in.TeamCycles); err != nil {
		return err
	}
	var opened *store.Cycle
	if in.TeamCycles {
		name := strings.TrimSpace(in.FirstCycle.Name)
		if name == "" {
			name = "Cycle " + start.Format("Jan 2")
		}
		opened = &store.Cycle{TeamID: &t.ID, Name: name, Goal: in.FirstCycle.Goal, StartDate: start, EndDate: end}
		if err := s.Store.CreateCycle(r.Context(), opened); err != nil {
			return err
		}
	}
	moved := 0
	for _, c := range running {
		var target *int
		if opened != nil {
			target = &opened.ID
		}
		if n, err := s.Store.TransferCycleIssues(r.Context(), c.ID, target); err == nil {
			moved += n
		}
	}
	var cycleOut any
	if opened != nil {
		full, _ := s.Store.CycleByID(r.Context(), opened.ID)
		cycleOut = s.cycleResponseMap(r.Context(), full)
	}
	return s.ok(w, map[string]any{"teamCycles": in.TeamCycles, "cycle": cycleOut, "moved": moved})
}

func (s *Server) webCreateTeamCycle(w http.ResponseWriter, r *http.Request) error {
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
		return forbidden("Only team managers can create cycles")
	}
	if !s.Store.TeamRunsTeamCycles(r.Context(), t.ID) {
		return statusErr(http.StatusConflict, "The team plans in cycles of each project")
	}
	var in struct {
		Name      string `json:"name"`
		Goal      string `json:"goal"`
		StartDate string `json:"startDate"`
		EndDate   string `json:"endDate"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	start := time.Now()
	end := start.AddDate(0, 0, 14)
	if in.StartDate != "" {
		start = parseDate(in.StartDate)
	}
	if in.EndDate != "" {
		end = parseDate(in.EndDate)
	}
	if end.Before(start) {
		return badRequest("The cycle ends before it starts")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Cycle " + start.Format("Jan 2")
	}
	teamID := t.ID
	c := &store.Cycle{TeamID: &teamID, Name: name, Goal: in.Goal, StartDate: start, EndDate: end}
	if err := s.Store.CreateCycle(r.Context(), c); err != nil {
		return err
	}
	full, err := s.Store.CycleByID(r.Context(), c.ID)
	if err != nil {
		return err
	}
	return s.created(w, s.cycleResponseMap(r.Context(), full))
}

func (s *Server) webTeamCycleVelocity(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	if _, _, err := s.team(r, id); err != nil {
		return err
	}
	cycles, _ := s.Store.TeamCycles(r.Context(), id, true)
	finished := []store.Cycle{}
	for _, c := range cycles {
		if c.CompletedAt != nil {
			finished = append(finished, c)
		}
	}
	count := queryInt(r, "count", 7)
	if len(finished) > count {
		finished = finished[len(finished)-count:]
	}
	items := []map[string]any{}
	for _, c := range finished {
		issues, _ := s.Store.CycleIssues(r.Context(), c.ID)
		done := cycleIssueList(issues, func(x store.IssueWithMeta) bool { return x.StateType == "completed" })
		items = append(items, map[string]any{
			"id": c.ID, "name": c.Name, "startDate": c.StartDate, "endDate": c.EndDate,
			"completedAt": c.CompletedAt, "planned": cycleMeasure(issues),
			"added": map[string]any{"issues": 0, "points": 0.0}, "completed": cycleMeasure(done),
			"movedOn": map[string]any{"issues": 0, "points": 0.0},
		})
	}
	return s.ok(w, map[string]any{"cycles": items})
}

func (s *Server) webTeamProjectDefaults(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	if _, _, err := s.team(r, id); err != nil {
		return err
	}
	ids, _ := s.Store.TeamDefaultAgentIDs(r.Context(), id)
	if ids == nil {
		ids = []int{}
	}
	return s.ok(w, map[string]any{"defaultAgentIds": ids})
}

func (s *Server) webSetTeamProjectDefaults(w http.ResponseWriter, r *http.Request) error {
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

func (s *Server) webGetTeamMCP(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	projects, _ := s.Store.TeamProjects(r.Context(), id)
	items := []map[string]any{}
	for _, p := range projects {
		items = append(items, map[string]any{"projectId": p.ID, "enabled": p.MCPEnabled})
	}
	return s.ok(w, map[string]any{"enabled": t.MCPEnabled, "projects": items})
}

func (s *Server) webSetTeamMCP(w http.ResponseWriter, r *http.Request) error {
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
		_ = s.Store.UpdateTeam(r.Context(), t)
	}
	for _, p := range in.Projects {
		_, _ = s.Store.Pool.Exec(r.Context(), `UPDATE project SET mcp_enabled=$3 WHERE id=$2 AND team_id=$1`,
			t.ID, p.ProjectID, p.Enabled)
	}
	return s.webGetTeamMCP(w, r)
}

func (s *Server) webTeamProjectOptions(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	projects, _ := s.Store.TeamProjects(r.Context(), id)
	out := []map[string]any{}
	for _, p := range projects {
		ref := t.Slug
		if ref == "" {
			ref = strconv.Itoa(t.ID)
		}
		out = append(out, map[string]any{
			"id": p.ID, "key": p.Key, "ref": ref + "." + p.Key,
			"name": p.Name, "mcpEnabled": p.MCPEnabled,
		})
	}
	return s.ok(w, out)
}

func (s *Server) webTeamProjectDetail(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	pid, err := pathInt(r, "projectId")
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	p, err := s.Store.ProjectByID(r.Context(), pid)
	if err != nil || p.TeamID != t.ID {
		return notFound("Project not found")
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

func (s *Server) webTeamProjectMembers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	pid, err := pathInt(r, "projectId")
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	p, err := s.Store.ProjectByID(r.Context(), pid)
	if err != nil || p.TeamID != t.ID {
		return notFound("Project not found")
	}
	members, _ := s.Store.ProjectMembersFull(r.Context(), p.ID)
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 50)
	total := len(members)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return s.ok(w, webPage(members[start:end], total, page, pageSize))
}
