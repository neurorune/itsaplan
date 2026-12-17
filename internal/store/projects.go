package store

import (
	"context"
	"strings"
	"time"
)

const projectCols = `p.id,p.team_id,p.key,p.name,p.description,p.icon,p.color,p.next_sequence,p.mcp_enabled,p.initiatives_enabled,p.dashboards_enabled,
p.documents_enabled,p.notes_enabled,p.cycles_enabled,p.subtasks_enabled,p.checklists_enabled,p.issue_stats_enabled,
p.points_estimate_enabled,p.time_estimate_enabled,p.time_logging_enabled,p.require_closed_checklists,p.archived_at,p.created_at`

func scanProject(row Scanner) (*Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.TeamID, &p.Key, &p.Name, &p.Description, &p.Icon, &p.Color, &p.NextSequence, &p.MCPEnabled,
		&p.InitiativesEnabled, &p.DashboardsEnabled, &p.DocumentsEnabled, &p.NotesEnabled, &p.CyclesEnabled,
		&p.SubtasksEnabled, &p.ChecklistsEnabled, &p.IssueStatsEnabled, &p.PointsEstimateEnabled,
		&p.TimeEstimateEnabled, &p.TimeLoggingEnabled, &p.RequireClosedChecklists, &p.ArchivedAt, &p.CreatedAt)
	return &p, err
}

// ProjectsForUser lists projects in a workspace. `all` bypasses membership.
func (s *Store) ProjectsForUser(ctx context.Context, workspaceID int, userID string, all bool) ([]Project, error) {
	q := `SELECT ` + projectCols + ` FROM project p
		JOIN team t ON t.id=p.team_id WHERE t.workspace_id=$1 AND p.archived_at IS NULL`
	args := []any{workspaceID}
	if !all {
		q += ` AND (EXISTS (SELECT 1 FROM team_member m WHERE m.team_id=t.id AND m.user_id=$2)
			OR EXISTS (SELECT 1 FROM project_member pm WHERE pm.project_id=p.id AND pm.user_id=$2))`
		args = append(args, userID)
	}
	q += ` ORDER BY p.name`
	rows, err := s.Pool.Query(ctx, q, args...)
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

// ProjectsOfTeam lists a team's projects.
func (s *Store) ProjectsOfTeam(ctx context.Context, teamID int) ([]Project, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+projectCols+` FROM project p WHERE p.team_id=$1 ORDER BY p.id`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// ProjectByID loads a project.
func (s *Store) ProjectByID(ctx context.Context, id int) (*Project, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+projectCols+` FROM project p WHERE p.id=$1`, id), scanProject)
}

// ProjectByKey resolves "KEY" or "team.KEY" inside a workspace.
func (s *Store) ProjectByKey(ctx context.Context, workspaceID int, ref string) (*Project, error) {
	teamSlug, key := "", ref
	if i := strings.LastIndex(ref, "."); i >= 0 {
		teamSlug, key = ref[:i], ref[i+1:]
	}
	if teamSlug != "" {
		p, err := One(s.Pool.QueryRow(ctx, `SELECT `+projectCols+` FROM project p JOIN team t ON t.id=p.team_id
			WHERE t.workspace_id=$1 AND upper(p.key)=upper($2) AND t.slug=$3`, workspaceID, key, teamSlug), scanProject)
		if err == nil {
			return p, nil
		}
	}
	return One(s.Pool.QueryRow(ctx, `SELECT `+projectCols+` FROM project p JOIN team t ON t.id=p.team_id
		WHERE t.workspace_id=$1 AND upper(p.key)=upper($2)`, workspaceID, key), scanProject)
}

// CreateProject inserts a project with default columns, types, and membership.
func (s *Store) CreateProject(ctx context.Context, p *Project, createdBy string) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		if p.NextSequence == 0 {
			p.NextSequence = 1
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO project(team_id,key,name,description,next_sequence,mcp_enabled,initiatives_enabled,
			dashboards_enabled,documents_enabled,notes_enabled,cycles_enabled,subtasks_enabled,checklists_enabled,
			issue_stats_enabled,points_estimate_enabled,time_estimate_enabled,time_logging_enabled,created_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,now())
			RETURNING id,created_at`,
			p.TeamID, strings.ToUpper(p.Key), p.Name, p.Description, p.NextSequence, p.MCPEnabled,
			p.InitiativesEnabled, p.DashboardsEnabled, p.DocumentsEnabled, p.NotesEnabled, p.CyclesEnabled,
			p.SubtasksEnabled, p.ChecklistsEnabled, p.IssueStatsEnabled, p.PointsEstimateEnabled,
			p.TimeEstimateEnabled, p.TimeLoggingEnabled).Scan(&p.ID, &p.CreatedAt); err != nil {
			return err
		}
		cols := []struct {
			name  string
			state string
			color string
		}{
			{"Backlog", "backlog", "#9aa0aa"},
			{"Todo", "unstarted", "#6b7280"},
			{"In Progress", "started", "#eab308"},
			{"Done", "completed", "#22c55e"},
			{"Canceled", "canceled", "#ef4444"},
		}
		for i, c := range cols {
			if _, err := tx.Exec(ctx, `INSERT INTO project_column(project_id,name,state_type,color,position) VALUES($1,$2,$3,$4,$5)`,
				p.ID, c.name, c.state, c.color, i); err != nil {
				return err
			}
		}
		types := []struct {
			name, icon, color string
		}{
			{"Task", "circle", "#6b7280"},
			{"Bug", "bug", "#ef4444"},
			{"Feature", "sparkles", "#8b5cf6"},
			{"Improvement", "arrow-up", "#22c55e"},
		}
		for i, t := range types {
			if _, err := tx.Exec(ctx, `INSERT INTO issue_type(project_id,name,icon,color,is_default,position) VALUES($1,$2,$3,$4,$5,$6)`,
				p.ID, t.name, t.icon, t.color, i == 0, i); err != nil {
				return err
			}
		}
		if createdBy != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO project_member(project_id,user_id,role,source) VALUES($1,$2,'admin','direct')
				ON CONFLICT DO NOTHING`, p.ID, createdBy); err != nil {
				return err
			}
		}
		return nil
	})
}

// UpdateProject saves editable fields.
func (s *Store) UpdateProject(ctx context.Context, p *Project) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project SET name=$2,description=$3,icon=$18,color=$19,mcp_enabled=$4,initiatives_enabled=$5,
		dashboards_enabled=$6,documents_enabled=$7,notes_enabled=$8,cycles_enabled=$9,subtasks_enabled=$10,
		checklists_enabled=$11,issue_stats_enabled=$12,points_estimate_enabled=$13,time_estimate_enabled=$14,
		time_logging_enabled=$15,require_closed_checklists=$16,archived_at=$17 WHERE id=$1`,
		p.ID, p.Name, p.Description, p.MCPEnabled, p.InitiativesEnabled, p.DashboardsEnabled, p.DocumentsEnabled,
		p.NotesEnabled, p.CyclesEnabled, p.SubtasksEnabled, p.ChecklistsEnabled, p.IssueStatsEnabled,
		p.PointsEstimateEnabled, p.TimeEstimateEnabled, p.TimeLoggingEnabled, p.RequireClosedChecklists, p.ArchivedAt, p.Icon, p.Color)
	return err
}

// DeleteProject removes a project.
func (s *Store) DeleteProject(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM project WHERE id=$1`, id)
	return err
}

// ProjectRole returns a user's explicit role on a project.
func (s *Store) ProjectRole(ctx context.Context, projectID int, userID string) string {
	var role string
	s.Pool.QueryRow(ctx, `SELECT role FROM project_member WHERE project_id=$1 AND user_id=$2`, projectID, userID).Scan(&role)
	return role
}

// ProjectMembers lists members with user data.
func (s *Store) ProjectMembers(ctx context.Context, projectID int) ([]struct {
	User
	MemberRole string
	JoinedAt   time.Time
}, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+prefixed("u", userCols)+`, m.role, m.created_at FROM project_member m
		JOIN "user" u ON u.id=m.user_id WHERE m.project_id=$1 ORDER BY m.created_at`, projectID)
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
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.EmailVerified, &u.Image, &u.Username,
			&u.DisplayUsername, &u.Role, &u.Active, &u.IsAgent, &u.PasswordHash,
			&u.LastSeenAt, &u.CreatedAt, &u.UpdatedAt, &role, &joined); err != nil {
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

// UpsertProjectMember adds or updates a member.
func (s *Store) UpsertProjectMember(ctx context.Context, projectID int, userID, role string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO project_member(project_id,user_id,role,source) VALUES($1,$2,$3,'direct')
		ON CONFLICT (project_id,user_id) DO UPDATE SET role=EXCLUDED.role`, projectID, userID, role)
	return err
}

// RemoveProjectMember removes a member.
func (s *Store) RemoveProjectMember(ctx context.Context, projectID int, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM project_member WHERE project_id=$1 AND user_id=$2`, projectID, userID)
	return err
}

// ToggleProjectFavorite flips the star.
func (s *Store) ToggleProjectFavorite(ctx context.Context, projectID int, userID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_member SET is_favorite=NOT is_favorite WHERE project_id=$1 AND user_id=$2`, projectID, userID)
	return err
}

// ---------------- columns ----------------

// Columns lists a project's workflow columns.
func (s *Store) Columns(ctx context.Context, projectID int) ([]ProjectColumn, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,state_type,color,position,wip_limit,wip_mode,auto_assign_user_id
		FROM project_column WHERE project_id=$1 ORDER BY position,id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectColumn
	for rows.Next() {
		var c ProjectColumn
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.Name, &c.StateType, &c.Color, &c.Position, &c.WIPLimit, &c.WIPMode, &c.AutoAssignUserID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ColumnByID loads a column.
func (s *Store) ColumnByID(ctx context.Context, id int) (*ProjectColumn, error) {
	var c ProjectColumn
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,name,state_type,color,position,wip_limit,wip_mode,auto_assign_user_id
		FROM project_column WHERE id=$1`, id).Scan(&c.ID, &c.ProjectID, &c.Name, &c.StateType, &c.Color, &c.Position, &c.WIPLimit, &c.WIPMode, &c.AutoAssignUserID)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CreateColumn inserts a workflow column.
func (s *Store) CreateColumn(ctx context.Context, c *ProjectColumn) error {
	var pos int
	s.Pool.QueryRow(ctx, `SELECT COALESCE(max(position)+1,0) FROM project_column WHERE project_id=$1`, c.ProjectID).Scan(&pos)
	if c.Position == 0 {
		c.Position = pos
	}
	return s.Pool.QueryRow(ctx, `INSERT INTO project_column(project_id,name,state_type,color,position,wip_limit,wip_mode,auto_assign_user_id)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, c.ProjectID, c.Name, c.StateType, c.Color, c.Position, c.WIPLimit, c.WIPMode, c.AutoAssignUserID).Scan(&c.ID)
}

// UpdateColumn saves a column.
func (s *Store) UpdateColumn(ctx context.Context, c *ProjectColumn) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_column SET name=$2,state_type=$3,color=$4,position=$5,wip_limit=$6,wip_mode=$7,auto_assign_user_id=$8 WHERE id=$1`,
		c.ID, c.Name, c.StateType, c.Color, c.Position, c.WIPLimit, c.WIPMode, c.AutoAssignUserID)
	return err
}

// DeleteColumn removes an empty column; issues are moved to fallbackID.
func (s *Store) DeleteColumn(ctx context.Context, id, fallbackID int) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		if _, err := tx.Exec(ctx, `UPDATE issue SET column_id=$2 WHERE column_id=$1`, id, fallbackID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM project_column WHERE id=$1`, id)
		return err
	})
}

// ColumnIssueCount counts non-archived issues in a column.
func (s *Store) ColumnIssueCount(ctx context.Context, columnID int) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM issue WHERE column_id=$1 AND archived_at IS NULL`, columnID).Scan(&n)
	return n, err
}

// ---------------- issue types ----------------

// IssueTypes lists a project's types.
func (s *Store) IssueTypes(ctx context.Context, projectID int) ([]IssueType, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,icon,color,is_default,position FROM issue_type WHERE project_id=$1 ORDER BY position,id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IssueType
	for rows.Next() {
		var t IssueType
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Name, &t.Icon, &t.Color, &t.IsDefault, &t.Position); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DefaultIssueType returns the project's default type id (0 when none).
func (s *Store) DefaultIssueType(ctx context.Context, projectID int) int {
	var id int
	s.Pool.QueryRow(ctx, `SELECT id FROM issue_type WHERE project_id=$1 ORDER BY is_default DESC, position LIMIT 1`, projectID).Scan(&id)
	return id
}

// CreateIssueType inserts a type.
func (s *Store) CreateIssueType(ctx context.Context, t *IssueType) error {
	return s.Pool.QueryRow(ctx, `INSERT INTO issue_type(project_id,name,icon,color,is_default,position) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`,
		t.ProjectID, t.Name, t.Icon, t.Color, t.IsDefault, t.Position).Scan(&t.ID)
}

// UpdateIssueType saves a type.
func (s *Store) UpdateIssueType(ctx context.Context, t *IssueType) error {
	_, err := s.Pool.Exec(ctx, `UPDATE issue_type SET name=$2,icon=$3,color=$4,is_default=$5,position=$6 WHERE id=$1 AND project_id=$7`,
		t.ID, t.Name, t.Icon, t.Color, t.IsDefault, t.Position, t.ProjectID)
	return err
}

// DeleteIssueType removes a type.
func (s *Store) DeleteIssueType(ctx context.Context, projectID, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_type WHERE id=$1 AND project_id=$2`, id, projectID)
	return err
}

// ---------------- labels ----------------

// Labels lists a project's labels.
func (s *Store) Labels(ctx context.Context, projectID int) ([]Label, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,group_id,name,color FROM label WHERE project_id=$1 ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Label
	for rows.Next() {
		var l Label
		if err := rows.Scan(&l.ID, &l.ProjectID, &l.GroupID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// CreateLabel inserts a label.
func (s *Store) CreateLabel(ctx context.Context, l *Label) error {
	return s.Pool.QueryRow(ctx, `INSERT INTO label(project_id,group_id,name,color) VALUES($1,$2,$3,$4) RETURNING id`,
		l.ProjectID, l.GroupID, l.Name, l.Color).Scan(&l.ID)
}

// UpdateLabel saves a label.
func (s *Store) UpdateLabel(ctx context.Context, l *Label) error {
	_, err := s.Pool.Exec(ctx, `UPDATE label SET group_id=$2,name=$3,color=$4 WHERE id=$1`, l.ID, l.GroupID, l.Name, l.Color)
	return err
}

// DeleteLabel removes a label.
func (s *Store) DeleteLabel(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM label WHERE id=$1`, id)
	return err
}

// LabelGroups lists label groups.
func (s *Store) LabelGroups(ctx context.Context, projectID int) ([]LabelGroup, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,color FROM label_group WHERE project_id=$1 ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LabelGroup
	for rows.Next() {
		var g LabelGroup
		if err := rows.Scan(&g.ID, &g.ProjectID, &g.Name, &g.Color); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// CreateLabelGroup inserts a group.
func (s *Store) CreateLabelGroup(ctx context.Context, g *LabelGroup) error {
	return s.Pool.QueryRow(ctx, `INSERT INTO label_group(project_id,name,color) VALUES($1,$2,$3) RETURNING id`,
		g.ProjectID, g.Name, g.Color).Scan(&g.ID)
}

// UpdateLabelGroup saves a group.
func (s *Store) UpdateLabelGroup(ctx context.Context, g *LabelGroup) error {
	_, err := s.Pool.Exec(ctx, `UPDATE label_group SET name=$2,color=$3 WHERE id=$1`, g.ID, g.Name, g.Color)
	return err
}

// DeleteLabelGroup removes a group.
func (s *Store) DeleteLabelGroup(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM label_group WHERE id=$1`, id)
	return err
}
