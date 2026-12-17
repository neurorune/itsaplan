package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

// webPermissionResources mirrors the upstream permission matrix resources. The
// Go port currently grants the resolved owner/manager matrix; per-role overrides
// are enforced in the individual handlers and can be narrowed here later.
var webPermissionResources = []string{
	"work_items", "initiatives", "global_initiatives", "cycles", "team_cycles",
	"dashboards", "documents", "views", "members_invite", "members_manage",
	"states", "issue_types", "labels", "ai_agents", "agent_schedules",
	"integrations", "agent_skills", "agent_tools", "agent_usage", "custom_fields",
	"issue_templates", "workflow_config", "actions", "webhooks", "repositories",
	"note_boards", "danger_zone", "import_export",
}

func webFullPermissions() map[string]any {
	out := make(map[string]any, len(webPermissionResources))
	for _, key := range webPermissionResources {
		out[key] = map[string]any{"create": true, "edit": true, "read": true, "delete": true}
	}
	return out
}

func webAvailableFeatures() []string {
	return []string{"initiatives", "cycles", "dashboards", "documents", "notes", "subtasks", "checklists", "issueStats"}
}

func webBool(v any) any {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case int:
		return x != 0
	case int64:
		return x != 0
	case string:
		return x == "1" || strings.EqualFold(x, "true")
	case nil:
		return false
	}
	return v
}

func normalizePreferences(p map[string]any) map[string]any {
	if p == nil {
		return map[string]any{}
	}
	for _, key := range []string{
		"showChatByDefault", "issueStatsOpen", "autoWatch", "onboardingSeen",
		"showcaseSeen", "unsentCommentNoticeHidden",
	} {
		if v, ok := p[key]; ok {
			p[key] = webBool(v)
		}
	}
	return p
}

func (s *Server) webWorkPrefs(r *http.Request, userID string) (map[string]any, error) {
	p, err := s.Store.PreferenceMap(r.Context(), userID)
	if err != nil {
		return nil, err
	}
	return normalizePreferences(p), nil
}

func (s *Server) webWorkspaceMap(r *http.Request, ws *store.Workspace, u *store.User) map[string]any {
	all := u != nil && u.Role == "admin"
	if list, err := s.Store.WorkspacesForUser(r.Context(), u.ID, all); err == nil {
		for _, m := range list {
			if id, ok := m["id"].(int); ok && id == ws.ID {
				addWorkspaceWebFields(m, ws)
				return m
			}
		}
	}
	m := map[string]any{
		"id": ws.ID, "name": ws.Name, "slug": ws.Slug, "color": ws.Color,
		"teamCreation": ws.TeamCreation, "maxConcurrentRuns": ws.MaxConcurrentRuns,
		"sharingEnabled": ws.SharingEnabled, "sharingTeamsOnly": ws.SharingTeamsOnly,
		"createdAt": ws.CreatedAt,
	}
	addWorkspaceWebFields(m, ws)
	return m
}

func addWorkspaceWebFields(m map[string]any, ws *store.Workspace) {
	if _, ok := m["previousSlug"]; !ok {
		m["previousSlug"] = nil
	}
	if _, ok := m["image"]; !ok {
		m["image"] = nil
	}
	if _, ok := m["role"]; !ok {
		m["role"] = nil
	}
	if _, ok := m["canCreateTeam"]; !ok {
		m["canCreateTeam"] = true
	}
	if _, ok := m["locked"]; !ok {
		m["locked"] = false
	}
	if _, ok := m["maxConcurrentRunsCap"]; !ok {
		m["maxConcurrentRunsCap"] = 0
	}
	m["sharingAvailable"] = true
	if _, ok := m["sharingEnabled"]; !ok {
		m["sharingEnabled"] = ws.SharingEnabled
	}
	if _, ok := m["sharingTeamsOnly"]; !ok {
		m["sharingTeamsOnly"] = ws.SharingTeamsOnly
	}
	m["deletion"] = "allowed"
	if _, ok := m["managerCount"]; !ok {
		m["managerCount"] = 1
	}
	if _, ok := m["pageCount"]; !ok {
		m["pageCount"] = 0
	}
	if _, ok := m["privatePageCount"]; !ok {
		m["privatePageCount"] = 0
	}
	if _, ok := m["sharingTeams"]; !ok {
		m["sharingTeams"] = []any{}
	}
	if _, ok := m["joinRequestResponders"]; !ok {
		m["joinRequestResponders"] = "owner"
		if ws != nil && ws.JoinRequestResponders != "" {
			m["joinRequestResponders"] = ws.JoinRequestResponders
		}
	}
	if _, ok := m["teamCreation"]; !ok {
		m["teamCreation"] = ws.TeamCreation
	}
}

func (s *Server) webTeamMap(r *http.Request, team *store.Team, u *store.User) map[string]any {
	m, err := s.Store.TeamResponseMap(r.Context(), team.ID, u.ID)
	if err != nil || m == nil {
		m = map[string]any{
			"id": team.ID, "workspaceId": team.WorkspaceID, "name": team.Name,
			"slug": team.Slug, "ref": team.Slug, "mcpEnabled": team.MCPEnabled,
			"createdAt": team.CreatedAt, "role": "owner", "via": "member",
			"source": "invite", "projectCount": 0, "memberCount": 0,
			"ownerCount": 1, "roleCount": 0, "integrationCount": 0,
			"agentCount": 0, "skillCount": 0, "toolCount": 0,
			"pageCount": 0, "privatePageCount": 0, "teamCycles": false,
		}
	}
	m["permissions"] = webFullPermissions()
	// TeamDetail.leads: the people who run the team, owners first. Agents are
	// left out, as upstream does, since their standing grants nothing.
	leads := []map[string]any{}
	if members, err := s.Store.TeamMembers(r.Context(), team.ID); err == nil {
		for _, member := range members {
			if member.User.IsAgent {
				continue
			}
			role := member.MemberRole
			if role == "admin" {
				role = "owner"
			}
			if role != "owner" && role != "manager" {
				continue
			}
			leads = append(leads, map[string]any{
				"userId": member.User.ID, "name": member.User.Name, "email": member.User.Email,
				"image": store.AvatarImage(member.User.ID, member.User.Image), "role": role,
			})
		}
	}
	sort.SliceStable(leads, func(i, j int) bool {
		oi := leads[i]["role"] == "owner"
		oj := leads[j]["role"] == "owner"
		if oi != oj {
			return oi
		}
		return leads[i]["name"].(string) < leads[j]["name"].(string)
	})
	m["leads"] = leads
	return m
}

func (s *Server) webProjectList(r *http.Request, ws *store.Workspace, u *store.User) ([]map[string]any, error) {
	all := u != nil && u.Role == "admin"
	list, err := s.Store.ProjectsForUserFull(r.Context(), ws.ID, u.ID, all)
	if err != nil {
		return nil, err
	}
	for _, m := range list {
		m["availableFeatures"] = webAvailableFeatures()
		if _, ok := m["lastActivityAt"]; !ok {
			m["lastActivityAt"] = nil
		}
	}
	return list, nil
}

func (s *Server) webProjectMap(r *http.Request, ws *store.Workspace, u *store.User, projectID int) (map[string]any, error) {
	list, err := s.webProjectList(r, ws, u)
	if err != nil {
		return nil, err
	}
	for _, m := range list {
		if id, ok := m["id"].(int); ok && id == projectID {
			return m, nil
		}
	}
	return nil, store.ErrNotFound
}

func (s *Server) webAssignees(r *http.Request, projectID int) []map[string]any {
	members, _ := s.Store.ProjectMembersFull(r.Context(), projectID)
	out := []map[string]any{}
	for _, m := range members {
		kind := "member"
		isAgent, _ := m["isAgent"].(bool)
		if isAgent {
			kind = "agent"
		}
		var email, name string
		if v, ok := m["email"].(string); ok {
			email = v
		}
		if v, ok := m["name"].(string); ok {
			name = v
		}
		var userID string
		if v, ok := m["id"].(string); ok {
			userID = v
		} else if v, ok := m["userId"].(string); ok {
			userID = v
		}
		var username any
		if v, ok := m["username"]; ok {
			username = v
		}
		var image any
		if v, ok := m["image"]; ok {
			image = v
		}
		out = append(out, map[string]any{
			"userId": userID, "name": name, "email": email, "username": username,
			"image": image, "kind": kind, "agentKind": nil, "restrictedToUserId": nil,
			"respondsToMention": nil, "canReadWorkItems": true, "canAssign": true,
		})
	}
	return out
}

func (s *Server) webProjectScaffold(w http.ResponseWriter, r *http.Request, p *store.Project, team *store.Team, ws *store.Workspace, u *store.User) error {
	pm, err := s.webProjectMap(r, ws, u, p.ID)
	if err != nil {
		return err
	}
	cols, _ := s.Store.Columns(r.Context(), p.ID)
	types, _ := s.Store.IssueTypes(r.Context(), p.ID)
	labels, _ := s.Store.Labels(r.Context(), p.ID)
	groups, _ := s.Store.LabelGroups(r.Context(), p.ID)
	fields, _ := s.Store.CustomFieldsMaps(r.Context(), p.ID, nil)
	templates, _ := s.Store.IssueTemplatesFull(r.Context(), p.ID)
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
		fields = []map[string]any{}
	}
	if templates == nil {
		templates = []map[string]any{}
	}
	role := "member"
	via := "member"
	if pm["role"] != nil {
		if v, ok := pm["role"].(string); ok && v != "" {
			role = v
		}
	}
	if v, ok := pm["via"].(string); ok && v != "" {
		via = v
	} else if team != nil && s.Store.TeamRole(r.Context(), team.ID, u.ID) != "" {
		via = "team"
	}
	viewer := map[string]any{
		"role": role, "teamRole": s.Store.TeamRole(r.Context(), team.ID, u.ID), "via": via,
	}
	return s.ok(w, map[string]any{
		"project": pm, "columns": cols, "issueTypes": types, "labels": labels,
		"labelGroups": groups, "assignees": s.webAssignees(r, p.ID),
		"customFields": fields, "issueTemplates": templates, "viewer": viewer,
		"permissions": webFullPermissions(), "sharingEnabled": ws.SharingEnabled,
	})
}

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
	var createdDate, dueDate, startDate, archivedAt, shareExpiresAt any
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
	_ = createdDate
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

func (s *Server) webIssueDetail(ctx context.Context, x *store.IssueWithMeta) map[string]any {
	m := webIssueBase(ctx, s, x)
	links, _ := s.Store.IssueLinksRich(ctx, x.ID)
	if links == nil {
		links = []map[string]any{}
	}
	// The detail page reads IssueLink {id, kind, direction, issue}; the board
	// keeps the flatter {id, relation, issueId} ref shape.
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
		if r := s.Store.IssueRefMap(ctx, id); r != nil {
			ancestors = append(ancestors, r)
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
	pm, err := s.projectDTOFor(r, p, team, ws, u)
	if err != nil {
		return nil, err
	}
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
	fields := []map[string]any{}
	if extended {
		labels, _ = s.Store.Labels(r.Context(), p.ID)
		groups, _ = s.Store.LabelGroups(r.Context(), p.ID)
		fields, _ = s.Store.CustomFieldsMaps(r.Context(), p.ID, nil)
		assignees = publicAssignees(s.webAssignees(r, p.ID))
		if labels == nil {
			labels = []store.Label{}
		}
		if groups == nil {
			groups = []store.LabelGroup{}
		}
		if fields == nil {
			fields = []map[string]any{}
		}
	}
	return map[string]any{
		"project": pm, "columns": cols, "issueTypes": types, "labels": labels,
		"labelGroups": groups, "assignees": assignees, "customFields": fields,
	}, nil
}

func webPage(items any, total, page, pageSize int) map[string]any {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 50
	}
	return map[string]any{"items": items, "total": total, "page": page, "pageSize": pageSize}
}

func (s *Server) projectDTOFor(r *http.Request, p *store.Project, team *store.Team, ws *store.Workspace, u *store.User) (map[string]any, error) {
	if m, err := s.webProjectMap(r, ws, u, p.ID); err == nil {
		return m, nil
	}
	teamRef := team.Slug
	if teamRef == "" {
		teamRef = fmt.Sprint(team.ID)
	}
	m := map[string]any{
		"id": p.ID, "teamId": p.TeamID, "teamName": team.Name, "teamImage": nil,
		"teamRef": teamRef, "workspaceSlug": ws.Slug, "key": p.Key,
		"ref": teamRef + "." + p.Key, "name": p.Name, "description": p.Description,
		"icon": p.Icon, "color": p.Color, "mcpEnabled": p.MCPEnabled,
		"teamMcpEnabled": team.MCPEnabled, "teamCycles": false,
		"initiativesEnabled": p.InitiativesEnabled, "dashboardsEnabled": p.DashboardsEnabled,
		"documentsEnabled": p.DocumentsEnabled, "notesEnabled": p.NotesEnabled,
		"cyclesEnabled": p.CyclesEnabled, "subtasksEnabled": p.SubtasksEnabled,
		"checklistsEnabled": p.ChecklistsEnabled, "issueStatsEnabled": p.IssueStatsEnabled,
		"availableFeatures":     webAvailableFeatures(),
		"pointsEstimateEnabled": p.PointsEstimateEnabled, "timeEstimateEnabled": p.TimeEstimateEnabled,
		"timeLoggingEnabled": p.TimeLoggingEnabled, "requireClosedChecklists": p.RequireClosedChecklists,
		"archivedAt": p.ArchivedAt, "createdAt": p.CreatedAt, "role": "owner", "via": "member",
	}
	return m, nil
}

func (s *Server) currentWebUser(r *http.Request) (*store.User, error) { return s.requireUser(r) }

func (s *Server) webTimeOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return *t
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
