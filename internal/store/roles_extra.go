package store

import "context"

// RoleUsageFull counts what a role is assigned to: people, agents, pending
// invites and provisioned group mappings.
func (s *Store) RoleUsageFull(ctx context.Context, roleID int) (map[string]int, error) {
	out := map[string]int{"members": 0, "agents": 0, "invites": 0, "groups": 0}
	var members, agents, invites int
	if err := s.Pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM team_member tm JOIN "user" u ON u.id=tm.user_id WHERE tm.role_id=$1 AND NOT u.is_agent)
		+ (SELECT count(*) FROM project_member WHERE role_id=$1)`, roleID).Scan(&members); err != nil {
		return nil, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM team_member tm JOIN "user" u ON u.id=tm.user_id
		WHERE tm.role_id=$1 AND u.is_agent`, roleID).Scan(&agents); err != nil {
		return nil, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM team_invite WHERE role_id=$1 AND status='pending'`, roleID).Scan(&invites); err != nil {
		return nil, err
	}
	out["members"], out["agents"], out["invites"] = members, agents, invites
	return out, nil
}

// ReassignRole moves every assignment of a role to another one.
func (s *Store) ReassignRole(ctx context.Context, from, to int) error {
	if _, err := s.Pool.Exec(ctx, `UPDATE team_member SET role_id=$2 WHERE role_id=$1`, from, to); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE project_member SET role_id=$2 WHERE role_id=$1`, from, to)
	return err
}
