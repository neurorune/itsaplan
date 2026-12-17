package store

import (
	"context"
	"time"
)

const wsCols = `id,name,slug,color,team_creation,max_concurrent_runs,sharing_enabled,sharing_teams_only,join_request_responders,inherited,created_at`

func scanWS(row Scanner) (*Workspace, error) {
	var w Workspace
	err := row.Scan(&w.ID, &w.Name, &w.Slug, &w.Color, &w.TeamCreation, &w.MaxConcurrentRuns,
		&w.SharingEnabled, &w.SharingTeamsOnly, &w.JoinRequestResponders, &w.Inherited, &w.CreatedAt)
	return &w, err
}

// Workspaces lists every workspace the user can see, or all for an admin.
func (s *Store) Workspaces(ctx context.Context, userID string, all bool) ([]Workspace, error) {
	var rows pgxRows
	var err error
	if all {
		rows, err = s.Pool.Query(ctx, `SELECT `+wsCols+` FROM workspace ORDER BY id`)
	} else {
		// A person sees the workspaces they manage and those holding a team of
		// theirs, as upstream listWorkspaces does.
		rows, err = s.Pool.Query(ctx, `
			SELECT `+prefixed("w", wsCols)+` FROM workspace w
			WHERE EXISTS (SELECT 1 FROM workspace_manager m WHERE m.workspace_id=w.id AND m.user_id=$1)
			   OR EXISTS (SELECT 1 FROM team t JOIN team_member tm ON tm.team_id=t.id WHERE t.workspace_id=w.id AND tm.user_id=$1)
			ORDER BY w.name, w.id`, userID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Workspace
	for rows.Next() {
		w, err := scanWS(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	return out, rows.Err()
}

// WorkspaceBySlug looks a workspace up by slug.
func (s *Store) WorkspaceBySlug(ctx context.Context, slug string) (*Workspace, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+wsCols+` FROM workspace WHERE slug=$1`, slug), scanWS)
}

// WorkspaceByID looks a workspace up by id.
func (s *Store) WorkspaceByID(ctx context.Context, id int) (*Workspace, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+wsCols+` FROM workspace WHERE id=$1`, id), scanWS)
}

// FirstWorkspace returns the oldest workspace.
func (s *Store) FirstWorkspace(ctx context.Context) (*Workspace, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+wsCols+` FROM workspace ORDER BY id LIMIT 1`), scanWS)
}

// CreateWorkspace inserts a workspace.
func (s *Store) CreateWorkspace(ctx context.Context, w *Workspace) error {
	return s.Pool.QueryRow(ctx, `
		INSERT INTO workspace(name,slug,color,team_creation,max_concurrent_runs,sharing_enabled,sharing_teams_only,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,now()) RETURNING id,created_at`,
		w.Name, w.Slug, w.Color, w.TeamCreation, w.MaxConcurrentRuns, w.SharingEnabled, w.SharingTeamsOnly).Scan(&w.ID, &w.CreatedAt)
}

// UpdateWorkspace saves editable fields.
func (s *Store) UpdateWorkspace(ctx context.Context, w *Workspace) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE workspace SET name=$2, slug=$3, color=$4, team_creation=$5, max_concurrent_runs=$6,
		sharing_enabled=$7, sharing_teams_only=$8 WHERE id=$1`,
		w.ID, w.Name, w.Slug, w.Color, w.TeamCreation, w.MaxConcurrentRuns, w.SharingEnabled, w.SharingTeamsOnly)
	return err
}

// DeleteWorkspace removes a workspace and everything under it.
func (s *Store) DeleteWorkspace(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM workspace WHERE id=$1`, id)
	return err
}

// IsWorkspaceManager reports whether the user owns or administers the workspace.
func (s *Store) IsWorkspaceManager(ctx context.Context, workspaceID int, userID string) bool {
	var ok bool
	s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workspace_manager WHERE workspace_id=$1 AND user_id=$2)`, workspaceID, userID).Scan(&ok)
	return ok
}

// IsWorkspaceMember reports whether the user belongs to any team in a workspace.
func (s *Store) IsWorkspaceMember(ctx context.Context, workspaceID int, userID string) bool {
	var ok bool
	s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM team_member m JOIN team t ON t.id=m.team_id
		WHERE t.workspace_id=$1 AND m.user_id=$2)`, workspaceID, userID).Scan(&ok)
	return ok
}

// WorkspaceManagers lists managers with their user records.
func (s *Store) WorkspaceManagers(ctx context.Context, workspaceID int) ([]struct {
	User
	ManagerRole string
}, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+prefixed("u", userCols)+`, m.role FROM workspace_manager m
		JOIN "user" u ON u.id=m.user_id WHERE m.workspace_id=$1 ORDER BY m.created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []struct {
		User
		ManagerRole string
	}
	for rows.Next() {
		var u User
		var role string
		err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.EmailVerified, &u.Image, &u.Username,
			&u.DisplayUsername, &u.Role, &u.Active, &u.IsAgent, &u.PasswordHash,
			&u.LastSeenAt, &u.CreatedAt, &u.UpdatedAt, &role)
		if err != nil {
			return nil, err
		}
		u.Image = AvatarImage(u.ID, u.Image)
		out = append(out, struct {
			User
			ManagerRole string
		}{u, role})
	}
	return out, rows.Err()
}

// AddWorkspaceManager grants admin.
func (s *Store) AddWorkspaceManager(ctx context.Context, workspaceID int, userID, role string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO workspace_manager(workspace_id,user_id,role) VALUES($1,$2,$3)
		ON CONFLICT (workspace_id,user_id) DO UPDATE SET role=EXCLUDED.role`, workspaceID, userID, role)
	return err
}

// RemoveWorkspaceManager revokes admin.
func (s *Store) RemoveWorkspaceManager(ctx context.Context, workspaceID int, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM workspace_manager WHERE workspace_id=$1 AND user_id=$2`, workspaceID, userID)
	return err
}

// ---------------- teams ----------------

// Teams lists teams, restricted to the user's membership unless all is set.
func (s *Store) Teams(ctx context.Context, workspaceID int, userID string, all bool) ([]Team, error) {
	q := `SELECT id,workspace_id,name,slug,mcp_enabled,created_at FROM team WHERE workspace_id=$1`
	args := []any{workspaceID}
	if !all {
		q += ` AND EXISTS (SELECT 1 FROM team_member m WHERE m.team_id=team.id AND m.user_id=$2)`
		args = append(args, userID)
	}
	q += ` ORDER BY name`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Team
	for rows.Next() {
		var t Team
		if err := rows.Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Slug, &t.MCPEnabled, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TeamBySlug finds a team in a workspace.
func (s *Store) TeamBySlug(ctx context.Context, workspaceID int, slug string) (*Team, error) {
	var t Team
	err := s.Pool.QueryRow(ctx, `SELECT id,workspace_id,name,slug,mcp_enabled,created_at FROM team WHERE workspace_id=$1 AND slug=$2`,
		workspaceID, slug).Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Slug, &t.MCPEnabled, &t.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// TeamByID finds a team by id.
func (s *Store) TeamByID(ctx context.Context, id int) (*Team, error) {
	var t Team
	err := s.Pool.QueryRow(ctx, `SELECT id,workspace_id,name,slug,mcp_enabled,created_at FROM team WHERE id=$1`, id).
		Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Slug, &t.MCPEnabled, &t.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// CreateTeam inserts a team and makes the creator an admin.
func (s *Store) CreateTeam(ctx context.Context, t *Team, createdBy string) error {
	err := s.Tx(ctx, func(tx pgxTx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO team(workspace_id,name,slug,mcp_enabled,created_at) VALUES($1,$2,$3,$4,now())
			RETURNING id,created_at`, t.WorkspaceID, t.Name, t.Slug, t.MCPEnabled).Scan(&t.ID, &t.CreatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO team_member(team_id,user_id,role,source) VALUES($1,$2,'admin','direct')`, t.ID, createdBy)
		return err
	})
	return err
}

// UpdateTeam saves editable fields.
func (s *Store) UpdateTeam(ctx context.Context, t *Team) error {
	_, err := s.Pool.Exec(ctx, `UPDATE team SET name=$2,slug=$3,mcp_enabled=$4 WHERE id=$1`, t.ID, t.Name, t.Slug, t.MCPEnabled)
	return err
}

// DeleteTeam removes a team and its projects.
func (s *Store) DeleteTeam(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM team WHERE id=$1`, id)
	return err
}

// TeamRole returns the member role, or "" when the user is not a member.
func (s *Store) TeamRole(ctx context.Context, teamID int, userID string) string {
	var role string
	s.Pool.QueryRow(ctx, `SELECT role FROM team_member WHERE team_id=$1 AND user_id=$2`, teamID, userID).Scan(&role)
	return role
}

// TeamMembers lists members with user details.
func (s *Store) TeamMembers(ctx context.Context, teamID int) ([]struct {
	User
	MemberRole string
	JoinedAt   time.Time
}, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+prefixed("u", userCols)+`, m.role, m.created_at FROM team_member m
		JOIN "user" u ON u.id=m.user_id WHERE m.team_id=$1 ORDER BY m.created_at`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []struct {
		User
		MemberRole string
		JoinedAt   time.Time
	}
	for rows.Next() {
		var u User
		var role string
		var joined time.Time
		err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.EmailVerified, &u.Image, &u.Username,
			&u.DisplayUsername, &u.Role, &u.Active, &u.IsAgent, &u.PasswordHash,
			&u.LastSeenAt, &u.CreatedAt, &u.UpdatedAt, &role, &joined)
		if err != nil {
			return nil, err
		}
		u.Image = AvatarImage(u.ID, u.Image)
		out = append(out, struct {
			User
			MemberRole string
			JoinedAt   time.Time
		}{u, role, joined})
	}
	return out, rows.Err()
}

// AddTeamMember adds or updates membership.
func (s *Store) AddTeamMember(ctx context.Context, teamID int, userID, role string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO team_member(team_id,user_id,role,source) VALUES($1,$2,$3,'direct')
		ON CONFLICT (team_id,user_id) DO UPDATE SET role=EXCLUDED.role`, teamID, userID, role)
	return err
}

// UpdateTeamMember changes a member's role.
func (s *Store) UpdateTeamMember(ctx context.Context, teamID int, userID, role string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE team_member SET role=$3 WHERE team_id=$1 AND user_id=$2`, teamID, userID, role)
	return err
}

// RemoveTeamMember removes membership.
func (s *Store) RemoveTeamMember(ctx context.Context, teamID int, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM team_member WHERE team_id=$1 AND user_id=$2`, teamID, userID)
	return err
}

// TeamProjects lists a team's projects.
func (s *Store) TeamProjects(ctx context.Context, teamID int) ([]Project, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+projectCols+` FROM project p WHERE p.team_id=$1 AND p.archived_at IS NULL ORDER BY p.name`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}
