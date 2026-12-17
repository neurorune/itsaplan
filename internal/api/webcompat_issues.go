package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

// The upstream web DTOs for projects and issues. The SQLite build keeps these
// in webcompat.go; this is the PostgreSQL port of the same shapes.

func webAvailableFeatures() []string {
	return []string{"initiatives", "cycles", "dashboards", "documents", "notes", "subtasks", "checklists", "issueStats"}
}

func webCycleStatus(start, end time.Time, completedAt *time.Time) string {
	if completedAt != nil {
		return "completed"
	}
	now := time.Now()
	if now.Before(start) {
		return "upcoming"
	}
	if now.After(end) {
		return "completed"
	}
	return "active"
}

// webProjectMap builds the Project DTO the web app reads.
func (s *Server) webProjectMap(r *http.Request, p *store.Project, team *store.Team, ws *store.Workspace, u *store.User) map[string]any {
	teamRef := team.Slug
	if teamRef == "" {
		teamRef = strconv.Itoa(team.ID)
	}
	role := "member"
	via := "member"
	if members, err := s.Store.ProjectMembersFull(r.Context(), p.ID); err == nil {
		found := false
		for _, m := range members {
			if id, _ := m["userId"].(string); id == u.ID {
				if v, ok := m["role"].(string); ok && v != "" {
					role = v
				}
				found = true
			}
		}
		if !found {
			if s.Store.TeamRole(r.Context(), team.ID, u.ID) != "" {
				via = "team"
			} else if s.Store.WorkspaceStanding(r.Context(), ws.ID, u.ID) != "" {
				via = "workspace"
			}
		}
	}
	if s.canManageProject(r, u, p) {
		role = "owner"
	}
	m := map[string]any{
		"id": p.ID, "teamId": p.TeamID, "teamName": team.Name, "teamImage": nil,
		"teamRef": teamRef, "workspaceSlug": ws.Slug, "key": p.Key, "ref": teamRef + "." + p.Key,
		"name": p.Name, "description": p.Description, "mcpEnabled": p.MCPEnabled,
		"teamMcpEnabled": team.MCPEnabled, "teamCycles": false,
		"initiativesEnabled": p.InitiativesEnabled, "dashboardsEnabled": p.DashboardsEnabled,
		"documentsEnabled": p.DocumentsEnabled, "notesEnabled": p.NotesEnabled,
		"cyclesEnabled": p.CyclesEnabled, "subtasksEnabled": p.SubtasksEnabled,
		"checklistsEnabled": p.ChecklistsEnabled, "issueStatsEnabled": p.IssueStatsEnabled,
		"availableFeatures":     webAvailableFeatures(),
		"pointsEstimateEnabled": p.PointsEstimateEnabled, "timeEstimateEnabled": p.TimeEstimateEnabled,
		"timeLoggingEnabled": p.TimeLoggingEnabled, "requireClosedChecklists": p.RequireClosedChecklists,
		"archivedAt": p.ArchivedAt, "createdAt": p.CreatedAt, "role": role, "via": via,
	}
	return m
}

// webAssignees is the Assignee[] list of a project's members and agents.
func (s *Server) webAssignees(r *http.Request, projectID int) []map[string]any {
	members, _ := s.Store.ProjectMembersFull(r.Context(), projectID)
	out := []map[string]any{}
	for _, m := range members {
		kind := "member"
		if isAgent, _ := m["isAgent"].(bool); isAgent {
			kind = "agent"
		}
		out = append(out, map[string]any{
			"userId": m["userId"], "name": m["name"], "email": m["email"], "username": m["username"],
			"image": m["image"], "kind": kind, "agentKind": nil, "restrictedToUserId": nil,
			"respondsToMention": nil, "canReadWorkItems": true, "canAssign": true,
		})
	}
	return out
}

// webProjectScaffold is the upstream ProjectScaffold payload.
func (s *Server) webProjectScaffold(r *http.Request, p *store.Project, team *store.Team, ws *store.Workspace, u *store.User) (map[string]any, error) {
	project := s.webProjectMap(r, p, team, ws, u)
	cols, _ := s.Store.Columns(r.Context(), p.ID)
	types, _ := s.Store.IssueTypes(r.Context(), p.ID)
	labels, _ := s.Store.Labels(r.Context(), p.ID)
	groups, _ := s.Store.LabelGroups(r.Context(), p.ID)
	fields, _ := s.Store.CustomFields(r.Context(), p.ID)
	templates, _ := s.Store.IssueTemplates(r.Context(), p.ID)
	if cols == nil {
		cols = []store.ProjectColumn{}
	}
	if types == nil {
		types = []store.IssueType{}
	}
	if labels == nil {
		labels = []store.Label{}
	}
	if groups == nil {
		groups = []store.LabelGroup{}
	}
	if fields == nil {
		fields = []store.CustomField{}
	}
	if templates == nil {
		templates = []store.IssueTemplate{}
	}
	var teamRole any
	if tr := s.Store.TeamRole(r.Context(), team.ID, u.ID); tr != "" {
		teamRole = tr
	}
	viewer := map[string]any{
		"role": project["role"], "teamRole": teamRole, "via": project["via"],
	}
	return map[string]any{
		"project": project, "columns": cols, "issueTypes": types, "labels": labels,
		"labelGroups": groups, "assignees": s.webAssignees(r, p.ID),
		"customFields": fields, "issueTemplates": templates, "viewer": viewer,
		"permissions": webFullPermissions(), "sharingEnabled": ws.SharingEnabled,
	}, nil
}

// webIssueBase is the upstream Issue DTO for one issue row.
func webIssueBase(ctx context.Context, s *Server, x *store.IssueWithMeta) map[string]any {
	labelIDs := x.LabelIDs
	if labelIDs == nil {
		labelIDs = []int{}
	}
	fields, _ := s.Store.IssueFieldsFull(ctx, x.ID)
	if fields == nil {
		fields = []map[string]any{}
	}
	var initiative any
	if x.InitiativeID != nil {
		if in, err := s.Store.InitiativeByID(ctx, *x.InitiativeID); err == nil && in != nil {
			initiative = map[string]any{"id": in.ID, "title": in.Title, "status": in.Status}
		}
	}
	var cycle any
	if x.CycleID != nil {
		if c, err := s.Store.CycleByID(ctx, *x.CycleID); err == nil && c != nil {
			cycle = map[string]any{"id": c.ID, "name": c.Name, "status": webCycleStatus(c.StartDate, c.EndDate, c.CompletedAt)}
		}
	}
	var startDate, dueDate, archivedAt, shareExpiresAt any
	if x.StartDate != nil {
		startDate = *x.StartDate
	}
	if x.DueDate != nil {
		dueDate = *x.DueDate
	}
	if x.ArchivedAt != nil {
		archivedAt = *x.ArchivedAt
	}
	if x.ShareExpiresAt != nil {
		shareExpiresAt = *x.ShareExpiresAt
	}
	column := map[string]any{}
	if c, err := s.Store.ColumnByID(ctx, x.ColumnID); err == nil {
		column = map[string]any{"id": c.ID, "name": c.Name, "stateType": c.StateType, "color": c.Color}
	}
	return map[string]any{
		"id": x.ID, "projectId": x.ProjectID, "sequenceNumber": x.SequenceNumber,
		"identifier": x.Key, "typeId": x.TypeID, "initiative": initiative, "cycle": cycle,
		"assigneeUserId": x.AssigneeUserID, "delegateUserId": x.DelegateUserID,
		"createdByUserId": x.CreatedByUserID, "columnId": x.ColumnID, "column": column, "parentId": x.ParentID,
		"title": x.Title, "description": x.Description, "priority": x.Priority,
		"estimatePoints": x.EstimatePoints, "estimateMinutes": x.EstimateMinutes,
		"loggedMinutes": s.Store.IssueLoggedMinutes(ctx, x.ID),
		"startDate":     startDate, "dueDate": dueDate, "position": x.Position,
		"createdAt": x.CreatedAt, "updatedAt": x.UpdatedAt, "archivedAt": archivedAt,
		"statusSince": s.Store.IssueStatusSince(ctx, x.ID),
		"shareToken":  x.ShareToken, "shareExtended": x.ShareExtended,
		"shareExpiresAt": shareExpiresAt, "labelIds": labelIDs,
		"fieldValues": fields, "source": nil,
	}
}

// webIssueDetail is the upstream IssueWithWatchers payload.
func (s *Server) webIssueDetail(ctx context.Context, x *store.IssueWithMeta) map[string]any {
	m := webIssueBase(ctx, s, x)
	links, _ := s.Store.IssueLinksRich(ctx, x.ID)
	if links == nil {
		links = []map[string]any{}
	}
	detailLinks := make([]map[string]any, 0, len(links))
	for _, l := range links {
		detailLinks = append(detailLinks, map[string]any{
			"id": l["id"], "kind": l["kind"], "direction": l["direction"], "issue": l["issue"],
		})
	}
	var parent any
	if x.ParentID != nil {
		parent = s.Store.IssueRefMap(ctx, *x.ParentID)
	}
	subtasks := []map[string]any{}
	if children, err := s.Store.Subtasks(ctx, x.ID); err == nil {
		for i := range children {
			subtasks = append(subtasks, s.Store.IssueRefMap(ctx, children[i].ID))
		}
	}
	ancestors := []map[string]any{}
	for _, id := range s.Store.IssueAncestors(ctx, x.ID) {
		if ref := s.Store.IssueRefMap(ctx, id); ref != nil {
			ancestors = append(ancestors, ref)
		}
	}
	watchers, _ := s.Store.WatchersMap(ctx, x.ID)
	if watchers == nil {
		watchers = []map[string]any{}
	}
	checklists, _ := s.Store.Checklists(ctx, x.ID)
	if checklists == nil {
		checklists = []store.Checklist{}
	}
	m["links"] = detailLinks
	m["parent"] = parent
	m["subtasks"] = subtasks
	m["ancestors"] = ancestors
	m["watchers"] = watchers
	m["checklists"] = checklists
	m["development"] = []any{}
	m["repositoryIssue"] = nil
	m["fields"] = m["fieldValues"]
	return m
}

// publicShareUser picks an account used only to resolve the project DTO for a
// public share (the page itself has no session). A team owner sees the project,
// so the map carries every field the public page reads; the viewer-specific
// fields are dropped from the bundle afterwards.
func (s *Server) publicShareUser(r *http.Request, teamID int, fallback string) *store.User {
	if members, err := s.Store.TeamMembers(r.Context(), teamID); err == nil {
		for i := range members {
			if !members[i].User.IsAgent && members[i].MemberRole == "owner" {
				return &members[i].User
			}
		}
		for i := range members {
			if !members[i].User.IsAgent {
				return &members[i].User
			}
		}
	}
	if u, err := s.Store.UserByID(r.Context(), fallback); err == nil {
		return u
	}
	return &store.User{ID: fallback, Role: "admin"}
}

// publicAssignees reduces Assignee[] to the fields a public share exposes: no
// email, handle or ability flags.
func publicAssignees(in []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, a := range in {
		out = append(out, map[string]any{
			"userId": a["userId"], "name": a["name"], "image": a["image"],
			"kind": a["kind"], "agentKind": a["agentKind"],
			"restrictedToUserId": a["restrictedToUserId"],
			"respondsToMention":  a["respondsToMention"],
		})
	}
	return out
}

// publicFeed is the read-only activity feed: Go's Activity plus the fields the
// web FeedItem reads and the public page never fills (reactions name members).
func publicFeed(acts []store.Activity) []map[string]any {
	out := make([]map[string]any, 0, len(acts))
	for _, a := range acts {
		payload := a.Payload
		if payload == nil {
			payload = map[string]any{}
		}
		out = append(out, map[string]any{
			"id": a.ID, "issueId": a.IssueID, "kind": a.Kind, "replyToId": a.ReplyToID,
			"actorUserId": a.ActorUserID, "actorName": a.ActorName, "actorSource": a.ActorSource,
			"body": a.Body, "action": a.Action, "payload": payload,
			"createdAt": a.CreatedAt, "editedAt": a.EditedAt,
			"reactions": []any{}, "repositoryComment": nil,
		})
	}
	return out
}

// publicShareScaffold is the ShareScaffold of a public link: the project map
// without the caller's viewer/permissions, member emails or handles, and only
// the collections the link exposes. A non-extended link carries just the
// columns and issue types its reduced issues can name.
func (s *Server) publicShareScaffold(r *http.Request, p *store.Project, team *store.Team, ws *store.Workspace, u *store.User, extended bool) (map[string]any, error) {
	pm := s.webProjectMap(r, p, team, ws, u)
	delete(pm, "teamId")
	delete(pm, "teamName")
	delete(pm, "role")
	delete(pm, "via")

	cols, _ := s.Store.Columns(r.Context(), p.ID)
	types, _ := s.Store.IssueTypes(r.Context(), p.ID)
	if cols == nil {
		cols = []store.ProjectColumn{}
	}
	if types == nil {
		types = []store.IssueType{}
	}
	labels := []store.Label{}
	groups := []store.LabelGroup{}
	assignees := []map[string]any{}
	fields := []store.CustomField{}
	if extended {
		labels, _ = s.Store.Labels(r.Context(), p.ID)
		groups, _ = s.Store.LabelGroups(r.Context(), p.ID)
		fields, _ = s.Store.CustomFields(r.Context(), p.ID)
		assignees = publicAssignees(s.webAssignees(r, p.ID))
		if labels == nil {
			labels = []store.Label{}
		}
		if groups == nil {
			groups = []store.LabelGroup{}
		}
		if fields == nil {
			fields = []store.CustomField{}
		}
	}
	return map[string]any{
		"project": pm, "columns": cols, "issueTypes": types, "labels": labels,
		"labelGroups": groups, "assignees": assignees, "customFields": fields,
	}, nil
}
