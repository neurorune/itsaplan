package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/imports"
	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

// ---------------- project discovery + settings ----------------

func (s *Server) searchProjects(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	var ws *store.Workspace
	if wid := queryInt(r, "workspaceId", 0); wid > 0 {
		ws, err = s.Store.WorkspaceByID(r.Context(), wid)
		if err != nil || !s.canAccessWorkspace(r, u, ws) {
			return notFound("Workspace not found")
		}
	} else {
		ws, err = s.workspace(r)
		if err != nil {
			return err
		}
	}
	all, err := s.webProjectList(r, ws, u)
	if err != nil {
		return err
	}
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	teamFilter := queryInt(r, "teamId", 0)
	idFilter := map[int]bool{}
	for _, id := range parseIDList(q.Get("ids")) {
		idFilter[id] = true
	}
	var wantFav, wantHidden *bool
	if v := q.Get("favorite"); v == "true" || v == "false" {
		b := v == "true"
		wantFav = &b
	}
	if v := q.Get("hidden"); v == "true" || v == "false" {
		b := v == "true"
		wantHidden = &b
	}
	out := []map[string]any{}
	for _, p := range all {
		pid, _ := p["id"].(int)
		if len(idFilter) > 0 && !idFilter[pid] {
			continue
		}
		if teamFilter > 0 {
			if tid, ok := p["teamId"].(int); !ok || tid != teamFilter {
				continue
			}
		}
		if wantFav != nil {
			isFav, _ := p["isFavorite"].(bool)
			if isFav != *wantFav {
				continue
			}
		}
		if wantHidden != nil {
			isHidden, _ := p["isHidden"].(bool)
			if isHidden != *wantHidden {
				continue
			}
		}
		if text != "" {
			name, _ := p["name"].(string)
			key, _ := p["key"].(string)
			ref, _ := p["ref"].(string)
			if !strings.Contains(strings.ToLower(name), text) && !strings.Contains(strings.ToLower(key), text) && !strings.Contains(strings.ToLower(ref), text) {
				continue
			}
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool {
		fi, _ := out[i]["isFavorite"].(bool)
		fj, _ := out[j]["isFavorite"].(bool)
		if fi != fj {
			return fi
		}
		ni, _ := out[i]["name"].(string)
		nj, _ := out[j]["name"].(string)
		return strings.ToLower(ni) < strings.ToLower(nj)
	})
	page := queryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	pageSize := queryInt(r, "pageSize", 20)
	if pageSize <= 0 {
		pageSize = 20
	}
	total := len(out)
	startIdx := (page - 1) * pageSize
	if startIdx > total {
		startIdx = total
	}
	endIdx := startIdx + pageSize
	if endIdx > total {
		endIdx = total
	}
	return s.ok(w, webPage(out[startIdx:endIdx], total, page, pageSize))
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
		if err := s.Store.UpdateProject(r.Context(), p); err != nil {
			return err
		}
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
	prefs, err := s.Store.ProjectNotificationPreference(r.Context(), u.ID, p.ID)
	if err != nil {
		return err
	}
	if prefs == nil {
		prefs = notificationDefaultsMap(s.Store.UserNotificationDefaults(r.Context(), u.ID))
	}
	return s.ok(w, prefs)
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
	if err := s.Store.SetProjectNotificationPreferences(r.Context(), u.ID, p.ID, in); err != nil {
		return err
	}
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
		out, err := s.Store.AnalyticsStatsMap(r.Context(), p.ID)
		if err != nil {
			return err
		}
		return s.ok(w, out)
	case "breakdown":
		out, err := s.Store.AnalyticsBreakdown(r.Context(), p.ID, r.URL.Query().Get("by"))
		if err != nil {
			return err
		}
		return s.ok(w, out)
	case "throughput":
		weeks := queryInt(r, "weeks", 12)
		if weeks <= 0 {
			weeks = 12
		}
		out, err := s.Store.AnalyticsThroughputWeeks(r.Context(), p.ID, weeks)
		if err != nil {
			return err
		}
		return s.ok(w, out)
	case "burnup", "burn-down", "burndown":
		days := queryInt(r, "days", 30)
		raw, err := s.Store.Burnup(r.Context(), p.ID, days)
		if err != nil {
			return err
		}
		points := make([]map[string]any, 0, len(raw))
		for _, d := range raw {
			points = append(points, map[string]any{
				"date": d.Day, "scope": d.Count, "started": d.Count, "completed": int(d.Value),
			})
		}
		return s.ok(w, map[string]any{
			"days": points,
			"forecast": map[string]any{
				"windowDays": 14, "velocityPerDay": 0, "scopeGrowthPerDay": 0,
				"remaining": 0, "projectedScope": 0,
				"projectedDate": nil, "optimisticDate": nil, "pessimisticDate": nil,
			},
			"targetDate": nil,
		})
	case "pulse":
		unit := r.URL.Query().Get("unit")
		columns := queryInt(r, "columns", 20)
		out, err := s.Store.AnalyticsPulse(r.Context(), p.ID, unit, columns)
		if err != nil {
			return err
		}
		return s.ok(w, out)
	case "activity":
		items, _ := s.Store.AnalyticsActivityPage(r.Context(), p.ID, queryInt(r, "limit", 50))
		if items == nil {
			items = []map[string]any{}
		}
		return s.ok(w, map[string]any{"items": items, "nextCursor": nil})
	case "heatmap":
		out, err := s.Store.ActivityHeatmap(r.Context(), p.ID, queryInt(r, "days", 180))
		if err != nil {
			return err
		}
		return s.ok(w, out)
	case "agent-workload", "agent_workload":
		return s.ok(w, []map[string]any{})
	case "agent-runs":
		runs, _ := s.Store.Runs(r.Context(), p.ID, 0, "", queryInt(r, "limit", 50))
		out := make([]map[string]any, 0, len(runs))
		for _, run := range runs {
			out = append(out, map[string]any{
				"id": run.ID, "status": run.Status, "trigger": run.Trigger,
				"agentId": run.AgentID, "agentName": "", "issueId": run.IssueID,
				"issueSequence": nil, "lastError": run.LastError, "createdAt": run.CreatedAt,
			})
		}
		return s.ok(w, out)
	case "agent-run-stats":
		return s.ok(w, map[string]any{"total": 0, "success": 0, "failed": 0, "pending": 0})
	case "webhook-stats":
		return s.ok(w, map[string]any{
			"total": 0, "success": 0, "failed": 0, "pending": 0,
			"activeWebhooks": 0, "disabledWebhooks": 0,
		})
	case "velocity":
		v, err := s.Store.Velocity(r.Context(), p.ID, queryInt(r, "limit", 8))
		if err != nil {
			return err
		}
		return s.ok(w, v)
	default:
		out, err := s.Store.AnalyticsStatsMap(r.Context(), p.ID)
		if err != nil {
			return err
		}
		return s.ok(w, out)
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
	out := []map[string]any{}
	for _, m := range members {
		if !have[m.ID] {
			u := m.User
			out = append(out, map[string]any{
				"userId": u.ID, "name": u.Name, "email": u.Email, "username": u.Username,
				"image": store.AvatarImage(u.ID, u.Image), "isAgent": u.IsAgent,
			})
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
		kind := "member"
		if m.IsAgent {
			kind = "agent"
		}
		username := ""
		if m.Username != nil {
			username = *m.Username
		}
		out = append(out, map[string]any{"userId": m.ID, "name": m.Name, "username": username,
			"image": store.AvatarImage(m.ID, m.Image), "kind": kind})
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
		RoleID      *int    `json:"roleId"`
		Description *string `json:"description"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Role != nil && *in.Role != "" {
		if err := s.Store.UpsertProjectMemberFull(r.Context(), p.ID, uid, *in.Role, in.RoleID, nil); err != nil {
			return err
		}
	}
	if in.Description != nil {
		if _, err := s.Store.SetProjectMemberDescription(r.Context(), p.ID, uid, *in.Description); err != nil {
			return err
		}
	}
	members, _ := s.Store.ProjectMembersFull(r.Context(), p.ID)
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
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in struct {
		OrderedIDs []int `json:"orderedIds"`
		IDs        []int `json:"ids"`
		Order      []int `json:"order"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	ids := in.OrderedIDs
	if len(ids) == 0 {
		ids = in.IDs
	}
	if len(ids) == 0 {
		ids = in.Order
	}
	if len(ids) == 0 {
		return badRequest("ids are required")
	}
	if err := s.Store.ReorderIssueActions(r.Context(), p.ID, ids); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true, "ids": ids})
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

func (s *Server) getIssueTemplate(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "templateId")
	if err != nil {
		return err
	}
	items, _ := s.Store.IssueTemplates(r.Context(), p.ID)
	for _, t := range items {
		if t.ID == id {
			return s.ok(w, t)
		}
	}
	return notFound("Template not found")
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
		if errors.Is(err, store.ErrInvitePending) {
			return statusErr(http.StatusConflict, "A pending invite for this email already exists")
		}
		return err
	}
	_ = s.Store.SetInviteExpiry(r.Context(), invite.ID, time.Now().Add(14*24*time.Hour))
	link := s.Cfg.AppURL + "/invite/" + invite.Token
	go s.Mail.Send(email, "Join "+p.Name+" on "+ws.Name, "You have been invited to "+p.Name+".\n\nJoin here: "+link, "")
	ctx, err := s.Store.InviteContextByID(r.Context(), invite.ID)
	if err != nil {
		return err
	}
	return s.created(w, inviteResultMap(ctx, s.Mail.Enabled(), false))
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
	return s.ok(w, map[string]any{"emailQueued": s.Mail.Enabled()})
}

func (s *Server) renewProjectInvite(w http.ResponseWriter, r *http.Request) error {
	v, p, err := s.projectInviteFor(r)
	if err != nil {
		return err
	}
	if v.Status != "pending" {
		return statusErr(http.StatusConflict, "This invite is no longer pending")
	}
	renewed, err := s.Store.RenewInvite(r.Context(), v.ID, security.NewID(), time.Now().Add(14*24*time.Hour))
	if err != nil {
		return notFound("Invite not found")
	}
	link := s.Cfg.AppURL + "/invite/" + renewed.Token
	go s.Mail.Send(renewed.Email, "Join "+p.Name, "You have been invited to "+p.Name+".\n\nJoin here: "+link, "")
	ctx, err := s.Store.InviteContextByID(r.Context(), renewed.ID)
	if err != nil {
		return err
	}
	return s.created(w, inviteResultMap(ctx, s.Mail.Enabled(), false))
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
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		// Secrets are only visible to project admins.
		for _, k := range []string{"secret", "webhookSecret", "token"} {
			delete(settings, k)
		}
	}
	return s.ok(w, map[string]any{"settings": settings, "repositories": repos})
}

func (s *Server) updateProjectGitSettings(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can change git settings")
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.SetProjectSetting(r.Context(), p.ID, "git", in); err != nil {
		return err
	}
	return s.ok(w, in)
}

func (s *Server) projectGitSecret(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can rotate the git webhook secret")
	}
	settings, _ := s.Store.ProjectSetting(r.Context(), p.ID, "git")
	if settings == nil {
		settings = map[string]any{}
	}
	secret := "git_" + security.Token(20)
	settings["secret"] = secret
	if str, _ := settings["webhookId"].(string); str == "" {
		settings["webhookId"] = security.Token(12)
	}
	if err := s.Store.SetProjectSetting(r.Context(), p.ID, "git", settings); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"secret": secret, "webhookId": settings["webhookId"]})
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
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can add repositories")
	}
	connID, err := pathInt(r, "connectionId")
	if err != nil {
		return err
	}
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
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can remove repositories")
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
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can change repository mappings")
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.SetProjectSetting(r.Context(), p.ID, "git:mapping:"+r.PathValue("repositoryId"), in); err != nil {
		return err
	}
	return s.ok(w, in)
}

func (s *Server) importGitIssues(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.project(r, r.PathValue("projectRef")); err != nil {
		return err
	}
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	// The import worker has no GitHub connector (upstream supports Plane,
	// Linear and Trello only). Fail here instead of queueing a job that can
	// never run.
	return badRequest("Importing issues from a Git repository is not supported yet. Export the issues and use a CSV/JSON import instead.")
}

// ---------------- import jobs ----------------

// importJobDTO is the upstream-ish job shape: metadata plus per-entity
// counts, a log summary and a coarse progress percentage.
func (s *Server) importJobDTO(r *http.Request, j *store.ImportJobFull) map[string]any {
	counts, _ := s.Store.ImportJobCounts(r.Context(), j.ID)
	summary, _ := s.Store.ImportJobLogSummary(r.Context(), j.ID)
	discovered, created := 0, 0
	for _, c := range counts {
		discovered += c["discovered"]
		created += c["created"]
	}
	progress := 0
	if discovered > 0 {
		progress = created * 100 / discovered
		if progress > 100 {
			progress = 100
		}
	}
	out := map[string]any{
		"id": j.ID, "projectId": j.ProjectID, "source": j.Source, "phase": j.Phase, "status": j.Status,
		"config": j.Config, "counts": counts, "log": summary, "progress": progress,
		"attempts": j.Attempts, "nextAttemptAt": j.NextAttemptAt,
		"createdAt": j.CreatedAt, "updatedAt": j.UpdatedAt,
	}
	if j.SourceProjectName != nil {
		out["sourceProjectName"] = *j.SourceProjectName
	}
	if j.SourceProjectURL != nil {
		out["sourceProjectUrl"] = *j.SourceProjectURL
	}
	if j.SourceProjectName != nil || j.SourceProjectURL != nil {
		var name, url any
		if j.SourceProjectName != nil {
			name = *j.SourceProjectName
		}
		if j.SourceProjectURL != nil {
			url = *j.SourceProjectURL
		}
		out["sourceProject"] = map[string]any{"name": name, "url": url}
	} else {
		out["sourceProject"] = nil
	}
	if j.LastError != nil {
		out["lastError"] = *j.LastError
	}
	return out
}

// importJobFor loads a job and asserts the caller can see its project.
func (s *Server) importJobFor(r *http.Request, id int) (*store.ImportJobFull, error) {
	j, err := s.Store.GetImportJobFull(r.Context(), id)
	if err != nil {
		return nil, notFound("Import not found")
	}
	if _, _, _, err := s.projectByID(r, j.ProjectID); err != nil {
		return nil, notFound("Import not found")
	}
	return j, nil
}

func importIDFor(r *http.Request) (int, error) {
	idStr := firstNonEmpty(r.PathValue("id"), r.PathValue("importId"))
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		return 0, badRequest("Invalid import id")
	}
	return id, nil
}

func (s *Server) listImportJobs(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	jobs, err := s.Store.ListImportJobsFull(r.Context(), p.ID)
	if err != nil {
		return err
	}
	out := make([]map[string]any, 0, len(jobs))
	for i := range jobs {
		out = append(out, s.importJobDTO(r, &jobs[i]))
	}
	return s.ok(w, out)
}

// splitImportConfig keeps secrets out of the plaintext config column. The
// returned credential is a JSON object (the worker decrypts and unmarshals it),
// so keys keep their original names.
func splitImportConfig(cfg map[string]any) (map[string]any, string) {
	clean := map[string]any{}
	cred := map[string]any{}
	for k, v := range cfg {
		switch strings.ToLower(k) {
		case "token", "apitoken", "apikey", "api_key", "password", "secret", "access_token", "credential":
			if str, ok := v.(string); ok && strings.TrimSpace(str) != "" {
				cred[k] = strings.TrimSpace(str)
			}
		default:
			clean[k] = v
		}
	}
	// The connectors read apiKey; accept a generic token under that name too.
	if _, ok := cred["apiKey"]; !ok {
		if t, ok := cred["token"]; ok {
			cred["apiKey"] = t
		} else if t, ok := cred["apiToken"]; ok {
			cred["apiKey"] = t
		}
	}
	if len(cred) == 0 {
		return clean, ""
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return clean, ""
	}
	return clean, string(raw)
}

func (s *Server) createImportJob(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	// The upstream client sends the source fields flat (source, apiToken,
	// teamId, ...); older clients nested them under config. Accept both.
	var raw map[string]any
	if err := decodeJSON(r, &raw); err != nil {
		return err
	}
	source := strings.ToLower(strings.TrimSpace(strFromAny(raw["source"])))
	if source == "" {
		source = "linear"
	}
	if !importJobSourceKnown(source) {
		return badRequest("Import source %q is not supported. Use Plane, Linear, Trello, or a CSV/JSON import.", source)
	}
	cfg, _ := raw["config"].(map[string]any)
	if cfg == nil {
		cfg = map[string]any{}
	}
	for k, v := range raw {
		if k == "source" || k == "config" {
			continue
		}
		if _, exists := cfg[k]; !exists {
			cfg[k] = v
		}
	}
	clean, credential := splitImportConfig(cfg)
	credentialCiphertext := ""
	if credential != "" {
		credentialCiphertext = s.encSecret(credential)
	}
	id, err := s.Store.InsertImportJob(r.Context(), p.ID, u.ID, source, clean, credentialCiphertext)
	if err != nil {
		return err
	}
	job, err := s.Store.GetImportJobFull(r.Context(), id)
	if err != nil {
		return err
	}
	return s.created(w, s.importJobDTO(r, job))
}

// exportImportJob returns a portable project snapshot (project, workflow
// columns and issues) that can be imported elsewhere.
func (s *Server) exportImportJob(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	cols, _ := s.Store.Columns(r.Context(), p.ID)
	issues, _ := s.Store.ListIssues(r.Context(), store.IssueFilter{ProjectID: p.ID, Limit: 100000})
	snapshot := map[string]any{
		"format":     "itsaplan-project-snapshot",
		"version":    1,
		"exportedAt": time.Now().UTC(),
		"project": map[string]any{
			"key": p.Key, "name": p.Name, "description": p.Description, "color": p.Color,
			"mcpEnabled": p.MCPEnabled, "cyclesEnabled": p.CyclesEnabled,
			"documentsEnabled": p.DocumentsEnabled, "initiativesEnabled": p.InitiativesEnabled,
		},
		"columns": cols,
		"issues":  issues,
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="`+p.Key+`-snapshot.json"`)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(snapshot)
}

func importSourceKnown(source string) bool {
	switch source {
	case "linear", "jira", "github", "gitlab", "asana", "notion", "trello", "clickup", "monday", "csv", "json":
		return true
	}
	return false
}

// importJobSourceKnown lists the sources the import worker can actually fetch.
// Preview/test-connection may probe more providers, but a job for one without a
// worker connector would only fail later.
func importJobSourceKnown(source string) bool {
	switch source {
	case "linear", "plane", "trello":
		return true
	}
	return false
}

// importConnectorTarget builds the HTTP probe used by preview/test-connection.
func importConnectorTarget(ctx context.Context, source string, cfg map[string]any, token string) (string, string, map[string]string, any, error) {
	source = strings.ToLower(strings.TrimSpace(source))
	base := strings.TrimSpace(strFromAny(cfg["baseUrl"]))
	if base == "" {
		base = strings.TrimSpace(strFromAny(cfg["url"]))
	}
	if base != "" {
		validated, err := validateOutboundHTTPURL(ctx, base, false, false)
		if err != nil {
			return "", "", nil, nil, badRequest("%s", err.Error())
		}
		base = validated
	}
	token = strings.TrimSpace(token)
	switch source {
	case "linear":
		return http.MethodPost, "https://api.linear.app/graphql", map[string]string{"Authorization": token}, map[string]any{"query": "{ viewer { id name } }"}, nil
	case "github":
		return http.MethodGet, "https://api.github.com/user", gitAuthHeaders("github", token), nil, nil
	case "gitlab":
		u := base
		if u == "" {
			u = "https://gitlab.com"
		}
		return http.MethodGet, strings.TrimRight(u, "/") + "/api/v4/user", gitAuthHeaders("gitlab", token), nil, nil
	case "jira":
		if base == "" {
			return "", "", nil, nil, badRequest("baseUrl is required for Jira")
		}
		email := strings.TrimSpace(strFromAny(cfg["email"]))
		return http.MethodGet, strings.TrimRight(base, "/") + "/rest/api/3/myself",
			map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(email+":"+token))}, nil, nil
	case "asana":
		return http.MethodGet, "https://app.asana.com/api/1.0/users/me", map[string]string{"Authorization": "Bearer " + token}, nil, nil
	case "notion":
		return http.MethodGet, "https://api.notion.com/v1/users/me",
			map[string]string{"Authorization": "Bearer " + token, "Notion-Version": "2022-06-28"}, nil, nil
	case "trello":
		return http.MethodGet, "https://api.trello.com/1/members/me?key=" + url.QueryEscape(strFromAny(cfg["key"])) + "&token=" + url.QueryEscape(token), nil, nil, nil
	case "clickup":
		return http.MethodGet, "https://api.clickup.com/api/v2/user", map[string]string{"Authorization": token}, nil, nil
	case "monday":
		return http.MethodPost, "https://api.monday.com/v2", map[string]string{"Authorization": token}, map[string]any{"query": "{ me { id name } }"}, nil
	}
	if base != "" {
		return http.MethodGet, base, map[string]string{"Authorization": "Bearer " + token}, nil, nil
	}
	return "", "", nil, nil, badRequest("Unknown import source: %s", source)
}

// importConnectorInput is the shared body for preview/test-connection.
type importConnectorInput struct {
	Source string         `json:"source"`
	Config map[string]any `json:"config"`
	Token  string         `json:"token"`
}

func (in *importConnectorInput) normalize(r *http.Request) {
	if in.Config == nil {
		in.Config = map[string]any{}
	}
	in.Source = strings.ToLower(firstNonEmpty(r.PathValue("kind"), in.Source))
}

func (in importConnectorInput) apiToken() string {
	return firstNonEmpty(in.Token, strFromAny(in.Config["token"]), strFromAny(in.Config["apiToken"]))
}

// importConnectorProbe runs the shared connectors for Plane/Linear/Trello.
// preview selects a state/member preview instead of a plain connection test.
func (s *Server) importConnectorProbe(w http.ResponseWriter, r *http.Request, in importConnectorInput, preview bool) (bool, error) {
	ctx := r.Context()
	switch in.Source {
	case "linear":
		token := in.apiToken()
		if preview {
			teamID := firstNonEmpty(strFromAny(in.Config["teamId"]), strFromAny(in.Config["linearTeamId"]))
			states, err := imports.LinearPreviewStates(ctx, token, teamID)
			if err != nil {
				return true, s.ok(w, map[string]any{"source": "linear", "states": []any{}, "message": err.Error()})
			}
			return true, s.ok(w, map[string]any{"source": "linear", "states": states})
		}
		teams, err := imports.LinearTestConnection(ctx, token)
		if err != nil {
			return true, s.ok(w, map[string]any{"ok": false, "source": "linear", "message": err.Error()})
		}
		return true, s.ok(w, map[string]any{"ok": true, "source": "linear", "teams": teams, "projects": teams, "message": "Connected to Linear."})
	case "plane":
		base := strFromAny(in.Config["baseUrl"])
		slug := firstNonEmpty(strFromAny(in.Config["workspaceSlug"]), strFromAny(in.Config["workspace"]))
		token := in.apiToken()
		if preview {
			projectID := firstNonEmpty(strFromAny(in.Config["planeProjectId"]), strFromAny(in.Config["projectId"]))
			states, err := imports.PlanePreviewStates(ctx, base, slug, token, projectID)
			if err != nil {
				return true, s.ok(w, map[string]any{"source": "plane", "states": []any{}, "message": err.Error()})
			}
			return true, s.ok(w, map[string]any{"source": "plane", "states": states})
		}
		projects, err := imports.PlaneTestConnection(ctx, base, slug, token)
		if err != nil {
			return true, s.ok(w, map[string]any{"ok": false, "source": "plane", "message": err.Error()})
		}
		return true, s.ok(w, map[string]any{"ok": true, "source": "plane", "projects": projects, "message": "Connected to Plane."})
	case "trello":
		apiKey := strFromAny(in.Config["apiKey"])
		token := firstNonEmpty(in.Token, strFromAny(in.Config["apiToken"]))
		if preview {
			boardID := firstNonEmpty(strFromAny(in.Config["boardId"]), strFromAny(in.Config["trelloBoardId"]))
			states, members, err := imports.TrelloPreview(ctx, apiKey, token, boardID)
			if err != nil {
				return true, s.ok(w, map[string]any{"source": "trello", "states": []any{}, "members": []any{}, "message": err.Error()})
			}
			return true, s.ok(w, map[string]any{"source": "trello", "states": states, "members": members})
		}
		boards, err := imports.TrelloTestConnection(ctx, apiKey, token)
		if err != nil {
			return true, s.ok(w, map[string]any{"ok": false, "source": "trello", "message": err.Error()})
		}
		return true, s.ok(w, map[string]any{"ok": true, "source": "trello", "boards": boards, "projects": boards, "message": "Connected to Trello."})
	}
	return false, nil
}

func (s *Server) importProbe(w http.ResponseWriter, r *http.Request, preview bool) error {
	if _, _, _, err := s.project(r, r.PathValue("projectRef")); err != nil {
		return err
	}
	var raw map[string]any
	_ = decodeJSON(r, &raw)
	in := importConnectorInput{Source: strFromAny(raw["source"]), Token: strFromAny(raw["token"]), Config: map[string]any{}}
	if cfg, ok := raw["config"].(map[string]any); ok {
		for k, v := range cfg {
			in.Config[k] = v
		}
	}
	// The upstream client sends connector fields flat; keep them readable as
	// config entries so both body shapes work.
	for k, v := range raw {
		if k == "source" || k == "config" || k == "token" {
			continue
		}
		if _, exists := in.Config[k]; !exists {
			in.Config[k] = v
		}
	}
	in.normalize(r)
	if in.Source == "" {
		// The generic test-connection route is Plane's in the upstream client.
		in.Source = "plane"
	}
	if handled, err := s.importConnectorProbe(w, r, in, preview); handled {
		return err
	}
	token := in.apiToken()
	method, target, headers, body, err := importConnectorTarget(r.Context(), in.Source, in.Config, token)
	if err != nil {
		return err
	}
	var out any
	status, err := s.outboundJSON(r.Context(), method, target, headers, body, &out)
	if err != nil {
		return s.ok(w, map[string]any{"ok": false, "source": in.Source, "message": "Could not reach " + in.Source + ": " + err.Error()})
	}
	if status < 200 || status >= 300 {
		return s.ok(w, map[string]any{"ok": false, "source": in.Source, "status": status,
			"message": "The service rejected the credentials (HTTP " + strconv.Itoa(status) + ")."})
	}
	return s.ok(w, map[string]any{"ok": true, "source": in.Source, "status": status,
		"message": "Connected to " + in.Source + ".", "projects": importProjectsFromResponse(out), "account": out})
}

// importProjectsFromResponse extracts a project list from common provider
// payloads; providers without a project listing simply return nothing.
func importProjectsFromResponse(v any) []any {
	m, ok := v.(map[string]any)
	if !ok {
		return []any{}
	}
	for _, key := range []string{"projects", "data", "results", "teams", "workspaces", "workspace"} {
		if raw, ok := m[key].([]any); ok {
			out := make([]any, 0, len(raw))
			for _, item := range raw {
				if row, ok := item.(map[string]any); ok {
					out = append(out, map[string]any{
						"id":   firstNonEmpty(strFromAny(row["id"]), strFromAny(row["gid"]), strFromAny(row["key"])),
						"name": firstNonEmpty(strFromAny(row["name"]), strFromAny(row["title"]), strFromAny(row["key"])),
					})
				}
			}
			return out
		}
	}
	return []any{}
}

func (s *Server) importPreview(w http.ResponseWriter, r *http.Request) error {
	return s.importProbe(w, r, true)
}

func (s *Server) importTestConnection(w http.ResponseWriter, r *http.Request) error {
	return s.importProbe(w, r, false)
}

func (s *Server) getImportJob(w http.ResponseWriter, r *http.Request) error {
	id, err := importIDFor(r)
	if err != nil {
		return err
	}
	job, err := s.importJobFor(r, id)
	if err != nil {
		return err
	}
	return s.ok(w, s.importJobDTO(r, job))
}

func (s *Server) getImportJobLog(w http.ResponseWriter, r *http.Request) error {
	id, err := importIDFor(r)
	if err != nil {
		return err
	}
	if _, err := s.importJobFor(r, id); err != nil {
		return err
	}
	lines, err := s.Store.ImportJobLogLines(r.Context(), id)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"items": lines, "lines": lines, "importJobId": id})
}

func (s *Server) importJobAction(action string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := importIDFor(r)
		if err != nil {
			return err
		}
		job, err := s.importJobFor(r, id)
		if err != nil {
			return err
		}
		if action == "" {
			action = strings.ToLower(strings.TrimSpace(r.PathValue("action")))
		}
		switch action {
		case "pause":
			if job.Status == "completed" || job.Status == "canceled" {
				return badRequest("This import already finished")
			}
			if err := s.Store.UpdateImportJobState(r.Context(), id, "paused", job.Phase, "", false, false); err != nil {
				return err
			}
			return s.ok(w, map[string]any{"id": id, "status": "paused", "phase": job.Phase})
		case "resume", "retry":
			if job.Status == "completed" || job.Status == "canceled" {
				return badRequest("This import already finished")
			}
			if err := s.Store.ResumeImportJob(r.Context(), id); err != nil {
				return err
			}
			return s.ok(w, map[string]any{"id": id, "status": "pending", "phase": job.Phase})
		case "cancel":
			if err := s.Store.CancelImportJob(r.Context(), id); err != nil {
				return err
			}
			return s.ok(w, map[string]any{"id": id, "status": "canceled", "phase": job.Phase})
		default:
			return badRequest("Unknown import action: %s", action)
		}
	}
}
