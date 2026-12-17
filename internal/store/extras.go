package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ---------------- team roles ----------------

// Role is a named set of permissions inside a team.
type Role struct {
	ID          int            `json:"id"`
	TeamID      *int           `json:"teamId,omitempty"`
	Name        string         `json:"name"`
	IsDefault   bool           `json:"isDefault"`
	System      bool           `json:"system"`
	Permissions map[string]any `json:"permissions"`
	CreatedAt   time.Time      `json:"createdAt"`
}

// Roles lists the roles a team assigns: the system roles and its own.
func (s *Store) Roles(ctx context.Context, teamID int) ([]Role, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,team_id,name,is_default,permissions,created_at
		FROM team_role WHERE team_id=$1 OR team_id IS NULL ORDER BY team_id IS NOT NULL, is_default DESC,id`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		var r Role
		var perm []byte
		if err := rows.Scan(&r.ID, &r.TeamID, &r.Name, &r.IsDefault, &perm, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.System = r.TeamID == nil
		r.Permissions = map[string]any{}
		DecodeJSON(perm, &r.Permissions)
		out = append(out, r)
	}
	return out, rows.Err()
}

// RoleByID loads a role.
func (s *Store) RoleByID(ctx context.Context, id int) (*Role, error) {
	var r Role
	var perm []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,team_id,name,is_default,permissions,created_at
		FROM team_role WHERE id=$1`, id).Scan(&r.ID, &r.TeamID, &r.Name, &r.IsDefault, &perm, &r.CreatedAt)
	if err != nil {
		return nil, err
	}
	r.System = r.TeamID == nil
	r.Permissions = map[string]any{}
	DecodeJSON(perm, &r.Permissions)
	return &r, nil
}

// CreateRole inserts a team role.
func (s *Store) CreateRole(ctx context.Context, teamID int, name string, perm any) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO team_role(team_id,name,permissions) VALUES($1,$2,$3)
		RETURNING id`, teamID, name, JSON(perm)).Scan(&id)
	return id, err
}

// UpdateRole changes name and permissions.
func (s *Store) UpdateRole(ctx context.Context, id int, name string, perm any) error {
	_, err := s.Pool.Exec(ctx, `UPDATE team_role SET name=COALESCE(NULLIF($2,''),name),
		permissions=COALESCE($3,permissions) WHERE id=$1`, id, name, perm)
	return err
}

// DeleteRole removes a role.
func (s *Store) DeleteRole(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM team_role WHERE id=$1`, id)
	return err
}

// RoleUsage counts members assigned to a role.
func (s *Store) RoleUsage(ctx context.Context, id int) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM team_member WHERE role_id=$1)
		+ (SELECT count(*) FROM project_member WHERE role_id=$1)`, id).Scan(&n)
	return n, err
}

// ---------------- invites ----------------

// Invite is a pending membership grant.
type Invite struct {
	ID          int        `json:"id"`
	Token       string     `json:"token"`
	TeamID      int        `json:"teamId"`
	ProjectID   *int       `json:"projectId,omitempty"`
	Email       string     `json:"email"`
	TeamRole    string     `json:"teamRole"`
	ProjectRole *string    `json:"projectRole,omitempty"`
	Status      string     `json:"status"`
	InvitedBy   *string    `json:"invitedByUserId,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	RespondedAt *time.Time `json:"respondedAt,omitempty"`
	TeamName    string     `json:"teamName,omitempty"`
	ProjectName *string    `json:"projectName,omitempty"`
	InviterName *string    `json:"inviterName,omitempty"`
}

const inviteCols = `i.id, i.token::text, i.team_id, i.project_id, i.email, i.team_role, i.project_role,
	i.status, i.invited_by_user_id, i.created_at, i.responded_at`

// inviteColsReturning is inviteCols without the `i.` alias: RETURNING clauses of
// INSERT/UPDATE statements have no `i` table alias to resolve.
const inviteColsReturning = `id, token::text, team_id, project_id, email, team_role, project_role,
	status, invited_by_user_id, created_at, responded_at`

// ErrInvitePending reports that a pending invite for the email already exists.
var ErrInvitePending = errors.New("a pending invite for this email already exists")

func scanInvite(row Scanner) (Invite, error) {
	var v Invite
	err := row.Scan(&v.ID, &v.Token, &v.TeamID, &v.ProjectID, &v.Email, &v.TeamRole, &v.ProjectRole,
		&v.Status, &v.InvitedBy, &v.CreatedAt, &v.RespondedAt)
	return v, err
}

// TeamInvites lists pending invites of a team.
func (s *Store) TeamInvites(ctx context.Context, teamID int) ([]Invite, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+inviteCols+` FROM team_invite i
		WHERE i.team_id=$1 AND i.project_id IS NULL ORDER BY i.created_at DESC`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invite{}
	for rows.Next() {
		v, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ProjectInvites lists pending invites naming a project.
func (s *Store) ProjectInvites(ctx context.Context, projectID int) ([]Invite, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+inviteCols+` FROM team_invite i
		WHERE i.project_id=$1 ORDER BY i.created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invite{}
	for rows.Next() {
		v, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// InvitesForEmail lists every pending invite addressed to an email.
func (s *Store) InvitesForEmail(ctx context.Context, email string) ([]Invite, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+inviteCols+`, t.name, p.name, u.name
		FROM team_invite i JOIN team t ON t.id=i.team_id
		LEFT JOIN project p ON p.id=i.project_id
		LEFT JOIN "user" u ON u.id=i.invited_by_user_id
		WHERE lower(i.email)=lower($1) AND i.status='pending' ORDER BY i.created_at DESC`, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invite{}
	for rows.Next() {
		var v Invite
		var teamName string
		var projectName *string
		var inviter *string
		if err := rows.Scan(&v.ID, &v.Token, &v.TeamID, &v.ProjectID, &v.Email, &v.TeamRole, &v.ProjectRole,
			&v.Status, &v.InvitedBy, &v.CreatedAt, &v.RespondedAt, &teamName, &projectName, &inviter); err != nil {
			return nil, err
		}
		v.TeamName = teamName
		v.ProjectName = projectName
		v.InviterName = inviter
		out = append(out, v)
	}
	return out, rows.Err()
}

// InviteByToken loads an invite for a public acceptance page.
func (s *Store) InviteByToken(ctx context.Context, token string) (*Invite, error) {
	v, err := scanInvite(s.Pool.QueryRow(ctx, `SELECT `+inviteCols+` FROM team_invite i WHERE i.token::text=$1`, token))
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// CreateInvite inserts a pending invite.
func (s *Store) CreateInvite(ctx context.Context, teamID int, projectID *int, email, teamRole string, projectRole *string, roleID *int, invitedBy string) (*Invite, error) {
	v, err := scanInvite(s.Pool.QueryRow(ctx, `INSERT INTO team_invite(team_id,project_id,email,team_role,project_role,role_id,invited_by_user_id)
		VALUES($1,$2,lower($3),$4,$5,$6,$7)
		ON CONFLICT DO NOTHING
		RETURNING `+inviteColsReturning, teamID, projectID, email, teamRole, projectRole, roleID, invitedBy))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInvitePending
		}
		return nil, err
	}
	return &v, nil
}

// InviteByID loads an invite scoped to a team.
func (s *Store) InviteByID(ctx context.Context, id, teamID int) (*Invite, error) {
	v, err := scanInvite(s.Pool.QueryRow(ctx, `SELECT `+inviteCols+` FROM team_invite i
		WHERE i.id=$1 AND i.team_id=$2`, id, teamID))
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ProjectInviteByID loads an invite scoped to a project.
func (s *Store) ProjectInviteByID(ctx context.Context, id, projectID int) (*Invite, error) {
	v, err := scanInvite(s.Pool.QueryRow(ctx, `SELECT `+inviteCols+` FROM team_invite i
		WHERE i.id=$1 AND i.project_id=$2`, id, projectID))
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// DeleteInvite removes an invite.
func (s *Store) DeleteInvite(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM team_invite WHERE id=$1`, id)
	return err
}

// RespondInvite accepts or rejects an invite and returns the invite.
func (s *Store) RespondInvite(ctx context.Context, id int, userID, status string) (*Invite, error) {
	var v Invite
	err := s.Tx(ctx, func(tx dbTx) error {
		row := tx.QueryRow(ctx, `UPDATE team_invite SET status=$2,accepted_by_user_id=$3,responded_at=now()
			WHERE id=$1 AND status='pending' RETURNING `+inviteColsReturning, id, status, userID)
		got, err := scanInvite(row)
		if err != nil {
			return err
		}
		v = got
		if status != "accepted" {
			return nil
		}
		if _, err := tx.Exec(ctx, `INSERT INTO team_member(team_id,user_id,role) VALUES($1,$2,$3)
			ON CONFLICT (team_id,user_id) DO NOTHING`, v.TeamID, userID, v.TeamRole); err != nil {
			return err
		}
		if v.ProjectID != nil {
			role := "member"
			if v.ProjectRole != nil && *v.ProjectRole != "" {
				role = *v.ProjectRole
			}
			if _, err := tx.Exec(ctx, `INSERT INTO project_member(project_id,user_id,role,source)
				VALUES($1,$2,$3,'invite') ON CONFLICT (project_id,user_id) DO NOTHING`, *v.ProjectID, userID, role); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ---------------- boards ----------------

// Board is a workspace-level project group.
type Board struct {
	ID          int            `json:"id"`
	WorkspaceID int            `json:"workspaceId"`
	Name        string         `json:"name"`
	Icon        *string        `json:"icon,omitempty"`
	Filters     map[string]any `json:"filters"`
	Display     map[string]any `json:"display"`
	Position    float64        `json:"position"`
	IsPrivate   bool           `json:"isPrivate"`
	OwnerUserID *string        `json:"ownerUserId,omitempty"`
	ProjectIDs  []int          `json:"projectIds"`
	IsFavorite  bool           `json:"isFavorite"`
	CreatedAt   time.Time      `json:"createdAt"`
}

// BoardByID loads a board with its projects.
func (s *Store) BoardByID(ctx context.Context, id int, viewer string) (*Board, error) {
	var b Board
	var filters, display []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,workspace_id,name,icon,filters,display,position,is_private,
		owner_user_id,created_at FROM board WHERE id=$1`, id).
		Scan(&b.ID, &b.WorkspaceID, &b.Name, &b.Icon, &filters, &display, &b.Position, &b.IsPrivate,
			&b.OwnerUserID, &b.CreatedAt)
	if err != nil {
		return nil, err
	}
	b.Filters = map[string]any{}
	b.Display = map[string]any{}
	DecodeJSON(filters, &b.Filters)
	DecodeJSON(display, &b.Display)
	b.ProjectIDs = []int{}
	rows, err := s.Pool.Query(ctx, `SELECT project_id FROM board_project WHERE board_id=$1`, id)
	if err == nil {
		for rows.Next() {
			var pid int
			if rows.Scan(&pid) == nil {
				b.ProjectIDs = append(b.ProjectIDs, pid)
			}
		}
		rows.Close()
	}
	_ = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM board_favorite WHERE board_id=$1 AND user_id=$2)`, id, viewer).Scan(&b.IsFavorite)
	return &b, nil
}

// UpdateBoard changes a board and its project set.
func (s *Store) UpdateBoard(ctx context.Context, b *Board, projectIDs []int) error {
	return s.Tx(ctx, func(tx dbTx) error {
		if _, err := tx.Exec(ctx, `UPDATE board SET name=$2,icon=COALESCE($3,icon),filters=$4,display=$5,
			is_private=$6 WHERE id=$1`, b.ID, b.Name, b.Icon, JSON(b.Filters), JSON(b.Display), b.IsPrivate); err != nil {
			return err
		}
		if projectIDs != nil {
			if _, err := tx.Exec(ctx, `DELETE FROM board_project WHERE board_id=$1`, b.ID); err != nil {
				return err
			}
			for _, pid := range projectIDs {
				if _, err := tx.Exec(ctx, `INSERT INTO board_project(board_id,project_id) VALUES($1,$2)
					ON CONFLICT DO NOTHING`, b.ID, pid); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// DeleteBoard removes a board.
func (s *Store) DeleteBoard(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM board WHERE id=$1`, id)
	return err
}

// ToggleBoardFavorite flips a board pin.
func (s *Store) ToggleBoardFavorite(ctx context.Context, id int, userID string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM board_favorite WHERE board_id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() > 0 {
		return false, nil
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO board_favorite(board_id,user_id) VALUES($1,$2)`, id, userID)
	return true, err
}

// ---------------- view preferences ----------------

// SetViewPreference stores a viewer's favorite/hidden/position state.
func (s *Store) SetViewPreference(ctx context.Context, viewID int, userID string, favorite, hidden *bool, position *int) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO project_view_preference(view_id,user_id,is_favorite,is_hidden,position)
		VALUES($1,$2,COALESCE($3,false),COALESCE($4,false),$5)
		ON CONFLICT (view_id,user_id) DO UPDATE SET
			is_favorite=COALESCE($3,project_view_preference.is_favorite),
			is_hidden=COALESCE($4,project_view_preference.is_hidden),
			position=COALESCE($5,project_view_preference.position)`, viewID, userID, favorite, hidden, position)
	return err
}

// ReorderViews applies an order of view ids for a user.
func (s *Store) ReorderViews(ctx context.Context, userID string, ids []int) error {
	return s.Tx(ctx, func(tx dbTx) error {
		for i, id := range ids {
			if _, err := tx.Exec(ctx, `INSERT INTO project_view_preference(view_id,user_id,position)
				VALUES($1,$2,$3) ON CONFLICT (view_id,user_id) DO UPDATE SET position=EXCLUDED.position`,
				id, userID, i); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---------------- reordering ----------------

// ReorderColumns stores the column order of a project.
func (s *Store) ReorderColumns(ctx context.Context, projectID int, ids []int) error {
	return s.Tx(ctx, func(tx dbTx) error {
		for i, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE project_column SET position=$3 WHERE id=$1 AND project_id=$2`,
				id, projectID, float64(i)); err != nil {
				return err
			}
		}
		return nil
	})
}

// ReorderChecklists stores the order of checklist items.
func (s *Store) ReorderChecklistItems(ctx context.Context, checklistID int, ids []int) error {
	return s.Tx(ctx, func(tx dbTx) error {
		for i, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE issue_checklist_item SET position=$3 WHERE id=$1 AND checklist_id=$2`,
				id, checklistID, float64(i)); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---------------- issue actions / templates ----------------

// IssueAction is a saved bulk patch.
type IssueAction struct {
	ID        int            `json:"id"`
	ProjectID int            `json:"projectId"`
	Name      string         `json:"name"`
	Icon      *string        `json:"icon,omitempty"`
	Patch     map[string]any `json:"patch"`
	CreatedAt time.Time      `json:"createdAt"`
}

// IssueActions lists saved actions.
func (s *Store) IssueActions(ctx context.Context, projectID int) ([]IssueAction, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,icon,patch,created_at FROM issue_saved_action
		WHERE project_id=$1 ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IssueAction{}
	for rows.Next() {
		var a IssueAction
		var patch []byte
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.Name, &a.Icon, &patch, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Patch = map[string]any{}
		DecodeJSON(patch, &a.Patch)
		out = append(out, a)
	}
	return out, rows.Err()
}

// CreateIssueAction inserts a saved action.
func (s *Store) CreateIssueAction(ctx context.Context, projectID int, name string, icon *string, patch any) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO issue_saved_action(project_id,name,icon,patch) VALUES($1,$2,$3,$4)
		RETURNING id`, projectID, name, icon, JSON(patch)).Scan(&id)
	return id, err
}

// UpdateIssueAction edits a saved action.
func (s *Store) UpdateIssueAction(ctx context.Context, id, projectID int, name string, icon *string, patch any) error {
	_, err := s.Pool.Exec(ctx, `UPDATE issue_saved_action SET name=COALESCE(NULLIF($3,''),name),
		icon=COALESCE($4,icon),patch=COALESCE($5,patch) WHERE id=$1 AND project_id=$2`, id, projectID, name, icon, patch)
	return err
}

// DeleteIssueAction removes a saved action.
func (s *Store) DeleteIssueAction(ctx context.Context, id, projectID int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_saved_action WHERE id=$1 AND project_id=$2`, id, projectID)
	return err
}

// IssueTemplate is a reusable draft.
type IssueTemplate struct {
	ID        int            `json:"id"`
	ProjectID int            `json:"projectId"`
	Name      string         `json:"name"`
	Data      map[string]any `json:"data"`
	CreatedAt time.Time      `json:"createdAt"`
}

// IssueTemplates lists templates of a project.
func (s *Store) IssueTemplates(ctx context.Context, projectID int) ([]IssueTemplate, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,data,created_at FROM issue_template
		WHERE project_id=$1 ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IssueTemplate{}
	for rows.Next() {
		var t IssueTemplate
		var data []byte
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Name, &data, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.Data = map[string]any{}
		DecodeJSON(data, &t.Data)
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateIssueTemplate inserts a template.
func (s *Store) CreateIssueTemplate(ctx context.Context, projectID int, name string, data any) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO issue_template(project_id,name,data) VALUES($1,$2,$3)
		RETURNING id`, projectID, name, JSON(data)).Scan(&id)
	return id, err
}

// UpdateIssueTemplate edits a template.
func (s *Store) UpdateIssueTemplate(ctx context.Context, id, projectID int, name string, data any) error {
	_, err := s.Pool.Exec(ctx, `UPDATE issue_template SET name=COALESCE(NULLIF($3,''),name),
		data=COALESCE($4,data) WHERE id=$1 AND project_id=$2`, id, projectID, name, data)
	return err
}

// DeleteIssueTemplate removes a template.
func (s *Store) DeleteIssueTemplate(ctx context.Context, id, projectID int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_template WHERE id=$1 AND project_id=$2`, id, projectID)
	return err
}

// ---------------- git ----------------

// GitConnection is a workspace git provider connection.
type GitConnection struct {
	ID          int       `json:"id"`
	WorkspaceID int       `json:"workspaceId"`
	Provider    string    `json:"provider"`
	BaseURL     *string   `json:"baseUrl,omitempty"`
	Token       string    `json:"token,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// GitConnections lists a workspace's connections.
func (s *Store) GitConnections(ctx context.Context, workspaceID int) ([]GitConnection, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,workspace_id,provider,base_url,created_at
		FROM git_provider_connection WHERE workspace_id=$1 ORDER BY id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GitConnection{}
	for rows.Next() {
		var g GitConnection
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.Provider, &g.BaseURL, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// CreateGitConnection stores a token.
func (s *Store) CreateGitConnection(ctx context.Context, workspaceID int, provider, baseURL, token string) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO git_provider_connection(workspace_id,provider,base_url,token)
		VALUES($1,$2,NULLIF($3,''),$4) RETURNING id`, workspaceID, provider, baseURL, token).Scan(&id)
	return id, err
}

// DeleteGitConnection removes a connection.
func (s *Store) DeleteGitConnection(ctx context.Context, id, workspaceID int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM git_provider_connection WHERE id=$1 AND workspace_id=$2`, id, workspaceID)
	return err
}

// GitRepositories lists linked repositories of a project.
func (s *Store) GitRepositories(ctx context.Context, projectID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,connection_id,full_name,provider,created_at
		FROM git_repository WHERE project_id=$1 ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, projID int
		var connID *int
		var fullName, provider string
		var created time.Time
		if err := rows.Scan(&id, &projID, &connID, &fullName, &provider, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "projectId": projID, "connectionId": connID,
			"fullName": fullName, "provider": provider, "createdAt": created})
	}
	return out, rows.Err()
}

// AddGitRepository connects a repository to a project.
func (s *Store) AddGitRepository(ctx context.Context, projectID int, connectionID *int, fullName, provider string) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO git_repository(project_id,connection_id,full_name,provider)
		VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING RETURNING id`, projectID, connectionID, fullName, provider).Scan(&id)
	return id, err
}

// DeleteGitRepository removes a repository link.
func (s *Store) DeleteGitRepository(ctx context.Context, id, projectID int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM git_repository WHERE id=$1 AND project_id=$2`, id, projectID)
	return err
}

// GitAccounts lists a user's linked provider accounts.
func (s *Store) GitAccounts(ctx context.Context, userID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT provider,username,created_at FROM user_git_account WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var provider, username string
		var created time.Time
		if err := rows.Scan(&provider, &username, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"provider": provider, "username": username, "createdAt": created})
	}
	return out, rows.Err()
}

// SetGitAccount links a user's provider account.
func (s *Store) SetGitAccount(ctx context.Context, userID, provider, username, token string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO user_git_account(user_id,provider,username,access_token)
		VALUES($1,$2,$3,$4) ON CONFLICT (user_id) DO UPDATE SET provider=EXCLUDED.provider,
		username=EXCLUDED.username,access_token=EXCLUDED.access_token`, userID, provider, username, token)
	return err
}

// DeleteGitAccount unlinks a user account.
func (s *Store) DeleteGitAccount(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM user_git_account WHERE user_id=$1`, userID)
	return err
}

// ---------------- chat attachments ----------------

// ChatAttachment is a file shared in agent chat.
type ChatAttachment struct {
	ID          int       `json:"id"`
	PublicID    string    `json:"publicId"`
	ProjectID   int       `json:"projectId"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	SizeBytes   int64     `json:"sizeBytes"`
	CreatedAt   time.Time `json:"createdAt"`
}

// CreateChatAttachment records an uploaded file.
func (s *Store) CreateChatAttachment(ctx context.Context, projectID int, userID, key, filename, ct string, size int64) (*ChatAttachment, error) {
	var a ChatAttachment
	var keyOut string
	err := s.Pool.QueryRow(ctx, `INSERT INTO chat_attachment(project_id,user_id,storage_key,filename,content_type,size_bytes)
		VALUES($1,$2,$3,$4,$5,$6) RETURNING id,public_id::text,project_id,filename,content_type,size_bytes,created_at,storage_key`,
		projectID, userID, key, filename, ct, size).
		Scan(&a.ID, &a.PublicID, &a.ProjectID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt, &keyOut)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// ChatAttachmentByPublicID loads an attachment and its storage key.
func (s *Store) ChatAttachmentByPublicID(ctx context.Context, publicID string) (*ChatAttachment, string, error) {
	var a ChatAttachment
	var key string
	err := s.Pool.QueryRow(ctx, `SELECT id,public_id::text,project_id,filename,content_type,size_bytes,created_at,storage_key
		FROM chat_attachment WHERE public_id::text=$1`, publicID).
		Scan(&a.ID, &a.PublicID, &a.ProjectID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt, &key)
	if err != nil {
		return nil, "", err
	}
	return &a, key, nil
}

// IssueActionProjectID resolves the project that owns a saved action.
func (s *Store) IssueActionProjectID(ctx context.Context, id int) (int, error) {
	var projectID int
	err := s.Pool.QueryRow(ctx, `SELECT project_id FROM issue_saved_action WHERE id=$1`, id).Scan(&projectID)
	return projectID, err
}

// ReorderChecklists updates checklist positions inside an issue.
func (s *Store) ReorderChecklists(ctx context.Context, issueID int, ids []int) error {
	return s.Tx(ctx, func(tx dbTx) error {
		for i, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE issue_checklist SET position=$3 WHERE id=$1 AND issue_id=$2`,
				id, issueID, float64(i)); err != nil {
				return err
			}
		}
		return nil
	})
}
