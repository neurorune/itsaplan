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

// ---------------- project discovery + settings ----------------

func (s *Server) searchProjects(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	projects, err := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	if err != nil {
		return err
	}
	out := []store.Project{}
	for _, p := range projects {
		if q == "" || strings.Contains(strings.ToLower(p.Name), q) || strings.Contains(strings.ToLower(p.Key), q) {
			out = append(out, p)
			if len(out) >= queryInt(r, "limit", 20) {
				break
			}
		}
	}
	return s.ok(w, out)
}

func (s *Server) projectWorkItems(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	issues := []store.IssueWithMeta{}
	for _, p := range projects {
		f := store.IssueFilter{ProjectID: p.ID, AssigneeID: &u.ID, OnlyRoots: true, Limit: queryInt(r, "limit", 50)}
		items, _ := s.Store.ListIssues(r.Context(), f)
		issues = append(issues, items...)
	}
	return s.ok(w, issues)
}

func (s *Server) projectSettings(w http.ResponseWriter, r *http.Request) error {
	p, team, ws, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	settings, _ := s.Store.ProjectSetting(r.Context(), p.ID, "general")
	return s.ok(w, map[string]any{"project": p, "team": team, "workspace": ws, "settings": settings})
}

var projectBoolFields = map[string]func(*store.Project) *bool{
	"mcpEnabled":              func(p *store.Project) *bool { return &p.MCPEnabled },
	"initiativesEnabled":      func(p *store.Project) *bool { return &p.InitiativesEnabled },
	"dashboardsEnabled":       func(p *store.Project) *bool { return &p.DashboardsEnabled },
	"documentsEnabled":        func(p *store.Project) *bool { return &p.DocumentsEnabled },
	"notesEnabled":            func(p *store.Project) *bool { return &p.NotesEnabled },
	"cyclesEnabled":           func(p *store.Project) *bool { return &p.CyclesEnabled },
	"subtasksEnabled":         func(p *store.Project) *bool { return &p.SubtasksEnabled },
	"checklistsEnabled":       func(p *store.Project) *bool { return &p.ChecklistsEnabled },
	"issueStatsEnabled":       func(p *store.Project) *bool { return &p.IssueStatsEnabled },
	"pointsEstimateEnabled":   func(p *store.Project) *bool { return &p.PointsEstimateEnabled },
	"timeEstimateEnabled":     func(p *store.Project) *bool { return &p.TimeEstimateEnabled },
	"timeLoggingEnabled":      func(p *store.Project) *bool { return &p.TimeLoggingEnabled },
	"requireClosedChecklists": func(p *store.Project) *bool { return &p.RequireClosedChecklists },
}

func (s *Server) applyProjectSettings(p *store.Project, raw map[string]any) bool {
	for key, setter := range projectBoolFields {
		if v, ok := raw[key].(bool); ok {
			*setter(p) = v
		}
	}
	if v, ok := raw["name"].(string); ok && strings.TrimSpace(v) != "" {
		p.Name = strings.TrimSpace(v)
	}
	if v, ok := raw["description"].(string); ok {
		p.Description = v
	}
	if v, ok := raw["icon"].(string); ok {
		p.Icon = &v
	}
	if v, ok := raw["color"].(string); ok && v != "" {
		p.Color = v
	}
	return true
}

func (s *Server) updateProjectSettings(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can change settings")
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	s.applyProjectSettings(p, in)
	if err := s.Store.UpdateProject(r.Context(), p); err != nil {
		return err
	}
	_ = s.Store.SetProjectSetting(r.Context(), p.ID, "general", in)
	full, _ := s.Store.ProjectByID(r.Context(), p.ID)
	return s.ok(w, full)
}

func (s *Server) projectSettingsSection(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	settings, err := s.Store.ProjectSetting(r.Context(), p.ID, r.PathValue("section"))
	if err != nil {
		return err
	}
	return s.ok(w, settings)
}

func (s *Server) updateProjectSettingsSection(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can change settings")
	}
	section := r.PathValue("section")
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if section == "general" || section == "subtasks" || section == "checklists" || section == "estimates" || section == "auto-archive" {
		s.applyProjectSettings(p, in)
		_ = s.Store.UpdateProject(r.Context(), p)
	}
	if err := s.Store.SetProjectSetting(r.Context(), p.ID, section, in); err != nil {
		return err
	}
	return s.ok(w, in)
}

func (s *Server) projectPreferences(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	prefs, _ := s.Store.UserPreference(r.Context(), u.ID)
	projectPrefs, _ := prefs["projects"].(map[string]any)
	if projectPrefs == nil {
		projectPrefs = map[string]any{}
	}
	out, _ := projectPrefs[strconv.Itoa(p.ID)].(map[string]any)
	if out == nil {
		out = map[string]any{}
	}
	return s.ok(w, out)
}

func (s *Server) updateProjectPreferences(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	prefs, _ := s.Store.UserPreference(r.Context(), u.ID)
	projectPrefs, _ := prefs["projects"].(map[string]any)
	if projectPrefs == nil {
		projectPrefs = map[string]any{}
	}
	projectPrefs[strconv.Itoa(p.ID)] = in
	if err := s.Store.UpdateUserPreferences(r.Context(), u.ID, map[string]any{"projects": projectPrefs}); err != nil {
		return err
	}
	return s.ok(w, in)
}

func (s *Server) projectNotificationPreferences(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	return s.ok(w, s.projectNotifySettings(r, p.ID, u.ID))
}

func (s *Server) updateProjectNotificationPreferences(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	_ = s.Store.SetSetting(r.Context(), "project-notify:"+strconv.Itoa(p.ID)+":"+u.ID, in)
	return s.ok(w, in)
}

func (s *Server) projectNotifySettings(r *http.Request, projectID int, userID string) map[string]any {
	raw, err := s.Store.Setting(r.Context(), "project-notify:"+strconv.Itoa(projectID)+":"+userID)
	if err == nil && raw != nil {
		var out map[string]any
		if json.Unmarshal(raw, &out) == nil {
			return out
		}
	}
	return map[string]any{"inApp": true, "email": false, "allIssues": false, "mentions": true}
}

func (s *Server) projectAnalytics(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	section := r.PathValue("section")
	switch section {
	case "", "stats":
		stats, err := s.Store.Stats(r.Context(), p.ID)
		if err != nil {
			return err
		}
		return s.ok(w, stats)
	case "throughput":
		v, err := s.Store.Throughput(r.Context(), p.ID, queryInt(r, "days", 30))
		if err != nil {
			return err
		}
		return s.ok(w, v)
	case "burnup":
		v, err := s.Store.Burnup(r.Context(), p.ID, queryInt(r, "days", 30))
		if err != nil {
			return err
		}
		return s.ok(w, v)
	case "pulse", "activity":
		v, err := s.Store.RecentActivity(r.Context(), p.ID, queryInt(r, "limit", 50))
		if err != nil {
			return err
		}
		return s.ok(w, v)
	case "agent-workload":
		v, err := s.Store.AssigneeLoad(r.Context(), p.ID)
		if err != nil {
			return err
		}
		return s.ok(w, v)
	case "breakdown":
		stats, err := s.Store.Stats(r.Context(), p.ID)
		if err != nil {
			return err
		}
		return s.ok(w, stats)
	case "agent-runs":
		runs, err := s.Store.Runs(r.Context(), p.ID, 0, "", queryInt(r, "limit", 50))
		if err != nil {
			return err
		}
		return s.ok(w, runs)
	case "agent-run-stats":
		agents, _ := s.Store.Agents(r.Context(), p.TeamID)
		stats := map[string]any{}
		for _, a := range agents {
			n, _ := s.Store.IssueActiveRunCount(r.Context(), a.ID)
			_ = n
		}
		stats["queued"] = 0
		return s.ok(w, stats)
	case "webhook-stats":
		return s.ok(w, map[string]any{"deliveries": 0, "failures": 0})
	default:
		stats, _ := s.Store.Stats(r.Context(), p.ID)
		return s.ok(w, stats)
	}
}

func (s *Server) projectMemberCandidates(w http.ResponseWriter, r *http.Request) error {
	p, team, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	members, _ := s.Store.TeamMembers(r.Context(), team.ID)
	current, _ := s.Store.ProjectMembers(r.Context(), p.ID)
	have := map[string]bool{}
	for _, m := range current {
		have[m.ID] = true
	}
	out := []store.User{}
	for _, m := range members {
		if !have[m.ID] {
			out = append(out, m.User)
		}
	}
	return s.ok(w, out)
}

func (s *Server) projectMentionCandidates(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	members, _ := s.Store.ProjectMembers(r.Context(), p.ID)
	out := []map[string]any{}
	for _, m := range members {
		out = append(out, map[string]any{"id": m.ID, "name": m.Name, "username": m.Username, "image": m.Image,
			"isAgent": m.IsAgent})
	}
	return s.ok(w, out)
}

func (s *Server) addProjectMember(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in struct {
		UserID string `json:"userId"`
		Email  string `json:"email"`
		Role   string `json:"role"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	uid := in.UserID
	if uid == "" && in.Email != "" {
		if u, err := s.Store.UserByEmail(r.Context(), in.Email); err == nil {
			uid = u.ID
		}
	}
	if uid == "" {
		return badRequest("Choose a person to add")
	}
	if in.Role == "" {
		in.Role = "member"
	}
	if err := s.Store.UpsertProjectMember(r.Context(), p.ID, uid, in.Role); err != nil {
		return err
	}
	members, _ := s.Store.ProjectMembers(r.Context(), p.ID)
	return s.created(w, members)
}

func (s *Server) updateProjectMember(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	uid := r.PathValue("userId")
	var in struct {
		Role        *string `json:"role"`
		Description *string `json:"description"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Role != nil && *in.Role != "" {
		if err := s.Store.UpsertProjectMember(r.Context(), p.ID, uid, *in.Role); err != nil {
			return err
		}
	}
	members, _ := s.Store.ProjectMembers(r.Context(), p.ID)
	return s.ok(w, members)
}

// ---------------- actions + templates ----------------

func (s *Server) listIssueActions(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	items, err := s.Store.IssueActions(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) createIssueAction(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in struct {
		Name  string         `json:"name"`
		Icon  *string        `json:"icon"`
		Patch map[string]any `json:"patch"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Name the action")
	}
	id, err := s.Store.CreateIssueAction(r.Context(), p.ID, in.Name, in.Icon, in.Patch)
	if err != nil {
		return err
	}
	items, _ := s.Store.IssueActions(r.Context(), p.ID)
	for _, a := range items {
		if a.ID == id {
			return s.created(w, a)
		}
	}
	return s.created(w, map[string]any{"id": id})
}

func (s *Server) updateIssueAction(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "actionId")
	if err != nil {
		return err
	}
	var in struct {
		Name  string         `json:"name"`
		Icon  *string        `json:"icon"`
		Patch map[string]any `json:"patch"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.UpdateIssueAction(r.Context(), id, p.ID, in.Name, in.Icon, in.Patch); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) deleteIssueAction(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "actionId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteIssueAction(r.Context(), id, p.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) reorderIssueActions(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.project(r, r.PathValue("projectRef")); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) applyIssueAction(w http.ResponseWriter, r *http.Request) error {
	x, p, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	actionID, err := pathInt(r, "actionId")
	if err != nil {
		return err
	}
	actions, _ := s.Store.IssueActions(r.Context(), p.ID)
	for _, a := range actions {
		if a.ID != actionID {
			continue
		}
		patch := store.IssuePatch(a.Patch)
		if _, err := s.Store.UpdateIssue(r.Context(), x.ID, patch); err != nil {
			return err
		}
		full, _ := s.Store.IssueByID(r.Context(), x.ID)
		return s.ok(w, full)
	}
	return notFound("Action not found")
}

func (s *Server) listIssueTemplates(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	items, err := s.Store.IssueTemplates(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) createIssueTemplate(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in struct {
		Name string         `json:"name"`
		Data map[string]any `json:"data"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = "Template"
	}
	id, err := s.Store.CreateIssueTemplate(r.Context(), p.ID, in.Name, in.Data)
	if err != nil {
		return err
	}
	return s.created(w, map[string]any{"id": id, "name": in.Name, "data": in.Data})
}

func (s *Server) updateIssueTemplate(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "templateId")
	if err != nil {
		return err
	}
	var in struct {
		Name string         `json:"name"`
		Data map[string]any `json:"data"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.UpdateIssueTemplate(r.Context(), id, p.ID, in.Name, in.Data); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) deleteIssueTemplate(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "templateId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteIssueTemplate(r.Context(), id, p.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- copy + charts ----------------

func (s *Server) copyProject(w http.ResponseWriter, r *http.Request) error {
	p, team, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can copy a project")
	}
	var in struct {
		Name string `json:"name"`
		Key  string `json:"key"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	name := firstNonEmpty(in.Name, p.Name+" copy")
	key := strings.ToUpper(firstNonEmpty(in.Key, p.Key+"C"))
	if _, err := s.Store.ProjectByKey(r.Context(), team.WorkspaceID, key); err == nil {
		key = strings.ToUpper(p.Key + "C" + security.Token(3))
	}
	cp := *p
	cp.ID = 0
	cp.Key = key
	cp.Name = name
	cp.CreatedAt = time.Time{}
	cp.ArchivedAt = nil
	if err := s.Store.CreateProject(r.Context(), &cp, u.ID); err != nil {
		return err
	}
	return s.created(w, cp)
}

func (s *Server) projectCharts(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	stats, _ := s.Store.Stats(r.Context(), p.ID)
	throughput, _ := s.Store.Throughput(r.Context(), p.ID, 14)
	return s.ok(w, map[string]any{"stats": stats, "throughput": throughput})
}

// ---------------- project invites ----------------

func (s *Server) listProjectInvites(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	items, err := s.Store.ProjectInvites(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) createProjectInvite(w http.ResponseWriter, r *http.Request) error {
	p, _, ws, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !validEmail(email) {
		return badRequest("Enter a valid email address")
	}
	role := firstNonEmpty(in.Role, "member")
	invite, err := s.Store.CreateInvite(r.Context(), p.TeamID, &p.ID, email, "member", &role, nil, u.ID)
	if err != nil {
		return badRequest("That person already has a pending invite")
	}
	link := s.Cfg.AppURL + "/invite/" + invite.Token
	go s.Mail.Send(email, "Join "+p.Name+" on "+ws.Name, "You have been invited to "+p.Name+".\n\nJoin here: "+link, "")
	return s.created(w, map[string]any{"invite": invite, "link": link})
}

func (s *Server) projectInviteFor(r *http.Request) (*store.Invite, *store.Project, error) {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return nil, nil, err
	}
	id, err := pathInt(r, "inviteId")
	if err != nil {
		return nil, nil, err
	}
	v, err := s.Store.ProjectInviteByID(r.Context(), id, p.ID)
	if err != nil {
		return nil, nil, notFound("Invite not found")
	}
	return v, p, nil
}

func (s *Server) emailProjectInvite(w http.ResponseWriter, r *http.Request) error {
	v, p, err := s.projectInviteFor(r)
	if err != nil {
		return err
	}
	link := s.Cfg.AppURL + "/invite/" + v.Token
	go s.Mail.Send(v.Email, "Join "+p.Name, "You have been invited to "+p.Name+".\n\nJoin here: "+link, "")
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) renewProjectInvite(w http.ResponseWriter, r *http.Request) error {
	v, _, err := s.projectInviteFor(r)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"invite": v, "link": s.Cfg.AppURL + "/invite/" + v.Token})
}

func (s *Server) deleteProjectInvite(w http.ResponseWriter, r *http.Request) error {
	v, _, err := s.projectInviteFor(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteInvite(r.Context(), v.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- project git ----------------

func (s *Server) projectRepositories(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	repos, err := s.Store.GitRepositories(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, repos)
}

func (s *Server) projectGitSettings(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	settings, _ := s.Store.ProjectSetting(r.Context(), p.ID, "git")
	repos, _ := s.Store.GitRepositories(r.Context(), p.ID)
	return s.ok(w, map[string]any{"settings": settings, "repositories": repos})
}

func (s *Server) updateProjectGitSettings(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	_ = s.Store.SetProjectSetting(r.Context(), p.ID, "git", in)
	return s.ok(w, in)
}

func (s *Server) projectGitSecret(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.project(r, r.PathValue("projectRef")); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"secret": "git_" + security.Token(20)})
}

func (s *Server) projectGitConnections(w http.ResponseWriter, r *http.Request) error {
	p, _, ws, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	_ = p
	conns, err := s.Store.GitConnections(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, conns)
}

func (s *Server) addProjectGitRepository(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	connID, _ := pathInt(r, "connectionId")
	var in struct {
		FullName string `json:"fullName"`
		Provider string `json:"provider"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.FullName == "" {
		return badRequest("Choose a repository")
	}
	id, err := s.Store.AddGitRepository(r.Context(), p.ID, &connID, in.FullName, firstNonEmpty(in.Provider, "github"))
	if err != nil {
		return err
	}
	return s.created(w, map[string]any{"id": id, "fullName": in.FullName})
}

func (s *Server) removeProjectGitRepository(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "repositoryId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteGitRepository(r.Context(), id, p.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) gitRepositoryMapping(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	settings, _ := s.Store.ProjectSetting(r.Context(), p.ID, "git:mapping:"+r.PathValue("repositoryId"))
	return s.ok(w, settings)
}

func (s *Server) updateGitRepositoryMapping(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	_ = s.Store.SetProjectSetting(r.Context(), p.ID, "git:mapping:"+r.PathValue("repositoryId"), in)
	return s.ok(w, in)
}

func (s *Server) importGitIssues(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	id, err := s.Store.CreateImportJob(r.Context(), p.ID, u.ID, "github", map[string]any{
		"repositoryId": r.PathValue("repositoryId"),
	})
	if err != nil {
		return err
	}
	return s.created(w, map[string]any{"importJobId": id, "status": "pending"})
}

// ---------------- import jobs ----------------

func (s *Server) listImportJobs(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	jobs, err := s.Store.ImportJobs(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, jobs)
}

func (s *Server) createImportJob(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Source string         `json:"source"`
		Config map[string]any `json:"config"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Source == "" {
		in.Source = "linear"
	}
	id, err := s.Store.CreateImportJob(r.Context(), p.ID, u.ID, in.Source, in.Config)
	if err != nil {
		return err
	}
	job, _ := s.Store.ImportJobByID(r.Context(), id)
	return s.created(w, job)
}

func (s *Server) exportImportJob(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	jobs, _ := s.Store.ImportJobs(r.Context(), p.ID)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="import-jobs.json"`)
	_ = json.NewEncoder(w).Encode(jobs)
	return nil
}

func (s *Server) importPreview(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.project(r, r.PathValue("projectRef")); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"source": r.PathValue("kind"), "projects": []any{}, "counts": map[string]int{}})
}

func (s *Server) importTestConnection(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.project(r, r.PathValue("projectRef")); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": false, "message": "Import connectors need an API token for the remote service."})
}

func (s *Server) getImportJob(w http.ResponseWriter, r *http.Request) error {
	idStr := r.PathValue("importId")
	if idStr == "" {
		idStr = r.PathValue("id")
	}
	id, err := strconv.Atoi(idStr)
	if err != nil {
		return badRequest("Invalid import id")
	}
	job, err := s.Store.ImportJobByID(r.Context(), id)
	if err != nil {
		return notFound("Import not found")
	}
	return s.ok(w, job)
}

func (s *Server) importJobAction(action string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		idStr := r.PathValue("importId")
		if idStr == "" {
			idStr = r.PathValue("id")
		}
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return badRequest("Invalid import id")
		}
		if action == "" {
			action = r.PathValue("action")
		}
		phase := map[string]string{"resume": "pending", "cancel": "canceled", "pause": "paused"}[action]
		if phase == "" {
			phase = "pending"
		}
		status := phase
		if action == "pause" {
			status = "paused"
		}
		if err := s.Store.SetImportStatus(r.Context(), id, phase, status, ""); err != nil {
			return err
		}
		return s.ok(w, map[string]any{"ok": true, "status": status})
	}
}
