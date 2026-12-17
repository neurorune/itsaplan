package store

import "context"

// InitiativeLabels lists an initiative's labels by name.
func (s *Store) InitiativeLabels(ctx context.Context, initiativeID int) ([]Label, error) {
	rows, err := s.Pool.Query(ctx, `SELECT l.id,l.project_id,l.group_id,l.name,l.color
		FROM label l JOIN initiative_label il ON il.label_id=l.id
		WHERE il.initiative_id=$1 ORDER BY l.name`, initiativeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Label{}
	for rows.Next() {
		var l Label
		if err := rows.Scan(&l.ID, &l.ProjectID, &l.GroupID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// InitiativesForWorkspace lists every initiative of a workspace's teams,
// whether it is led by a team or by one of its projects.
func (s *Store) InitiativesForWorkspace(ctx context.Context, workspaceID int) ([]Initiative, error) {
	rows, err := s.Pool.Query(ctx, initiativeSelect+` JOIN project p ON p.id=x.project_id
		JOIN team t ON t.id=COALESCE(x.team_id,p.team_id)
		WHERE t.workspace_id=$1 ORDER BY x.position, x.id DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Initiative{}
	for rows.Next() {
		x, err := scanInitiative(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *x)
	}
	return out, rows.Err()
}

// FirstProjectInWorkspace finds where a workspace initiative can be anchored:
// the first project of the team, or of the workspace.
func (s *Store) FirstProjectInWorkspace(ctx context.Context, workspaceID int, teamID *int) (int, error) {
	q := `SELECT p.id FROM project p JOIN team t ON t.id=p.team_id WHERE t.workspace_id=$1`
	args := []any{workspaceID}
	if teamID != nil {
		q += ` AND t.id=$2`
		args = append(args, *teamID)
	}
	q += ` ORDER BY p.id LIMIT 1`
	var id int
	err := s.Pool.QueryRow(ctx, q, args...).Scan(&id)
	return id, err
}

// CycleProgress counts active/finished issues for a cycle.
func (s *Store) CycleProgress(ctx context.Context, cycleID int) (total, completed, canceled int, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE i.archived_at IS NULL OR pc.state_type='completed'),
		count(*) FILTER (WHERE pc.state_type='completed'),
		count(*) FILTER (WHERE pc.state_type='canceled')
		FROM issue i JOIN project_column pc ON pc.id=i.column_id WHERE i.cycle_id=$1`, cycleID).
		Scan(&total, &completed, &canceled)
	return
}
