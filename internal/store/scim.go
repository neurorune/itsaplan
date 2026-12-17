package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ScimUserRecord is the provider-scoped SCIM view of an account.
type ScimUserRecord struct {
	ID         string
	Email      string
	Name       string
	Active     bool
	ExternalID *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ListScimUsersFull lists SCIM users for an instance provider (workspaceID nil)
// or a workspace provider, with exact-match filter support and pagination.
func (s *Store) ListScimUsersFull(ctx context.Context, workspaceID *int, attr, value string, startIndex, count int) ([]ScimUserRecord, int, error) {
	if startIndex < 1 {
		startIndex = 1
	}
	if count < 0 {
		count = 0
	}
	if count > 200 {
		count = 200
	}
	args := []any{}
	join := ` LEFT JOIN scim_user su ON su.user_id=u.id AND su.workspace_id IS NULL`
	if workspaceID != nil {
		args = append(args, *workspaceID)
		join = ` LEFT JOIN scim_user su ON su.user_id=u.id AND su.workspace_id=$1`
	}
	where := ` AND u.is_agent=false`
	if workspaceID == nil {
		// Instance provider sees every human account.
	} else {
		where += ` AND (su.id IS NOT NULL OR EXISTS (
			SELECT 1 FROM team_member tm JOIN team t ON t.id=tm.team_id
			WHERE tm.user_id=u.id AND t.workspace_id=$1))`
	}
	attr = strings.ToLower(strings.TrimSpace(attr))
	if attr != "" {
		switch attr {
		case "username", "emails.value", "emails":
			args = append(args, strings.ToLower(strings.TrimSpace(value)))
			where += ` AND lower(u.email)=$` + itoa(len(args))
		case "externalid":
			args = append(args, strings.TrimSpace(value))
			where += ` AND lower(COALESCE(su.external_id,u.external_id,''))=lower($` + itoa(len(args)) + `)`
		case "id":
			args = append(args, strings.TrimSpace(value))
			where += ` AND u.id=$` + itoa(len(args))
		}
	}
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM "user" u`+join+` WHERE 1=1`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, count, startIndex-1)
	q := `SELECT u.id,u.email,u.name,CASE WHEN su.id IS NULL THEN u.active ELSE su.active END,
		COALESCE(su.external_id,u.external_id),u.created_at,u.updated_at
		FROM "user" u` + join + ` WHERE 1=1` + where +
		` ORDER BY u.created_at, u.id LIMIT $` + itoa(len(listArgs)-1) + ` OFFSET $` + itoa(len(listArgs))
	rows, err := s.Pool.Query(ctx, q, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []ScimUserRecord{}
	for rows.Next() {
		var r ScimUserRecord
		var ext sql.NullString
		if err := rows.Scan(&r.ID, &r.Email, &r.Name, &r.Active, &ext, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, 0, err
		}
		if ext.Valid {
			v := ext.String
			r.ExternalID = &v
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// ScimUserByID loads one SCIM user if it is visible to a provider.
func (s *Store) ScimUserByID(ctx context.Context, workspaceID *int, id string) (*ScimUserRecord, error) {
	args := []any{}
	join := ` LEFT JOIN scim_user su ON su.user_id=u.id AND su.workspace_id IS NULL`
	where := ` AND u.is_agent=false AND u.id=`
	if workspaceID != nil {
		args = append(args, *workspaceID)
		join = ` LEFT JOIN scim_user su ON su.user_id=u.id AND su.workspace_id=$1`
		args = append(args, id)
		where = ` AND u.is_agent=false AND u.id=$2 AND (su.id IS NOT NULL OR EXISTS (
			SELECT 1 FROM team_member tm JOIN team t ON t.id=tm.team_id
			WHERE tm.user_id=u.id AND t.workspace_id=$1))`
	} else {
		args = append(args, id)
		where += `$1`
	}
	q := `SELECT u.id,u.email,u.name,CASE WHEN su.id IS NULL THEN u.active ELSE su.active END,
		COALESCE(su.external_id,u.external_id),u.created_at,u.updated_at
		FROM "user" u` + join + ` WHERE 1=1` + where + ` LIMIT 1`
	var r ScimUserRecord
	var ext sql.NullString
	err := s.Pool.QueryRow(ctx, q, args...).Scan(&r.ID, &r.Email, &r.Name, &r.Active, &ext, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if ext.Valid {
		v := ext.String
		r.ExternalID = &v
	}
	return &r, nil
}

// UpsertScimUserLink records a provider's link to an account.
func (s *Store) UpsertScimUserLink(ctx context.Context, workspaceID *int, userID, externalID string, active bool) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		var id int
		var err error
		if workspaceID == nil {
			err = tx.QueryRow(ctx, `SELECT id FROM scim_user WHERE user_id=$1 AND workspace_id IS NULL`, userID).Scan(&id)
		} else {
			err = tx.QueryRow(ctx, `SELECT id FROM scim_user WHERE user_id=$1 AND workspace_id=$2`, userID, *workspaceID).Scan(&id)
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if errors.Is(err, pgx.ErrNoRows) {
			var wid any
			if workspaceID != nil {
				wid = *workspaceID
			}
			_, err = tx.Exec(ctx, `INSERT INTO scim_user(workspace_id,user_id,external_id,active,created_at,updated_at)
				VALUES($1,$2,NULLIF($3,''),$4,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
				wid, userID, externalID, active)
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE scim_user SET external_id=NULLIF($2,''),active=$3,updated_at=CURRENT_TIMESTAMP WHERE id=$1`,
			id, externalID, active)
		return err
	})
}

// UpdateScimUserActive records active state for a provider link and, for the
// instance provider, also updates the account itself.
func (s *Store) UpdateScimUserActive(ctx context.Context, workspaceID *int, userID string, active bool) error {
	if workspaceID == nil {
		if _, err := s.Pool.Exec(ctx, `UPDATE "user" SET active=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1`, userID, active); err != nil {
			return err
		}
	}
	if workspaceID == nil {
		_, err := s.Pool.Exec(ctx, `UPDATE scim_user SET active=$2,updated_at=CURRENT_TIMESTAMP WHERE user_id=$1 AND workspace_id IS NULL`, userID, active)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE scim_user SET active=$3,updated_at=CURRENT_TIMESTAMP WHERE user_id=$1 AND workspace_id=$2`, userID, *workspaceID, active)
	return err
}

// DeleteScimUser removes an account for the instance provider, or removes a
// workspace provider's user links/memberships for a workspace provider.
func (s *Store) DeleteScimUser(ctx context.Context, workspaceID *int, userID string) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		if workspaceID == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM scim_group_member WHERE user_id=$1`, userID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM scim_user WHERE user_id=$1`, userID); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `DELETE FROM "user" WHERE id=$1 AND is_agent=false`, userID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrNotFound
			}
			return nil
		}
		wsID := *workspaceID
		if _, err := tx.Exec(ctx, `DELETE FROM team_member WHERE user_id=$1 AND team_id IN (SELECT id FROM team WHERE workspace_id=$2)`, userID, wsID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM project_member WHERE user_id=$1 AND project_id IN (
			SELECT p.id FROM project p JOIN team t ON t.id=p.team_id WHERE t.workspace_id=$2)`, userID, wsID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM workspace_manager WHERE user_id=$1 AND workspace_id=$2`, userID, wsID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM scim_group_member WHERE user_id=$1 AND group_id IN (
			SELECT id FROM scim_group WHERE workspace_id=$2)`, userID, wsID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM scim_user WHERE user_id=$1 AND workspace_id=$2`, userID, wsID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			// A person who was only a team member (not provisioned) still counts as removed
			// from the provider's surface; report the mismatch as not found only if they were
			// never visible, which the handler checked before calling.
		}
		return nil
	})
}

// ---------------- SCIM groups with filters ----------------

// ListScimGroupsFiltered lists groups scoped to an instance or workspace provider,
// with exact-match filter support and pagination.
func (s *Store) ListScimGroupsFiltered(ctx context.Context, workspaceID *int, attr, value string, startIndex, count int) ([]ScimGroupRow, int, error) {
	if startIndex < 1 {
		startIndex = 1
	}
	if count < 0 {
		count = 0
	}
	if count > 200 {
		count = 200
	}
	args := []any{}
	where := ` WHERE 1=1`
	if workspaceID == nil {
		where += ` AND workspace_id IS NULL`
	} else {
		args = append(args, *workspaceID)
		where += ` AND workspace_id=$1`
	}
	attr = strings.ToLower(strings.TrimSpace(attr))
	if attr != "" && strings.TrimSpace(value) != "" {
		switch attr {
		case "displayname":
			args = append(args, strings.ToLower(strings.TrimSpace(value)))
			where += ` AND lower(display_name)=$` + itoa(len(args))
		case "externalid":
			args = append(args, strings.TrimSpace(value))
			where += ` AND lower(COALESCE(external_id,''))=lower($` + itoa(len(args)) + `)`
		case "id":
			args = append(args, strings.TrimSpace(value))
			where += ` AND id=$` + itoa(len(args))
		}
	}
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM scim_group`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, count, startIndex-1)
	q := `SELECT id,workspace_id,external_id,display_name,created_at,updated_at FROM scim_group` + where +
		` ORDER BY lower(display_name), id LIMIT $` + itoa(len(listArgs)-1) + ` OFFSET $` + itoa(len(listArgs))
	rows, err := s.Pool.Query(ctx, q, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []ScimGroupRow{}
	for rows.Next() {
		var g ScimGroupRow
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.ExternalID, &g.DisplayName, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, 0, err
		}
		g.Members, _ = s.ScimGroupMembers(ctx, g.ID)
		out = append(out, g)
	}
	return out, total, rows.Err()
}

// ScimGroupDisplayNameExists checks for a duplicate group name within a provider.
func (s *Store) ScimGroupDisplayNameExists(ctx context.Context, workspaceID *int, displayName, excludeID string) (bool, error) {
	q := `SELECT count(*) FROM scim_group WHERE lower(display_name)=lower($1)`
	args := []any{strings.TrimSpace(displayName)}
	if workspaceID == nil {
		q += ` AND workspace_id IS NULL`
	} else {
		args = append(args, *workspaceID)
		q += ` AND workspace_id=$2`
	}
	if excludeID != "" {
		args = append(args, excludeID)
		q += ` AND id<>$` + itoa(len(args))
	}
	var n int
	err := s.Pool.QueryRow(ctx, q, args...).Scan(&n)
	return n > 0, err
}
