package store

import (
	"context"
	"time"
)

// InviteContext is an invite with the names the invitee screens show.
type InviteContext struct {
	ID              int
	Token           string
	TeamID          int
	ProjectID       *int
	Email           string
	TeamRole        string
	ProjectRole     *string
	RoleID          *int
	RoleName        *string
	Status          string
	InvitedByUserID *string
	InvitedByName   *string
	CreatedAt       time.Time
	RespondedAt     *time.Time
	ExpiresAt       *time.Time
	TeamName        string
	TeamSlug        string
	TeamImage       *string
	WorkspaceID     int
	WorkspaceName   string
	WorkspaceSlug   string
	WorkspaceColor  string
	WorkspaceImage  *string
	ProjectKey      *string
	ProjectName     *string
}

const inviteContextSelect = `SELECT i.id,i.token::text,i.team_id,i.project_id,i.email,i.team_role,i.project_role,
	i.role_id,tr.name,i.status,i.invited_by_user_id,u.name,i.created_at,i.responded_at,i.expires_at,
	t.name,t.slug,t.image,w.id,w.name,w.slug,w.color,w.image,p.key,p.name
	FROM team_invite i JOIN team t ON t.id=i.team_id JOIN workspace w ON w.id=t.workspace_id
	LEFT JOIN project p ON p.id=i.project_id
	LEFT JOIN team_role tr ON tr.id=i.role_id
	LEFT JOIN "user" u ON u.id=i.invited_by_user_id`

func scanInviteContext(row Scanner) (*InviteContext, error) {
	var v InviteContext
	err := row.Scan(&v.ID, &v.Token, &v.TeamID, &v.ProjectID, &v.Email, &v.TeamRole, &v.ProjectRole,
		&v.RoleID, &v.RoleName, &v.Status, &v.InvitedByUserID, &v.InvitedByName, &v.CreatedAt,
		&v.RespondedAt, &v.ExpiresAt, &v.TeamName, &v.TeamSlug, &v.TeamImage, &v.WorkspaceID, &v.WorkspaceName,
		&v.WorkspaceSlug, &v.WorkspaceColor, &v.WorkspaceImage, &v.ProjectKey, &v.ProjectName)
	return &v, err
}

// InviteContextByToken loads an invite and the names around it.
func (s *Store) InviteContextByToken(ctx context.Context, token string) (*InviteContext, error) {
	return scanInviteContext(s.Pool.QueryRow(ctx, inviteContextSelect+` WHERE i.token::text=$1`, token))
}

// InviteContextByID loads an invite and the names around it by id.
func (s *Store) InviteContextByID(ctx context.Context, id int) (*InviteContext, error) {
	return scanInviteContext(s.Pool.QueryRow(ctx, inviteContextSelect+` WHERE i.id=$1`, id))
}

// RenewInvite rotates an invite's token, resets it to pending and sets a new
// expiry.
func (s *Store) RenewInvite(ctx context.Context, id int, token string, expires time.Time) (*Invite, error) {
	v, err := scanInvite(s.Pool.QueryRow(ctx, `UPDATE team_invite SET token=$2::uuid,status='pending',created_at=now(),
		responded_at=NULL,accepted_by_user_id=NULL,expires_at=$3 WHERE id=$1 AND status<>'accepted'
		RETURNING `+inviteColsReturning, id, token, expires))
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// SetInviteExpiry sets expires_at on an invite.
func (s *Store) SetInviteExpiry(ctx context.Context, id int, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE team_invite SET expires_at=$2 WHERE id=$1`, id, expires)
	return err
}

// InviteContextsForEmail lists pending invites addressed to an email.
func (s *Store) InviteContextsForEmail(ctx context.Context, email string) ([]InviteContext, error) {
	rows, err := s.Pool.Query(ctx, inviteContextSelect+
		` WHERE lower(i.email)=lower($1) AND i.status='pending' ORDER BY i.created_at DESC`, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InviteContext{}
	for rows.Next() {
		v, err := scanInviteContext(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}
