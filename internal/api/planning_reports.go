package api

import (
	"context"
	"database/sql"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

// ---------------- planning report facts ----------------

const maxBurnupDays = 730

type statusSpan struct {
	state    string
	columnID sql.NullInt64
	entered  time.Time
	left     sql.NullTime
}

// stateAt finds the status stretch covering a moment.
func stateAt(spans []statusSpan, moment time.Time) (string, sql.NullInt64) {
	for _, sp := range spans {
		if sp.entered.After(moment) {
			continue
		}
		if sp.left.Valid && sp.left.Time.Before(moment) {
			continue
		}
		return sp.state, sp.columnID
	}
	return "", sql.NullInt64{}
}

type cycleMembership struct {
	issueID  int
	entered  time.Time
	left     sql.NullTime
	points   float64
	archived sql.NullTime
}

// cycleHistory reads a cycle's issue stretches and the status history of those
// issues, shared by the report's parts.
func (s *Server) cycleHistory(ctx context.Context, cycleID int) ([]cycleMembership, map[int][]statusSpan) {
	memberships := []cycleMembership{}
	rows, err := s.Store.Pool.Query(ctx, `SELECT ic.issue_id,ic.entered_at,ic.left_at,
		COALESCE(i.estimate_points,0),i.archived_at
		FROM issue_cycle ic JOIN issue i ON i.id=ic.issue_id WHERE ic.cycle_id=$1`, cycleID)
	if err == nil {
		for rows.Next() {
			var m cycleMembership
			if rows.Scan(&m.issueID, &m.entered, &m.left, &m.points, &m.archived) == nil {
				memberships = append(memberships, m)
			}
		}
		rows.Close()
	}
	statuses := map[int][]statusSpan{}
	rows, err = s.Store.Pool.Query(ctx, `SELECT s.issue_id,s.state_type,s.column_id,s.entered_at,s.left_at
		FROM issue_status s WHERE s.issue_id IN (SELECT issue_id FROM issue_cycle WHERE cycle_id=$1)
		ORDER BY s.issue_id,s.entered_at,s.id`, cycleID)
	if err == nil {
		for rows.Next() {
			var issueID int
			var sp statusSpan
			if rows.Scan(&issueID, &sp.state, &sp.columnID, &sp.entered, &sp.left) == nil {
				statuses[issueID] = append(statuses[issueID], sp)
			}
		}
		rows.Close()
	}
	return memberships, statuses
}

// cycleReportDays builds the day series: scope, started and completed at the
// end of each day, from the entered-at history.
func (s *Server) cycleReportDays(ctx context.Context, c *store.Cycle) []map[string]any {
	now := time.Now().UTC()
	readEnd := c.EndDate.AddDate(0, 0, 1)
	if c.CompletedAt != nil {
		readEnd = *c.CompletedAt
	}
	if now.Before(readEnd) {
		readEnd = now
	}
	lastDay := readEnd.Add(-time.Nanosecond).Truncate(24 * time.Hour)
	if c.CompletedAt != nil {
		lastDay = c.CompletedAt.UTC().Truncate(24 * time.Hour)
	}
	today := now.Truncate(24 * time.Hour)
	if today.Before(lastDay) {
		lastDay = today
	}
	firstDay := c.StartDate
	if lastDay.Sub(firstDay) > maxBurnupDays*24*time.Hour {
		firstDay = lastDay.AddDate(0, 0, -(maxBurnupDays - 1))
	}
	if lastDay.Before(firstDay) || readEnd.Before(c.StartDate) {
		return []map[string]any{}
	}
	memberships, statuses := s.cycleHistory(ctx, c.ID)
	out := []map[string]any{}
	for day := firstDay; !day.After(lastDay); day = day.AddDate(0, 0, 1) {
		moment := day.AddDate(0, 0, 1)
		if moment.After(readEnd) {
			moment = readEnd
		}
		scope, started, completed := 0, 0, 0
		scopePoints, startedPoints, completedPoints := 0.0, 0.0, 0.0
		for _, m := range memberships {
			if m.entered.After(moment) || (m.left.Valid && m.left.Time.Before(moment)) {
				continue
			}
			state, _ := stateAt(statuses[m.issueID], moment)
			if state == "canceled" {
				continue
			}
			if m.archived.Valid && m.archived.Time.Before(moment) && state != "completed" {
				continue
			}
			scope++
			scopePoints += m.points
			if state == "started" {
				started++
				startedPoints += m.points
			}
			if state == "completed" {
				completed++
				completedPoints += m.points
			}
		}
		out = append(out, map[string]any{
			"date":      day.Format("2006-01-02"),
			"scope":     countMap(scope, scopePoints),
			"started":   countMap(started, startedPoints),
			"completed": countMap(completed, completedPoints),
		})
	}
	return out
}

func countMap(issues int, points float64) map[string]any {
	return map[string]any{"issues": issues, "points": points}
}

// cycleReportIssueChanges lists the issues that joined after the first day and
// those that moved on to another cycle.
func (s *Server) cycleReportIssueChanges(ctx context.Context, c *store.Cycle) (added, moved []map[string]any) {
	rows, err := s.Store.Pool.Query(ctx, `SELECT i.id,p.key,i.sequence_number,i.title,pc.state_type,i.column_id,
		i.estimate_points,ic.entered_at,ic.left_at,tc.id,tc.name
		FROM issue_cycle ic
		JOIN issue i ON i.id=ic.issue_id
		JOIN project p ON p.id=i.project_id
		LEFT JOIN project_column pc ON pc.id=i.column_id
		LEFT JOIN cycle tc ON tc.id=i.cycle_id
		WHERE ic.cycle_id=$1 ORDER BY ic.entered_at,i.id`, c.ID)
	added, moved = []map[string]any{}, []map[string]any{}
	if err != nil {
		return added, moved
	}
	defer rows.Close()
	plannedBefore := c.StartDate.AddDate(0, 0, 1)
	for rows.Next() {
		var id, seq int
		var projectKey, title string
		var state sql.NullString
		var columnID sql.NullInt64
		var points sql.NullFloat64
		var entered time.Time
		var left sql.NullTime
		var toID sql.NullInt64
		var toName sql.NullString
		if rows.Scan(&id, &projectKey, &seq, &title, &state, &columnID, &points, &entered, &left, &toID, &toName) != nil {
			continue
		}
		item := map[string]any{
			"id": id, "projectKey": projectKey, "sequenceNumber": seq, "title": title,
			"stateType": nullStr(state), "columnId": nullInt(columnID), "points": nullFloat(points),
			"enteredAt": entered.UTC().Format(time.RFC3339),
		}
		if !entered.Before(plannedBefore) {
			added = append(added, item)
		}
		if left.Valid && toID.Valid && int(toID.Int64) != c.ID {
			m := map[string]any{}
			for k, v := range item {
				m[k] = v
			}
			m["toCycle"] = map[string]any{"id": toID.Int64, "name": toName.String}
			moved = append(moved, m)
		}
	}
	return added, moved
}

// cycleColumnTimes averages the days completed issues spent in each started
// column, and the cycle time from first started entry to done.
func (s *Server) cycleColumnTimes(ctx context.Context, c *store.Cycle, issues []store.IssueWithMeta) map[string]any {
	out := map[string]any{"cycleTimeDays": nil, "columns": []any{}}
	completedIDs := []int{}
	for _, x := range issues {
		if x.StateType == "completed" {
			completedIDs = append(completedIDs, x.ID)
		}
	}
	if len(completedIDs) == 0 {
		return out
	}
	args := []any{}
	for _, id := range completedIDs {
		args = append(args, id)
	}
	rows, err := s.Store.Pool.Query(ctx, `SELECT issue_id,column_id,state_type,entered_at,left_at
		FROM issue_status WHERE issue_id IN (`+sqlPlaceholders(1, len(completedIDs))+`)
		ORDER BY issue_id,entered_at,id`, args...)
	if err != nil {
		return out
	}
	byIssue := map[int][]statusSpan{}
	for rows.Next() {
		var issueID int
		var sp statusSpan
		if rows.Scan(&issueID, &sp.columnID, &sp.state, &sp.entered, &sp.left) == nil {
			byIssue[issueID] = append(byIssue[issueID], sp)
		}
	}
	rows.Close()
	columnDays := map[int]float64{}
	cycleTotal, measured := 0.0, 0
	for _, spans := range byIssue {
		var doneAt, startAt time.Time
		for _, sp := range spans {
			if sp.state == "completed" && sp.entered.After(doneAt) {
				doneAt = sp.entered
			}
		}
		for _, sp := range spans {
			if sp.state == "started" && sp.entered.Before(doneAt) && (startAt.IsZero() || sp.entered.Before(startAt)) {
				startAt = sp.entered
			}
		}
		if doneAt.IsZero() || startAt.IsZero() || !doneAt.After(startAt) {
			continue
		}
		measured++
		cycleTotal += doneAt.Sub(startAt).Hours() / 24
		for _, sp := range spans {
			if sp.state != "started" || !sp.columnID.Valid || sp.entered.After(doneAt) {
				continue
			}
			from := sp.entered
			if from.Before(startAt) {
				from = startAt
			}
			to := doneAt
			if sp.left.Valid && sp.left.Time.Before(to) {
				to = sp.left.Time
			}
			if to.After(from) {
				columnDays[int(sp.columnID.Int64)] += to.Sub(from).Hours() / 24
			}
		}
	}
	if measured == 0 {
		return out
	}
	columns := []store.ProjectColumn{}
	if c.TeamID != nil {
		projects, _ := s.Store.ProjectsOfTeam(ctx, *c.TeamID)
		for _, p := range projects {
			list, _ := s.Store.Columns(ctx, p.ID)
			columns = append(columns, list...)
		}
	} else {
		columns, _ = s.Store.Columns(ctx, c.ProjectID)
	}
	sort.SliceStable(columns, func(i, j int) bool { return columns[i].Position < columns[j].Position })
	list := []map[string]any{}
	for _, col := range columns {
		days, ok := columnDays[col.ID]
		if !ok {
			continue
		}
		list = append(list, map[string]any{
			"columnId": col.ID, "name": col.Name, "days": round2(days / float64(measured)),
		})
	}
	out["cycleTimeDays"] = round2(cycleTotal / float64(measured))
	out["columns"] = list
	return out
}

// cycleWaitingIssues lists the open issues longest in their started column,
// for a running cycle.
func (s *Server) cycleWaitingIssues(ctx context.Context, c *store.Cycle) []map[string]any {
	out := []map[string]any{}
	if webCycleStatus(c.StartDate, c.EndDate, c.CompletedAt) != "active" {
		return out
	}
	rows, err := s.Store.Pool.Query(ctx, `SELECT i.id,p.key,i.sequence_number,i.title,pc.id,pc.name,s.entered_at
		FROM issue_status s
		JOIN issue i ON i.id=s.issue_id
		JOIN project p ON p.id=i.project_id
		JOIN project_column pc ON pc.id=s.column_id
		WHERE s.left_at IS NULL AND s.state_type='started' AND i.cycle_id=$1 AND i.archived_at IS NULL
		ORDER BY s.entered_at,i.id LIMIT 5`, c.ID)
	if err != nil {
		return out
	}
	defer rows.Close()
	now := time.Now()
	for rows.Next() {
		var id, seq, columnID int
		var projectKey, title, columnName string
		var entered time.Time
		if rows.Scan(&id, &projectKey, &seq, &title, &columnID, &columnName, &entered) != nil {
			continue
		}
		out = append(out, map[string]any{
			"id": id, "projectKey": projectKey, "sequenceNumber": seq, "title": title,
			"columnId": columnID, "columnName": columnName,
			"days": round2(now.Sub(entered).Hours() / 24),
		})
	}
	return out
}

// usualPerPerson averages what each assignee completed in the finished cycles
// before this one, over the cycles in which they had issues.
func (s *Server) usualPerPerson(ctx context.Context, previous []store.Cycle) map[string]map[string]float64 {
	type acc struct {
		points, minutes, issues float64
		n                       int
	}
	all := map[string]*acc{}
	for _, prev := range previous {
		list, _ := s.Store.CycleIssues(ctx, prev.ID)
		per := map[string]*acc{}
		for _, x := range list {
			if x.StateType != "completed" || x.AssigneeUserID == nil {
				continue
			}
			a, ok := per[*x.AssigneeUserID]
			if !ok {
				a = &acc{}
				per[*x.AssigneeUserID] = a
			}
			a.issues++
			if x.EstimatePoints != nil {
				a.points += *x.EstimatePoints
			}
			if x.EstimateMinutes != nil {
				a.minutes += float64(*x.EstimateMinutes)
			}
		}
		for key, a := range per {
			total, ok := all[key]
			if !ok {
				total = &acc{}
				all[key] = total
			}
			total.issues += a.issues
			total.points += a.points
			total.minutes += a.minutes
			total.n++
		}
	}
	out := map[string]map[string]float64{}
	for key, a := range all {
		if a.n == 0 {
			continue
		}
		out[key] = map[string]float64{
			"issues": a.issues / float64(a.n), "points": a.points / float64(a.n), "minutes": a.minutes / float64(a.n),
		}
	}
	return out
}

// previousCycles returns the last finished cycles before a cycle, oldest
// first, limited to `limit`.
func (s *Server) previousCycles(ctx context.Context, c *store.Cycle, limit int) []store.Cycle {
	var list []store.Cycle
	if c.TeamID != nil {
		list, _ = s.Store.TeamCycles(ctx, *c.TeamID, true)
	} else {
		list, _ = s.Store.Cycles(ctx, c.ProjectID, true)
	}
	out := []store.Cycle{}
	for i := len(list) - 1; i >= 0 && len(out) < limit; i-- {
		if list[i].ID != c.ID && list[i].CompletedAt != nil && list[i].EndDate.Before(c.StartDate) {
			out = append([]store.Cycle{list[i]}, out...)
		}
	}
	return out
}

// ---------------- initiative burnup ----------------

type burnupDay struct {
	Date      string
	Scope     int
	Started   int
	Completed int
}

func (s *Server) initiativeBurnup(ctx context.Context, x *store.Initiative, target any) map[string]any {
	createdAt := x.CreatedAt
	start := createdAt
	if x.StartDate != nil && x.StartDate.Before(start) {
		start = *x.StartDate
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	days := int(today.Sub(start.UTC().Truncate(24*time.Hour)).Hours()/24) + 1
	if days < 14 {
		days = 14
	}
	if days > maxBurnupDays {
		days = maxBurnupDays
	}
	first := today.AddDate(0, 0, -(days - 1))
	issueIDs := []int{}
	rows, err := s.Store.Pool.Query(ctx, `SELECT id FROM issue WHERE initiative_id=$1 ORDER BY id`, x.ID)
	if err == nil {
		for rows.Next() {
			var id int
			if rows.Scan(&id) == nil {
				issueIDs = append(issueIDs, id)
			}
		}
		rows.Close()
	}
	series := []burnupDay{}
	if len(issueIDs) > 0 {
		args := []any{}
		for _, id := range issueIDs {
			args = append(args, id)
		}
		rows, err = s.Store.Pool.Query(ctx, `SELECT id,created_at,archived_at FROM issue WHERE id IN (`+sqlPlaceholders(1, len(issueIDs))+`)`, args...)
		type issueSpan struct {
			created  time.Time
			archived sql.NullTime
		}
		issues := map[int]issueSpan{}
		if err == nil {
			for rows.Next() {
				var id int
				var sp issueSpan
				if rows.Scan(&id, &sp.created, &sp.archived) == nil {
					issues[id] = sp
				}
			}
			rows.Close()
		}
		statuses := map[int][]statusSpan{}
		rows, err = s.Store.Pool.Query(ctx, `SELECT issue_id,state_type,entered_at,left_at FROM issue_status
			WHERE issue_id IN (`+sqlPlaceholders(1, len(issueIDs))+`) ORDER BY issue_id,entered_at,id`, args...)
		if err == nil {
			for rows.Next() {
				var issueID int
				var sp statusSpan
				if rows.Scan(&issueID, &sp.state, &sp.entered, &sp.left) == nil {
					statuses[issueID] = append(statuses[issueID], sp)
				}
			}
			rows.Close()
		}
		now := time.Now()
		for day := first; !day.After(today); day = day.AddDate(0, 0, 1) {
			moment := day.AddDate(0, 0, 1)
			if moment.After(now) {
				moment = now
			}
			scope, started, completed := 0, 0, 0
			for id, sp := range issues {
				if sp.created.After(moment) || (sp.archived.Valid && sp.archived.Time.Before(moment)) {
					continue
				}
				state, _ := stateAt(statuses[id], moment)
				if state == "canceled" {
					continue
				}
				scope++
				if state == "started" {
					started++
				}
				if state == "completed" {
					started++
					completed++
				}
			}
			series = append(series, burnupDay{Date: day.Format("2006-01-02"), Scope: scope, Started: started, Completed: completed})
		}
	}
	daysOut := []map[string]any{}
	for _, d := range series {
		daysOut = append(daysOut, map[string]any{"date": d.Date, "scope": d.Scope, "started": d.Started, "completed": d.Completed})
	}
	return map[string]any{
		"days":       daysOut,
		"forecast":   forecastCompletion(series, 4*7),
		"targetDate": target,
	}
}

// forecastCompletion projects a completion date from the closing rate and the
// scope's growth over a window.
func forecastCompletion(days []burnupDay, windowDays int) map[string]any {
	empty := map[string]any{
		"windowDays": 0, "velocityPerDay": 0.0, "scopeGrowthPerDay": 0.0, "remaining": 0,
		"projectedScope": 0, "projectedDate": nil, "optimisticDate": nil, "pessimisticDate": nil,
	}
	if len(days) == 0 {
		return empty
	}
	last := days[len(days)-1]
	startIndex := len(days) - 1 - windowDays
	if startIndex < 0 {
		startIndex = 0
	}
	span := len(days) - 1 - startIndex
	velocity, growth := 0.0, 0.0
	if span > 0 {
		velocity = float64(last.Completed-days[startIndex].Completed) / float64(span)
		growth = float64(last.Scope-days[startIndex].Scope) / float64(span)
	}
	if growth < 0 {
		growth = 0
	}
	remaining := last.Scope - last.Completed
	if remaining < 0 {
		remaining = 0
	}
	var daysToGo *float64
	if velocity > 0 && remaining > 0 {
		d := float64(remaining) / velocity
		daysToGo = &d
	}
	expected := 0
	if daysToGo != nil {
		expected = int(math.Round(growth * *daysToGo))
	}
	lastDate, _ := time.Parse("2006-01-02", last.Date)
	dateAt := func(factor float64) any {
		if daysToGo == nil {
			return nil
		}
		return lastDate.AddDate(0, 0, int(math.Ceil(*daysToGo*factor))).Format("2006-01-02")
	}
	return map[string]any{
		"windowDays": span, "velocityPerDay": round2(velocity), "scopeGrowthPerDay": round2(growth),
		"remaining": remaining, "projectedScope": last.Scope + expected,
		"projectedDate": dateAt(1), "optimisticDate": dateAt(1 - 0.4), "pessimisticDate": dateAt(1 + 0.4),
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func nullStr(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func sqlPlaceholders(from, n int) string {
	parts := make([]string, n)
	for i := 0; i < n; i++ {
		parts[i] = "$" + strconv.Itoa(from+i)
	}
	return strings.Join(parts, ",")
}

func nullInt(v sql.NullInt64) any {
	if v.Valid {
		return v.Int64
	}
	return nil
}

func nullFloat(v sql.NullFloat64) any {
	if v.Valid {
		return v.Float64
	}
	return nil
}
