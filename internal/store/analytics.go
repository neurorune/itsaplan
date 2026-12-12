package store

import (
	"context"
	"time"
)

// CountByKey is a label/count pair used by charts.
type CountByKey struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Count int    `json:"count"`
}

// ProjectStats is the dashboard summary for one project.
type ProjectStats struct {
	Total      int          `json:"total"`
	Open       int          `json:"open"`
	Completed  int          `json:"completed"`
	Overdue    int          `json:"overdue"`
	Unassigned int          `json:"unassigned"`
	ByState    []CountByKey `json:"byState"`
	ByPriority []CountByKey `json:"byPriority"`
	ByAssignee []CountByKey `json:"byAssignee"`
	ByType     []CountByKey `json:"byType"`
	ByLabel    []CountByKey `json:"byLabel"`
}

// Stats computes issue aggregates for a project.
func (s *Store) Stats(ctx context.Context, projectID int) (*ProjectStats, error) {
	st := &ProjectStats{}
	err := s.Pool.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE pc.state_type NOT IN ('completed','canceled')),
		count(*) FILTER (WHERE pc.state_type='completed'),
		count(*) FILTER (WHERE i.due_date < current_date AND pc.state_type NOT IN ('completed','canceled')),
		count(*) FILTER (WHERE i.assignee_user_id IS NULL)
		FROM issue i JOIN project_column pc ON pc.id=i.column_id
		WHERE i.project_id=$1 AND i.archived_at IS NULL`, projectID).
		Scan(&st.Total, &st.Open, &st.Completed, &st.Overdue, &st.Unassigned)
	if err != nil {
		return nil, err
	}
	st.ByState, _ = s.counts(ctx, `SELECT pc.name,pc.name,pc.color,count(*) FROM issue i
		JOIN project_column pc ON pc.id=i.column_id WHERE i.project_id=$1 AND i.archived_at IS NULL
		GROUP BY pc.id,pc.name,pc.color,pc.position ORDER BY pc.position`, projectID)
	st.ByPriority, _ = s.counts(ctx, `SELECT COALESCE(i.priority,'none'),COALESCE(i.priority,'No priority'),
		CASE i.priority WHEN 'urgent' THEN '#f2683c' WHEN 'high' THEN '#f97316' WHEN 'medium' THEN '#eab308' WHEN 'low' THEN '#6b7280' ELSE '#9aa0aa' END,
		count(*) FROM issue i WHERE i.project_id=$1 AND i.archived_at IS NULL GROUP BY i.priority`, projectID)
	st.ByAssignee, _ = s.counts(ctx, `SELECT COALESCE(u.name,'Unassigned'),COALESCE(u.name,'Unassigned'),'#7c5cff',count(*)
		FROM issue i LEFT JOIN "user" u ON u.id=i.assignee_user_id
		WHERE i.project_id=$1 AND i.archived_at IS NULL GROUP BY u.name ORDER BY count(*) DESC LIMIT 12`, projectID)
	st.ByType, _ = s.counts(ctx, `SELECT COALESCE(t.name,'None'),COALESCE(t.name,'None'),COALESCE(t.color,'#9aa0aa'),count(*)
		FROM issue i LEFT JOIN issue_type t ON t.id=i.type_id
		WHERE i.project_id=$1 AND i.archived_at IS NULL GROUP BY t.name,t.color ORDER BY count(*) DESC`, projectID)
	st.ByLabel, _ = s.counts(ctx, `SELECT l.name,l.name,l.color,count(*) FROM issue_label il
		JOIN label l ON l.id=il.label_id JOIN issue i ON i.id=il.issue_id
		WHERE i.project_id=$1 AND i.archived_at IS NULL GROUP BY l.name,l.color ORDER BY count(*) DESC LIMIT 12`, projectID)
	return st, nil
}

func (s *Store) counts(ctx context.Context, q string, args ...any) ([]CountByKey, error) {
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CountByKey{}
	for rows.Next() {
		var c CountByKey
		if err := rows.Scan(&c.Key, &c.Name, &c.Color, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DayCount is a date/value point.
type DayCount struct {
	Day   string  `json:"day"`
	Count int     `json:"count"`
	Value float64 `json:"value"`
}

// Throughput returns completed issues per day for the last n days.
func (s *Store) Throughput(ctx context.Context, projectID, days int) ([]DayCount, error) {
	if days <= 0 {
		days = 30
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT to_char(d::date,'YYYY-MM-DD'), count(s.id)
		FROM generate_series(current_date-($2::int-1), current_date, '1 day') d
		LEFT JOIN issue_status s ON s.left_at::date=d::date AND s.state_type='completed'
		LEFT JOIN issue i ON i.id=s.issue_id AND i.project_id=$1
		WHERE i.id IS NOT NULL OR s.id IS NULL
		GROUP BY d ORDER BY d`, projectID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayCount{}
	for rows.Next() {
		var d DayCount
		if err := rows.Scan(&d.Day, &d.Count); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Burnup returns created and completed cumulative counts per day.
func (s *Store) Burnup(ctx context.Context, projectID, days int) ([]DayCount, error) {
	if days <= 0 {
		days = 30
	}
	rows, err := s.Pool.Query(ctx, `
		WITH series AS (SELECT generate_series(current_date-($2::int-1), current_date, '1 day')::date AS d)
		SELECT to_char(d,'YYYY-MM-DD'),
			(SELECT count(*) FROM issue i WHERE i.project_id=$1 AND i.created_at::date<=d),
			(SELECT count(*) FROM issue i JOIN project_column pc ON pc.id=i.column_id
			 WHERE i.project_id=$1 AND pc.state_type='completed' AND i.updated_at::date<=d)
		FROM series ORDER BY d`, projectID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayCount{}
	for rows.Next() {
		var d DayCount
		var created, completed int
		if err := rows.Scan(&d.Day, &created, &completed); err != nil {
			return nil, err
		}
		d.Count = created
		d.Value = float64(completed)
		out = append(out, d)
	}
	return out, rows.Err()
}

// ActivityHeatmap counts issue activity per day.
func (s *Store) ActivityHeatmap(ctx context.Context, projectID, days int) ([]DayCount, error) {
	rows, err := s.Pool.Query(ctx, `SELECT to_char(a.created_at::date,'YYYY-MM-DD'),count(*)
		FROM issue_activity a JOIN issue i ON i.id=a.issue_id
		WHERE i.project_id=$1 AND a.created_at > now()-($2||' days')::interval
		GROUP BY a.created_at::date ORDER BY 1`, projectID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayCount{}
	for rows.Next() {
		var d DayCount
		if err := rows.Scan(&d.Day, &d.Count); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// HomeCounts summarizes the current user's work.
type HomeCounts struct {
	Assigned  int `json:"assigned"`
	Created   int `json:"created"`
	Watching  int `json:"watching"`
	Overdue   int `json:"overdue"`
	Completed int `json:"completed"`
}

// HomeCounts counts issues relevant to the user across given projects.
func (s *Store) HomeCounts(ctx context.Context, userID string, projectIDs []int) (*HomeCounts, error) {
	var h HomeCounts
	if len(projectIDs) == 0 {
		return &h, nil
	}
	err := s.Pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE i.assignee_user_id=$1 AND pc.state_type NOT IN ('completed','canceled')),
		count(*) FILTER (WHERE i.created_by_user_id=$1 AND pc.state_type NOT IN ('completed','canceled')),
		count(*) FILTER (WHERE EXISTS (SELECT 1 FROM issue_watcher w WHERE w.issue_id=i.id AND w.user_id=$1 AND w.subscribed)),
		count(*) FILTER (WHERE i.due_date<current_date AND pc.state_type NOT IN ('completed','canceled')),
		count(*) FILTER (WHERE i.assignee_user_id=$1 AND pc.state_type='completed')
		FROM issue i JOIN project_column pc ON pc.id=i.column_id
		WHERE i.project_id=ANY($2) AND i.archived_at IS NULL`, userID, projectIDs).Scan(&h.Assigned, &h.Created, &h.Watching, &h.Overdue, &h.Completed)
	return &h, err
}

// AssigneeLoad counts open issues per assignee for workload charts.
func (s *Store) AssigneeLoad(ctx context.Context, projectID int) ([]CountByKey, error) {
	return s.counts(ctx, `SELECT COALESCE(u.name,'Unassigned'),COALESCE(u.name,'Unassigned'),'#7c5cff',count(*)
		FROM issue i JOIN project_column pc ON pc.id=i.column_id LEFT JOIN "user" u ON u.id=i.assignee_user_id
		WHERE i.project_id=$1 AND i.archived_at IS NULL AND pc.state_type NOT IN ('completed','canceled')
		GROUP BY u.name ORDER BY count(*) DESC`, projectID)
}

// RecentActivity returns the latest feed items for a project.
func (s *Store) RecentActivity(ctx context.Context, projectID int, limit int) ([]Activity, error) {
	rows, err := s.Pool.Query(ctx, `SELECT a.id,a.issue_id,a.kind,a.actor_name,a.body,a.action,a.created_at
		FROM issue_activity a JOIN issue i ON i.id=a.issue_id WHERE i.project_id=$1 ORDER BY a.created_at DESC LIMIT $2`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		var a Activity
		if err := rows.Scan(&a.ID, &a.IssueID, &a.Kind, &a.ActorName, &a.Body, &a.Action, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Payload = map[string]any{}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DBTime is exposed for health checks.
func (s *Store) DBTime(ctx context.Context) (time.Time, error) {
	var t time.Time
	err := s.Pool.QueryRow(ctx, `SELECT now()`).Scan(&t)
	return t, err
}
