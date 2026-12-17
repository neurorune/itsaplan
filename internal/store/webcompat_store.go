package store

import (
	"context"
	"time"
)

// AnalyticsStatsMap returns the upstream dashboard summary counters.
func (s *Store) AnalyticsStatsMap(ctx context.Context, projectID int) (map[string]any, error) {
	var open, inProgress, backlog, overdue, unassigned, closed7 int
	err := s.Pool.QueryRow(ctx, `SELECT
		COALESCE(sum(CASE WHEN pc.state_type NOT IN ('completed','canceled') THEN 1 ELSE 0 END),0),
		COALESCE(sum(CASE WHEN pc.state_type='started' THEN 1 ELSE 0 END),0),
		COALESCE(sum(CASE WHEN pc.state_type IN ('backlog','unstarted') THEN 1 ELSE 0 END),0),
		COALESCE(sum(CASE WHEN i.due_date IS NOT NULL AND date(i.due_date) < date('now') AND pc.state_type NOT IN ('completed','canceled') THEN 1 ELSE 0 END),0),
		COALESCE(sum(CASE WHEN i.assignee_user_id IS NULL AND pc.state_type NOT IN ('completed','canceled') THEN 1 ELSE 0 END),0),
		COALESCE(sum(CASE WHEN pc.state_type='completed' AND datetime(i.updated_at) >= datetime('now','-7 days') THEN 1 ELSE 0 END),0)
		FROM issue i JOIN project_column pc ON pc.id=i.column_id
		WHERE i.project_id=$1 AND i.archived_at IS NULL`, projectID).
		Scan(&open, &inProgress, &backlog, &overdue, &unassigned, &closed7)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"open": open, "inProgress": inProgress, "backlog": backlog,
		"overdue": overdue, "unassigned": unassigned, "closedLast7d": closed7,
	}, nil
}

// AnalyticsThroughputWeeks returns created/closed counts grouped by week.
func (s *Store) AnalyticsThroughputWeeks(ctx context.Context, projectID, weeks int) ([]map[string]any, error) {
	if weeks <= 0 || weeks > 52 {
		weeks = 12
	}
	days := weeks * 7
	rows, err := s.Pool.Query(ctx, `WITH RECURSIVE series(d) AS (
			SELECT date('now','-'||(? - 1)||' days')
			UNION ALL SELECT date(d,'+1 day') FROM series WHERE d < date('now'))
		SELECT COALESCE(strftime('%Y-%m-%d', d, 'weekday 1', '-7 days'), date(d)) wk,
			(SELECT count(*) FROM issue i WHERE i.project_id=? AND date(i.created_at)=d),
			(SELECT count(*) FROM issue_status st JOIN issue i ON i.id=st.issue_id
			 WHERE i.project_id=? AND st.state_type='completed' AND date(st.left_at)=d)
		FROM series GROUP BY wk ORDER BY wk`, days, projectID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var wk string
		var created, closed int
		if err := rows.Scan(&wk, &created, &closed); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"week": wk, "created": created, "closed": closed})
	}
	return out, rows.Err()
}

// AnalyticsBreakdown returns a BreakdownItem[] for the requested dimension.
func (s *Store) AnalyticsBreakdown(ctx context.Context, projectID int, by string) ([]map[string]any, error) {
	st, err := s.Stats(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var src []CountByKey
	switch by {
	case "priority":
		src = st.ByPriority
	case "type", "issueType":
		src = st.ByType
	case "assignee":
		src = st.ByAssignee
	case "label":
		src = st.ByLabel
	default:
		src = st.ByState
	}
	out := make([]map[string]any, 0, len(src))
	for _, c := range src {
		name := c.Name
		if name == "" {
			name = c.Key
		}
		out = append(out, map[string]any{
			"key": c.Key, "label": name, "count": c.Count, "color": c.Color,
		})
	}
	return out, nil
}

// AnalyticsPulse returns zero-filled heatmap buckets of the requested shape.
func (s *Store) AnalyticsPulse(ctx context.Context, projectID int, unit string, columns int) ([]map[string]any, error) {
	rows := 7
	step := time.Hour * 24
	if unit == "hour" {
		rows = 24
		step = time.Hour
	} else if unit == "week" {
		rows = 4
		step = 7 * time.Hour * 24
	}
	if columns <= 0 {
		columns = 1
	}
	if columns > 160 {
		columns = 160
	}
	total := columns * rows
	now := time.Now().UTC()
	out := make([]map[string]any, 0, total)
	for i := total - 1; i >= 0; i-- {
		t := now.Add(-time.Duration(i) * step)
		var label string
		switch unit {
		case "hour":
			label = t.Format("2006-01-02 15:04")
		case "week":
			label = t.Format("2006-01-02")
		default:
			label = t.Format("2006-01-02")
		}
		out = append(out, map[string]any{"label": label, "count": 0})
	}
	return out, nil
}

// AnalyticsActivityPage returns a minimal feed page for the activity widget.
func (s *Store) AnalyticsActivityPage(ctx context.Context, projectID, limit int) ([]map[string]any, error) {
	items, err := s.RecentActivity(ctx, projectID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(items))
	for _, a := range items {
		out = append(out, map[string]any{
			"id": a.ID, "issueId": a.IssueID, "kind": a.Kind, "action": a.Action,
			"actorName": a.ActorName, "body": a.Body, "createdAt": a.CreatedAt,
			"payload": a.Payload,
		})
	}
	return out, nil
}
