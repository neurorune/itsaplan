package store

import (
	"context"
	"fmt"
	"time"
)

// TeamMembersPage lists team members in the shape the web UI reads, with
// filters and paging. An agent's bot user is reported with the 'agent' rank.
func (s *Store) TeamMembersPage(ctx context.Context, teamID int, search, kind string, limit, offset int) ([]map[string]any, int, error) {
	from := ` FROM team_member m JOIN "user" u ON u.id=m.user_id
		LEFT JOIN ai_agent a ON a.user_id=u.id WHERE m.team_id=$1`
	args := []any{teamID}
	idx := 2
	if search != "" {
		from += fmt.Sprintf(` AND (u.name ILIKE '%%'||$%d||'%%' OR u.email ILIKE '%%'||$%d||'%%' OR COALESCE(u.username,'') ILIKE '%%'||$%d||'%%' OR COALESCE(a.username,'') ILIKE '%%'||$%d||'%%')`, idx, idx, idx, idx)
		args = append(args, search)
		idx++
	}
	if kind == "agent" {
		from += ` AND u.is_agent=true`
	} else if kind == "human" || kind == "member" {
		from += ` AND u.is_agent=false`
	}
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT u.id,u.name,u.email,u.image,COALESCE(a.username,u.username),u.is_agent,COALESCE(m.role,'member'),COALESCE(m.source,'direct'),
		0,m.created_at,a.id` + from + fmt.Sprintf(` ORDER BY u.name LIMIT $%d OFFSET $%d`, idx, idx+1)
	args = append(args, limit, offset)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, email, role string
		var image, username *string
		var isAgent bool
		var source string
		var roleID int
		var created time.Time
		var agentID *int
		if err := rows.Scan(&id, &name, &email, &image, &username, &isAgent, &role, &source,
			&roleID, &created, &agentID); err != nil {
			return nil, 0, err
		}
		if role == "admin" {
			role = "owner"
		}
		if isAgent {
			role = "agent"
		}
		if source == "direct" {
			source = "invite"
		}
		var rid any
		if roleID > 0 {
			rid = roleID
		}
		out = append(out, map[string]any{
			"userId": id, "id": id, "name": name, "email": email, "image": AvatarImage(id, image),
			"username": username, "isAgent": isAgent, "role": role, "source": source,
			"agentId": agentID, "roleId": rid, "joinedAt": created, "createdAt": created,
		})
	}
	return out, total, rows.Err()
}

// ProjectMembersFull lists project members with the fields of the web's
// MemberRow and TeamProjectMember DTOs.
func (s *Store) ProjectMembersFull(ctx context.Context, projectID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT u.id,u.name,u.email,u.username,u.image,u.is_agent,m.role,COALESCE(m.role_id,0),
		m.description,COALESCE(m.source,'direct'),m.created_at,COALESCE(up.timezone,'UTC'),
		COALESCE(tr.name,'')
		FROM project_member m JOIN "user" u ON u.id=m.user_id
		LEFT JOIN user_preference up ON up.user_id=u.id
		LEFT JOIN team_role tr ON tr.id=m.role_id
		WHERE m.project_id=$1 ORDER BY CASE WHEN m.role IN ('owner','admin') THEN 0 ELSE 1 END, m.created_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, email, role, description, source, timezone, roleName string
		var username, image *string
		var isAgent bool
		var roleID int
		var created time.Time
		if err := rows.Scan(&id, &name, &email, &username, &image, &isAgent, &role, &roleID,
			&description, &source, &created, &timezone, &roleName); err != nil {
			return nil, err
		}
		if role == "admin" {
			role = "owner"
		}
		if source == "direct" {
			source = "invite"
		}
		var rid any
		if roleID > 0 {
			rid = roleID
		}
		var rname any
		if roleName != "" {
			rname = roleName
		}
		out = append(out, map[string]any{
			"userId": id, "id": id, "name": name, "email": email, "username": username,
			"image": AvatarImage(id, image), "isAgent": isAgent, "role": role, "roleId": rid,
			"roleName": rname, "description": description, "source": source, "timezone": timezone,
			"joinedAt": created, "createdAt": created,
		})
	}
	return out, rows.Err()
}

// WorkspaceManagersFull lists workspace owners and admins in the shape the web
// UI reads.
func (s *Store) WorkspaceManagersFull(ctx context.Context, workspaceID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT u.id,u.name,u.email,u.image,COALESCE(m.role,'owner'),m.answers_join_requests FROM workspace_manager m
		JOIN "user" u ON u.id=m.user_id WHERE m.workspace_id=$1
		ORDER BY CASE WHEN m.role='owner' THEN 0 ELSE 1 END, m.created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, email string
		var image *string
		var role string
		var answers bool
		if err := rows.Scan(&id, &name, &email, &image, &role, &answers); err != nil {
			return nil, err
		}
		if role != "owner" {
			role = "admin"
		}
		out = append(out, map[string]any{
			"userId": id, "id": id, "name": name, "email": email, "image": AvatarImage(id, image),
			"role": role, "answersJoinRequests": answers,
		})
	}
	return out, rows.Err()
}

// WorkspaceStanding returns the caller's workspace rank (owner/admin), or ""
// when they are only in one of its teams.
func (s *Store) WorkspaceStanding(ctx context.Context, workspaceID int, userID string) string {
	var role string
	_ = s.Pool.QueryRow(ctx, `SELECT role FROM workspace_manager WHERE workspace_id=$1 AND user_id=$2`,
		workspaceID, userID).Scan(&role)
	return role
}

// TeamResponseMap builds the Team DTO the web app reads: the membership rank
// comes from the team (or the workspace standing), never from user.role.
func (s *Store) TeamResponseMap(ctx context.Context, teamID int, userID string) (map[string]any, error) {
	t, err := s.TeamByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	ws, err := s.WorkspaceByID(ctx, t.WorkspaceID)
	if err != nil {
		return nil, err
	}
	role := s.TeamRole(ctx, t.ID, userID)
	via := "member"
	if role == "" {
		if wsRole := s.WorkspaceStanding(ctx, ws.ID, userID); wsRole != "" {
			via = "workspace"
			role = wsRole
		}
	}
	if role == "" {
		role = "member"
	}
	if role == "admin" {
		role = "owner"
	}
	var projects, members, owners, roles, agents, skills, tools int
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM project WHERE team_id=$1 AND archived_at IS NULL`, t.ID).Scan(&projects)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM team_member WHERE team_id=$1`, t.ID).Scan(&members)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM team_member WHERE team_id=$1 AND role IN ('owner','admin')`, t.ID).Scan(&owners)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM team_role WHERE team_id=$1`, t.ID).Scan(&roles)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM ai_agent WHERE team_id=$1`, t.ID).Scan(&agents)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM agent_skill WHERE team_id=$1`, t.ID).Scan(&skills)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM agent_tool WHERE team_id=$1`, t.ID).Scan(&tools)
	source := "direct"
	var joined *time.Time
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(source,'direct'),created_at FROM team_member WHERE team_id=$1 AND user_id=$2`,
		t.ID, userID).Scan(&source, &joined)
	if source == "direct" {
		source = "invite"
	}
	ref := t.Slug
	if ref == "" {
		ref = fmt.Sprint(t.ID)
	}
	var slug any
	if t.Slug != "" {
		slug = t.Slug
	}
	return map[string]any{
		"id": t.ID, "workspaceId": t.WorkspaceID, "workspaceSlug": ws.Slug,
		"name": t.Name, "slug": slug, "previousSlug": nil, "image": nil,
		"ref": ref, "mcpEnabled": t.MCPEnabled, "teamCycles": false,
		"role": role, "via": via, "source": source, "joinedAt": joined,
		"projectCount": projects, "memberCount": members, "ownerCount": owners,
		"roleCount": roles, "integrationCount": 0, "agentCount": agents,
		"skillCount": skills, "toolCount": tools, "pageCount": 0, "privatePageCount": 0,
		"createdAt": t.CreatedAt,
	}, nil
}

// WorkspaceSummaryMap is one entry of the workspace switcher.
func (s *Store) WorkspaceSummaryMap(ctx context.Context, ws *Workspace, userID string) map[string]any {
	role := s.WorkspaceStanding(ctx, ws.ID, userID)
	var apiRole any
	canCreate := true
	if role != "" {
		if role == "admin" {
			apiRole = "admin"
		} else {
			apiRole = "owner"
		}
		if ws.TeamCreation == "owner" {
			canCreate = role == "owner"
		} else if ws.TeamCreation == "managers" || ws.TeamCreation == "admins" {
			canCreate = true
		}
	} else if ws.TeamCreation == "owner" || ws.TeamCreation == "managers" || ws.TeamCreation == "admins" {
		canCreate = false
	}
	return map[string]any{
		"id": ws.ID, "name": ws.Name, "slug": ws.Slug, "previousSlug": nil,
		"role": apiRole, "color": ws.Color, "image": nil, "canCreateTeam": canCreate,
		"locked": false, "teamCreation": ws.TeamCreation, "maxConcurrentRuns": ws.MaxConcurrentRuns,
		"sharingEnabled": ws.SharingEnabled, "sharingTeamsOnly": ws.SharingTeamsOnly,
		"createdAt": ws.CreatedAt,
	}
}

// SetProjectMemberDescription updates what a member does in the project.
func (s *Store) SetProjectMemberDescription(ctx context.Context, projectID int, userID, description string) (bool, error) {
	res, err := s.Pool.Exec(ctx, `UPDATE project_member SET description=$3 WHERE project_id=$1 AND user_id=$2`,
		projectID, userID, description)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() > 0, nil
}

// UpsertProjectMemberFull adds or updates a member with an optional custom role
// and description.
func (s *Store) UpsertProjectMemberFull(ctx context.Context, projectID int, userID, role string, roleID *int, description *string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO project_member(project_id,user_id,role,source,role_id,description)
		VALUES($1,$2,$3,'direct',$4,COALESCE($5,'')) ON CONFLICT (project_id,user_id) DO UPDATE SET role=EXCLUDED.role,
		role_id=EXCLUDED.role_id, description=CASE WHEN $5::text IS NULL THEN project_member.description ELSE EXCLUDED.description END`,
		projectID, userID, role, roleID, description)
	return err
}
