package api

import (
	"net/http"
	"strings"

	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerProjects(mux *http.ServeMux) {
	mux.HandleFunc("GET /projects", s.h(s.listProjects))
	mux.HandleFunc("GET /projects/{projectRef}", s.h(s.getProject))
	mux.HandleFunc("PATCH /projects/{projectRef}", s.h(s.updateProject))
	mux.HandleFunc("DELETE /projects/{projectRef}", s.h(s.deleteProject))
	mux.HandleFunc("POST /projects/{projectRef}/favorite", s.h(s.favoriteProject))
	mux.HandleFunc("GET /projects/{projectRef}/members", s.h(s.listProjectMembers))
	mux.HandleFunc("PUT /projects/{projectRef}/members", s.h(s.upsertProjectMember))
	mux.HandleFunc("DELETE /projects/{projectRef}/members/{userId}", s.h(s.removeProjectMember))

	mux.HandleFunc("GET /projects/{projectRef}/columns", s.h(s.listColumns))
	mux.HandleFunc("POST /projects/{projectRef}/columns", s.h(s.createColumn))
	mux.HandleFunc("PATCH /projects/{projectRef}/columns/{columnId}", s.h(s.updateColumn))
	mux.HandleFunc("DELETE /projects/{projectRef}/columns/{columnId}", s.h(s.deleteColumn))
	mux.HandleFunc("POST /projects/{projectRef}/columns/reorder", s.h(s.reorderColumns))

	mux.HandleFunc("GET /projects/{projectRef}/issue-types", s.h(s.listIssueTypes))
	mux.HandleFunc("GET /projects/{projectRef}/issue-types/{typeId}", s.h(s.getIssueType))
	mux.HandleFunc("POST /projects/{projectRef}/issue-types", s.h(s.createIssueType))
	mux.HandleFunc("PATCH /projects/{projectRef}/issue-types/{typeId}", s.h(s.updateIssueType))
	mux.HandleFunc("DELETE /projects/{projectRef}/issue-types/{typeId}", s.h(s.deleteIssueType))

	mux.HandleFunc("GET /projects/{projectRef}/labels", s.h(s.listLabels))
	mux.HandleFunc("GET /projects/{projectRef}/labels/{labelId}", s.h(s.getLabel))
	mux.HandleFunc("POST /projects/{projectRef}/labels", s.h(s.createLabel))
	mux.HandleFunc("PATCH /projects/{projectRef}/labels/{labelId}", s.h(s.updateLabel))
	mux.HandleFunc("DELETE /projects/{projectRef}/labels/{labelId}", s.h(s.deleteLabel))
	mux.HandleFunc("GET /projects/{projectRef}/label-groups", s.h(s.listLabelGroups))
	mux.HandleFunc("POST /projects/{projectRef}/label-groups", s.h(s.createLabelGroup))
	mux.HandleFunc("PATCH /projects/{projectRef}/label-groups/{groupId}", s.h(s.updateLabelGroup))
	mux.HandleFunc("DELETE /projects/{projectRef}/label-groups/{groupId}", s.h(s.deleteLabelGroup))

	mux.HandleFunc("GET /projects/{projectRef}/stats", s.h(s.projectStats))
	mux.HandleFunc("GET /projects/{projectRef}/throughput", s.h(s.projectThroughput))
	mux.HandleFunc("GET /projects/{projectRef}/burnup", s.h(s.projectBurnup))
	mux.HandleFunc("GET /projects/{projectRef}/heatmap", s.h(s.projectHeatmap))
	mux.HandleFunc("GET /projects/{projectRef}/activity", s.h(s.projectActivity))
	mux.HandleFunc("GET /projects/{projectRef}/workload", s.h(s.projectWorkload))
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, err := s.webProjectList(r, ws, u)
	if err != nil {
		return err
	}
	return s.ok(w, projects)
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) error {
	p, team, ws, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	return s.webProjectScaffold(w, r, p, team, ws, u)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can change these settings")
	}
	var in struct {
		Name                  *string `json:"name"`
		Key                   *string `json:"key"`
		Description           *string `json:"description"`
		Icon                  *string `json:"icon"`
		Color                 *string `json:"color"`
		InitiativesEnabled    *bool   `json:"initiativesEnabled"`
		DashboardsEnabled     *bool   `json:"dashboardsEnabled"`
		DocumentsEnabled      *bool   `json:"documentsEnabled"`
		NotesEnabled          *bool   `json:"notesEnabled"`
		CyclesEnabled         *bool   `json:"cyclesEnabled"`
		SubtasksEnabled       *bool   `json:"subtasksEnabled"`
		ChecklistsEnabled     *bool   `json:"checklistsEnabled"`
		IssueStatsEnabled     *bool   `json:"issueStatsEnabled"`
		PointsEstimateEnabled *bool   `json:"pointsEstimateEnabled"`
		TimeEstimateEnabled   *bool   `json:"timeEstimateEnabled"`
		MCPEnabled            *bool   `json:"mcpEnabled"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		p.Name = strings.TrimSpace(*in.Name)
	}
	if in.Key != nil && strings.TrimSpace(*in.Key) != "" {
		p.Key = strings.ToUpper(strings.TrimSpace(*in.Key))
	}
	if in.Description != nil {
		p.Description = *in.Description
	}
	if in.Icon != nil {
		p.Icon = in.Icon
	}
	if in.Color != nil {
		p.Color = *in.Color
	}
	setBool := func(dst *bool, src *bool) {
		if src != nil {
			*dst = *src
		}
	}
	setBool(&p.InitiativesEnabled, in.InitiativesEnabled)
	setBool(&p.DashboardsEnabled, in.DashboardsEnabled)
	setBool(&p.DocumentsEnabled, in.DocumentsEnabled)
	setBool(&p.NotesEnabled, in.NotesEnabled)
	setBool(&p.CyclesEnabled, in.CyclesEnabled)
	setBool(&p.SubtasksEnabled, in.SubtasksEnabled)
	setBool(&p.ChecklistsEnabled, in.ChecklistsEnabled)
	setBool(&p.IssueStatsEnabled, in.IssueStatsEnabled)
	setBool(&p.PointsEstimateEnabled, in.PointsEstimateEnabled)
	setBool(&p.TimeEstimateEnabled, in.TimeEstimateEnabled)
	setBool(&p.MCPEnabled, in.MCPEnabled)
	if err := s.Store.UpdateProject(r.Context(), p); err != nil {
		return err
	}
	_, team, ws, _ := s.project(r, r.PathValue("projectRef"))
	if team != nil && ws != nil && u != nil {
		if m, merr := s.projectDTOFor(r, p, team, ws, u); merr == nil {
			return s.ok(w, m)
		}
	}
	return s.ok(w, p)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can delete a project")
	}
	if err := s.Store.DeleteProject(r.Context(), p.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) favoriteProject(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if err := s.Store.ToggleProjectFavorite(r.Context(), p.ID, u.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) listProjectMembers(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	rows, err := s.Store.ProjectMembersFull(r.Context(), p.ID)
	if err != nil {
		return err
	}
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	kind := r.URL.Query().Get("kind")
	items := []map[string]any{}
	owners := 0
	for _, m := range rows {
		role, _ := m["role"].(string)
		if role == "admin" {
			role = "owner"
			m["role"] = role
		}
		if role == "owner" {
			owners++
		}
		if kind == "agent" {
			if isAgent, _ := m["isAgent"].(bool); !isAgent {
				continue
			}
		} else if kind == "human" {
			if isAgent, _ := m["isAgent"].(bool); isAgent {
				continue
			}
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
		items = append(items, m)
	}
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 50)
	total := len(items)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	out := webPage(items[start:end], total, page, pageSize)
	out["ownerCount"] = owners
	return s.ok(w, out)
}

func (s *Server) upsertProjectMember(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can change members")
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
			return notFound("No account with that email")
		}
		target = tu.ID
	}
	if target == "" {
		return badRequest("Choose a person")
	}
	if in.Role == "" {
		in.Role = "member"
	}
	if err := s.Store.UpsertProjectMember(r.Context(), p.ID, target, in.Role); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) removeProjectMember(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can change members")
	}
	if err := s.Store.RemoveProjectMember(r.Context(), p.ID, r.PathValue("userId")); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- columns ----------------

func (s *Server) listColumns(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	cols, err := s.Store.Columns(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, cols)
}

func (s *Server) createColumn(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can edit the workflow")
	}
	var in store.ProjectColumn
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Column name is required")
	}
	in.ProjectID = p.ID
	if in.StateType == "" {
		in.StateType = "unstarted"
	}
	if err := s.Store.CreateColumn(r.Context(), &in); err != nil {
		return err
	}
	return s.created(w, in)
}

func (s *Server) updateColumn(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can edit the workflow")
	}
	id, err := pathInt(r, "columnId")
	if err != nil {
		return err
	}
	c, err := s.Store.ColumnByID(r.Context(), id)
	if err != nil || c.ProjectID != p.ID {
		return notFound("Column not found")
	}
	var in store.ProjectColumn
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) != "" {
		c.Name = strings.TrimSpace(in.Name)
	}
	if in.StateType != "" {
		c.StateType = in.StateType
	}
	if in.Color != "" {
		c.Color = in.Color
	}
	if in.WIPLimit != nil {
		c.WIPLimit = in.WIPLimit
	}
	if in.Position != 0 {
		c.Position = in.Position
	}
	if err := s.Store.UpdateColumn(r.Context(), c); err != nil {
		return err
	}
	return s.ok(w, c)
}

func (s *Server) deleteColumn(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can edit the workflow")
	}
	id, err := pathInt(r, "columnId")
	if err != nil {
		return err
	}
	c, err := s.Store.ColumnByID(r.Context(), id)
	if err != nil || c.ProjectID != p.ID {
		return notFound("Column not found")
	}
	fallback := queryInt(r, "fallbackColumnId", 0)
	if fallback == 0 {
		cols, _ := s.Store.Columns(r.Context(), p.ID)
		for _, col := range cols {
			if col.ID != c.ID {
				fallback = col.ID
				break
			}
		}
	}
	if fallback == 0 {
		return badRequest("A project needs at least one state")
	}
	if err := s.Store.DeleteColumn(r.Context(), c.ID, fallback); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) reorderColumns(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can edit the workflow")
	}
	var in struct {
		OrderedIDs []int `json:"orderedIds"`
		IDs        []int `json:"ids"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	ids := in.OrderedIDs
	if len(ids) == 0 {
		ids = in.IDs
	}
	for i, id := range ids {
		c, err := s.Store.ColumnByID(r.Context(), id)
		if err != nil || c.ProjectID != p.ID {
			continue
		}
		c.Position = i + 1
		if err := s.Store.UpdateColumn(r.Context(), c); err != nil {
			return err
		}
	}
	cols, _ := s.Store.Columns(r.Context(), p.ID)
	return s.ok(w, cols)
}

// ---------------- issue types ----------------

func (s *Server) listIssueTypes(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	types, err := s.Store.IssueTypes(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, types)
}

func (s *Server) getIssueType(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "typeId")
	if err != nil {
		return err
	}
	types, _ := s.Store.IssueTypes(r.Context(), p.ID)
	for _, t := range types {
		if t.ID == id {
			return s.ok(w, t)
		}
	}
	return notFound("Type not found")
}

func (s *Server) createIssueType(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in store.IssueType
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Type name is required")
	}
	in.ProjectID = p.ID
	if in.Icon == "" {
		in.Icon = "circle"
	}
	if in.Color == "" {
		in.Color = "#9aa0aa"
	}
	if err := s.Store.CreateIssueType(r.Context(), &in); err != nil {
		return err
	}
	return s.created(w, in)
}

func (s *Server) updateIssueType(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "typeId")
	if err != nil {
		return err
	}
	types, _ := s.Store.IssueTypes(r.Context(), p.ID)
	var found *store.IssueType
	for i := range types {
		if types[i].ID == id {
			found = &types[i]
		}
	}
	if found == nil {
		return notFound("Type not found")
	}
	var in store.IssueType
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) != "" {
		found.Name = strings.TrimSpace(in.Name)
	}
	if in.Icon != "" {
		found.Icon = in.Icon
	}
	if in.Color != "" {
		found.Color = in.Color
	}
	if err := s.Store.UpdateIssueType(r.Context(), found); err != nil {
		return err
	}
	return s.ok(w, found)
}

func (s *Server) deleteIssueType(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "typeId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteIssueType(r.Context(), p.ID, id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- labels ----------------

func (s *Server) listLabels(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	labels, _ := s.Store.Labels(r.Context(), p.ID)
	groups, _ := s.Store.LabelGroups(r.Context(), p.ID)
	return s.ok(w, map[string]any{"labels": labels, "groups": groups})
}

func (s *Server) getLabel(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "labelId")
	if err != nil {
		return err
	}
	labels, _ := s.Store.Labels(r.Context(), p.ID)
	for _, l := range labels {
		if l.ID == id {
			return s.ok(w, l)
		}
	}
	return notFound("Label not found")
}

func (s *Server) createLabel(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in store.Label
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Label name is required")
	}
	in.ProjectID = p.ID
	if in.Color == "" {
		in.Color = "#7c5cff"
	}
	if err := s.Store.CreateLabel(r.Context(), &in); err != nil {
		return err
	}
	return s.created(w, in)
}

func (s *Server) updateLabel(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "labelId")
	if err != nil {
		return err
	}
	labels, _ := s.Store.Labels(r.Context(), p.ID)
	var found *store.Label
	for i := range labels {
		if labels[i].ID == id {
			found = &labels[i]
		}
	}
	if found == nil {
		return notFound("Label not found")
	}
	var in store.Label
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) != "" {
		found.Name = strings.TrimSpace(in.Name)
	}
	if in.Color != "" {
		found.Color = in.Color
	}
	if in.GroupID != nil {
		found.GroupID = in.GroupID
	}
	if err := s.Store.UpdateLabel(r.Context(), found); err != nil {
		return err
	}
	return s.ok(w, found)
}

func (s *Server) deleteLabel(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "labelId")
	if err != nil {
		return err
	}
	labels, _ := s.Store.Labels(r.Context(), p.ID)
	for _, l := range labels {
		if l.ID == id {
			return s.ok(w, map[string]any{"ok": s.Store.DeleteLabel(r.Context(), id) == nil})
		}
	}
	return notFound("Label not found")
}

func (s *Server) listLabelGroups(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	groups, err := s.Store.LabelGroups(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, groups)
}

func (s *Server) createLabelGroup(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in store.LabelGroup
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Group name is required")
	}
	in.ProjectID = p.ID
	if err := s.Store.CreateLabelGroup(r.Context(), &in); err != nil {
		return err
	}
	return s.created(w, in)
}

func (s *Server) updateLabelGroup(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "groupId")
	if err != nil {
		return err
	}
	groups, _ := s.Store.LabelGroups(r.Context(), p.ID)
	var found *store.LabelGroup
	for i := range groups {
		if groups[i].ID == id {
			found = &groups[i]
		}
	}
	if found == nil {
		return notFound("Group not found")
	}
	var in store.LabelGroup
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) != "" {
		found.Name = strings.TrimSpace(in.Name)
	}
	if err := s.Store.UpdateLabelGroup(r.Context(), found); err != nil {
		return err
	}
	return s.ok(w, found)
}

func (s *Server) deleteLabelGroup(w http.ResponseWriter, r *http.Request) error {
	_, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "groupId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteLabelGroup(r.Context(), id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- analytics ----------------

func (s *Server) projectStats(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	st, err := s.Store.Stats(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, st)
}

func (s *Server) projectThroughput(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	data, err := s.Store.Throughput(r.Context(), p.ID, queryInt(r, "days", 30))
	if err != nil {
		return err
	}
	return s.ok(w, data)
}

func (s *Server) projectBurnup(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	data, err := s.Store.Burnup(r.Context(), p.ID, queryInt(r, "days", 30))
	if err != nil {
		return err
	}
	return s.ok(w, data)
}

func (s *Server) projectHeatmap(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	data, err := s.Store.ActivityHeatmap(r.Context(), p.ID, queryInt(r, "days", 180))
	if err != nil {
		return err
	}
	return s.ok(w, data)
}

func (s *Server) projectActivity(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	feed, err := s.Store.RecentActivity(r.Context(), p.ID, queryInt(r, "limit", 40))
	if err != nil {
		return err
	}
	return s.ok(w, feed)
}

func (s *Server) projectWorkload(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	data, err := s.Store.AssigneeLoad(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, data)
}

// ensure security import is used
var _ = security.Slug
