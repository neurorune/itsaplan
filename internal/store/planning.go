package store

import (
	"context"
	"time"
)

// ---------------- cycles ----------------

const cycleCols = `c.id,COALESCE(c.project_id,0),c.team_id,c.name,c.goal,c.start_date,c.end_date,c.completed_at,c.created_at,c.updated_at`

func scanCycle(row Scanner) (*Cycle, error) {
	var c Cycle
	err := row.Scan(&c.ID, &c.ProjectID, &c.TeamID, &c.Name, &c.Goal, &c.StartDate, &c.EndDate, &c.CompletedAt, &c.CreatedAt, &c.UpdatedAt, &c.Total, &c.Completed)
	return &c, err
}

const cycleSelect = `SELECT ` + cycleCols + `,
	(SELECT count(*) FROM issue i WHERE i.cycle_id=c.id AND i.archived_at IS NULL),
	(SELECT count(*) FROM issue i JOIN project_column pc ON pc.id=i.column_id WHERE i.cycle_id=c.id AND pc.state_type='completed')
	FROM cycle c`

// Cycles lists a project's cycles.
func (s *Store) Cycles(ctx context.Context, projectID int, includeCompleted bool) ([]Cycle, error) {
	q := cycleSelect + ` WHERE c.project_id=$1`
	if !includeCompleted {
		q += ` AND c.completed_at IS NULL`
	}
	q += ` ORDER BY c.start_date ASC, c.id ASC`
	rows, err := s.Pool.Query(ctx, q, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Cycle{}
	for rows.Next() {
		c, err := scanCycle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// TeamCycles lists a team's own cycles.
func (s *Store) TeamCycles(ctx context.Context, teamID int, includeCompleted bool) ([]Cycle, error) {
	q := cycleSelect + ` WHERE c.team_id=$1`
	if !includeCompleted {
		q += ` AND c.completed_at IS NULL`
	}
	q += ` ORDER BY c.start_date ASC, c.id ASC`
	rows, err := s.Pool.Query(ctx, q, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Cycle{}
	for rows.Next() {
		c, err := scanCycle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// TeamRunsTeamCycles reports the team's cycle mode.
func (s *Store) TeamRunsTeamCycles(ctx context.Context, teamID int) bool {
	var on bool
	s.Pool.QueryRow(ctx, `SELECT team_cycles FROM team WHERE id=$1`, teamID).Scan(&on)
	return on
}

// SetTeamCycles stores a team's cycle mode.
func (s *Store) SetTeamCycles(ctx context.Context, teamID int, on bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE team SET team_cycles=$2 WHERE id=$1`, teamID, on)
	return err
}

// CyclesLeavingMode lists unfinished cycles of the mode a switch leaves: a
// team's own cycles when team cycles turn off, else the cycles of its projects.
func (s *Store) CyclesLeavingMode(ctx context.Context, teamID int, switchingToTeam bool) (running, upcoming []Cycle, err error) {
	where := `c.team_id=$1`
	if switchingToTeam {
		where = `c.project_id IN (SELECT id FROM project WHERE team_id=$1)`
	}
	rows, err := s.Pool.Query(ctx, cycleSelect+` WHERE `+where+` AND c.completed_at IS NULL ORDER BY c.start_date, c.id`, teamID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	today := time.Now().UTC().Format("2006-01-02")
	for rows.Next() {
		c, err := scanCycle(rows)
		if err != nil {
			return nil, nil, err
		}
		if c.StartDate.Format("2006-01-02") <= today {
			running = append(running, *c)
		} else {
			upcoming = append(upcoming, *c)
		}
	}
	return running, upcoming, rows.Err()
}

// CycleModePreview counts what switching a team's cycle mode would do.
func (s *Store) CycleModePreview(ctx context.Context, teamID int, switchingToTeam bool) (finishing, deleting, moving int, err error) {
	running, upcoming, err := s.CyclesLeavingMode(ctx, teamID, switchingToTeam)
	if err != nil {
		return 0, 0, 0, err
	}
	for _, c := range running {
		n, _ := s.CycleOpenIssues(ctx, c.ID)
		moving += n
	}
	return len(running), len(upcoming), moving, nil
}

// CycleOpenIssues counts the open issues of a cycle.
func (s *Store) CycleOpenIssues(ctx context.Context, cycleID int) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM issue i JOIN project_column pc ON pc.id=i.column_id
		WHERE i.cycle_id=$1 AND i.archived_at IS NULL AND pc.state_type NOT IN ('completed','canceled')`, cycleID).Scan(&n)
	return n, err
}

// ProjectAndTeamCycles lists a project's cycles and its team's team cycles.
func (s *Store) ProjectAndTeamCycles(ctx context.Context, projectID, teamID int, includeCompleted bool) ([]Cycle, error) {
	out, err := s.Cycles(ctx, projectID, includeCompleted)
	if err != nil {
		return nil, err
	}
	teamCycles, err := s.TeamCycles(ctx, teamID, includeCompleted)
	if err != nil {
		return nil, err
	}
	return append(out, teamCycles...), nil
}

// CycleByID loads a cycle.
func (s *Store) CycleByID(ctx context.Context, id int) (*Cycle, error) {
	return One(s.Pool.QueryRow(ctx, cycleSelect+` WHERE c.id=$1`, id), scanCycle)
}

// CreateCycle inserts a cycle of a project or a team.
func (s *Store) CreateCycle(ctx context.Context, c *Cycle) error {
	var projectID any
	if c.ProjectID > 0 {
		projectID = c.ProjectID
	}
	return s.Pool.QueryRow(ctx, `INSERT INTO cycle(project_id,team_id,name,goal,start_date,end_date,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,now(),now()) RETURNING id,created_at`, projectID, NullInt(c.TeamID), c.Name, c.Goal, c.StartDate, c.EndDate).
		Scan(&c.ID, &c.CreatedAt)
}

// UpdateCycle saves a cycle.
func (s *Store) UpdateCycle(ctx context.Context, c *Cycle) error {
	_, err := s.Pool.Exec(ctx, `UPDATE cycle SET name=$2,goal=$3,start_date=$4,end_date=$5,completed_at=$6,updated_at=now() WHERE id=$1`,
		c.ID, c.Name, c.Goal, c.StartDate, c.EndDate, c.CompletedAt)
	return err
}

// DeleteCycle removes a cycle.
func (s *Store) DeleteCycle(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM cycle WHERE id=$1`, id)
	return err
}

// FinishCycle marks a cycle complete.
func (s *Store) FinishCycle(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE cycle SET completed_at=now(), updated_at=now() WHERE id=$1`, id)
	return err
}

// TransferCycleIssues moves unfinished issues to another cycle (or none).
func (s *Store) TransferCycleIssues(ctx context.Context, from int, to *int) (int, error) {
	var n int64
	err := s.Tx(ctx, func(tx pgxTx) error {
		open := `i.cycle_id=$1 AND i.archived_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM project_column pc WHERE pc.id=i.column_id AND pc.state_type='completed')`
		if _, err := tx.Exec(ctx, `UPDATE issue_cycle SET left_at=now() WHERE left_at IS NULL
			AND issue_id IN (SELECT i.id FROM issue i WHERE `+open+`)`, from); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE issue i SET cycle_id=$2, updated_at=now() WHERE `+open, from, NullInt(to))
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		if to != nil {
			_, err = tx.Exec(ctx, `INSERT INTO issue_cycle(issue_id,cycle_id,entered_at)
				SELECT i.id,$2,now() FROM issue i WHERE i.cycle_id=$2
				AND NOT EXISTS (SELECT 1 FROM issue_cycle ic WHERE ic.issue_id=i.id AND ic.cycle_id=$2 AND ic.left_at IS NULL)`, *to)
		}
		return err
	})
	return int(n), err
}

// CycleVelocity computes completed points per cycle.
type CycleVelocity struct {
	CycleID   int     `json:"cycleId"`
	Name      string  `json:"name"`
	Completed float64 `json:"completed"`
	Total     float64 `json:"total"`
}

// Velocity returns recent cycle throughput.
func (s *Store) Velocity(ctx context.Context, projectID int, limit int) ([]CycleVelocity, error) {
	if limit <= 0 {
		limit = 8
	}
	rows, err := s.Pool.Query(ctx, `SELECT c.id,c.name,
		COALESCE(sum(CASE WHEN pc.state_type='completed' THEN COALESCE(i.estimate_points,1) ELSE 0 END),0),
		COALESCE(sum(COALESCE(i.estimate_points,1)),0)
		FROM cycle c LEFT JOIN issue i ON i.cycle_id=c.id AND i.archived_at IS NULL
		LEFT JOIN project_column pc ON pc.id=i.column_id
		WHERE c.project_id=$1 GROUP BY c.id,c.name,c.start_date ORDER BY c.start_date DESC LIMIT $2`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CycleVelocity
	for rows.Next() {
		var v CycleVelocity
		if err := rows.Scan(&v.CycleID, &v.Name, &v.Completed, &v.Total); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---------------- initiatives ----------------

const initiativeCols = `x.id,x.project_id,x.team_id,x.title,x.description,x.status,x.owner_user_id,x.priority,x.start_date,x.target_date,x.position,x.created_at,x.updated_at`
const initiativeSelect = `SELECT ` + initiativeCols + `,
	(SELECT count(*) FROM issue i WHERE i.initiative_id=x.id AND i.archived_at IS NULL),
	(SELECT count(*) FROM issue i JOIN project_column pc ON pc.id=i.column_id WHERE i.initiative_id=x.id AND pc.state_type='completed')
	FROM initiative x`

func scanInitiative(row Scanner) (*Initiative, error) {
	var i Initiative
	err := row.Scan(&i.ID, &i.ProjectID, &i.TeamID, &i.Title, &i.Description, &i.Status, &i.OwnerUserID, &i.Priority,
		&i.StartDate, &i.TargetDate, &i.Position, &i.CreatedAt, &i.UpdatedAt, &i.Total, &i.Completed)
	return &i, err
}

// Initiatives lists a project's initiatives.
func (s *Store) Initiatives(ctx context.Context, projectID int, status string) ([]Initiative, error) {
	q := initiativeSelect + ` WHERE x.project_id=$1`
	args := []any{projectID}
	if status != "" {
		q += ` AND x.status=$2`
		args = append(args, status)
	}
	q += ` ORDER BY x.position, x.id DESC`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Initiative{}
	for rows.Next() {
		i, err := scanInitiative(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *i)
	}
	return out, rows.Err()
}

// InitiativeByID loads an initiative.
func (s *Store) InitiativeByID(ctx context.Context, id int) (*Initiative, error) {
	return One(s.Pool.QueryRow(ctx, initiativeSelect+` WHERE x.id=$1`, id), scanInitiative)
}

// CreateInitiative inserts an initiative.
func (s *Store) CreateInitiative(ctx context.Context, i *Initiative) error {
	return s.Pool.QueryRow(ctx, `INSERT INTO initiative(project_id,team_id,title,description,status,owner_user_id,priority,start_date,target_date,position,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,COALESCE((SELECT max(position)+1000 FROM initiative WHERE project_id=$1),1000),now(),now())
		RETURNING id,created_at,updated_at`, i.ProjectID, i.TeamID, i.Title, i.Description, i.Status, i.OwnerUserID, i.Priority,
		i.StartDate, i.TargetDate).Scan(&i.ID, &i.CreatedAt, &i.UpdatedAt)
}

// UpdateInitiative saves an initiative.
func (s *Store) UpdateInitiative(ctx context.Context, i *Initiative) error {
	_, err := s.Pool.Exec(ctx, `UPDATE initiative SET title=$2,description=$3,status=$4,owner_user_id=$5,priority=$6,
		start_date=$7,target_date=$8,position=$9,team_id=$10,updated_at=now() WHERE id=$1`,
		i.ID, i.Title, i.Description, i.Status, i.OwnerUserID, i.Priority, i.StartDate, i.TargetDate, i.Position, i.TeamID)
	return err
}

// DeleteInitiative removes an initiative.
func (s *Store) DeleteInitiative(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM initiative WHERE id=$1`, id)
	return err
}

// InitiativeStatusCounts aggregates by status.
func (s *Store) InitiativeStatusCounts(ctx context.Context, projectID int) (map[string]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT status, count(*) FROM initiative WHERE project_id=$1 GROUP BY status`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

// ---------------- saved views ----------------

const viewCols = `id,project_id,name,icon,filters,display,position,is_private,owner_user_id,share_token,share_extended,share_expires_at,created_at`

func scanView(row Scanner) (*View, error) {
	var v View
	var filters, display []byte
	err := row.Scan(&v.ID, &v.ProjectID, &v.Name, &v.Icon, &filters, &display, &v.Position, &v.IsPrivate,
		&v.OwnerUserID, &v.ShareToken, &v.ShareExtended, &v.ShareExpiresAt, &v.CreatedAt)
	if err != nil {
		return nil, err
	}
	v.Filters = map[string]any{}
	v.Display = map[string]any{}
	DecodeJSON(filters, &v.Filters)
	DecodeJSON(display, &v.Display)
	return &v, nil
}

// Views lists saved views visible to a user.
func (s *Store) Views(ctx context.Context, projectID int, userID string) ([]View, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+viewCols+` FROM project_view
		WHERE project_id=$1 AND (is_private=false OR owner_user_id=$2) ORDER BY position,id`, projectID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []View{}
	for rows.Next() {
		v, err := scanView(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

// ViewByID loads a view.
func (s *Store) ViewByID(ctx context.Context, id int) (*View, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+viewCols+` FROM project_view WHERE id=$1`, id), scanView)
}

// ViewByShareToken loads a shared view: a private view has no public link,
// and an expired one is closed.
func (s *Store) ViewByShareToken(ctx context.Context, token string) (*View, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+viewCols+` FROM project_view
		WHERE share_token::text=$1 AND is_private=false
		  AND (share_expires_at IS NULL OR share_expires_at>now())`, token), scanView)
}

// CreateView inserts a saved view.
func (s *Store) CreateView(ctx context.Context, v *View) error {
	if v.Filters == nil {
		v.Filters = map[string]any{}
	}
	if v.Display == nil {
		v.Display = map[string]any{}
	}
	return s.Pool.QueryRow(ctx, `INSERT INTO project_view(project_id,name,icon,filters,display,position,is_private,owner_user_id,created_at)
		VALUES($1,$2,$3,$4,$5,COALESCE((SELECT max(position)+1000 FROM project_view WHERE project_id=$1),1000),$6,$7,now())
		RETURNING id,position,created_at`, v.ProjectID, v.Name, v.Icon, JSON(v.Filters), JSON(v.Display), v.IsPrivate, v.OwnerUserID).
		Scan(&v.ID, &v.Position, &v.CreatedAt)
}

// UpdateView saves a view.
func (s *Store) UpdateView(ctx context.Context, v *View) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_view SET name=$2,icon=$3,filters=$4,display=$5,position=$6,is_private=$7 WHERE id=$1`,
		v.ID, v.Name, v.Icon, JSON(v.Filters), JSON(v.Display), v.Position, v.IsPrivate)
	return err
}

// DeleteView removes a view.
func (s *Store) DeleteView(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM project_view WHERE id=$1`, id)
	return err
}

// ShareView sets or clears a view's public link. Clearing it also resets what
// the link exposed and when it expired.
func (s *Store) ShareView(ctx context.Context, id int, token *string, extended bool, expiresAt *time.Time) error {
	if token == nil {
		_, err := s.Pool.Exec(ctx, `UPDATE project_view SET share_token=NULL,share_extended=false,share_expires_at=NULL WHERE id=$1`, id)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE project_view SET share_token=$2,share_extended=$3,share_expires_at=$4 WHERE id=$1`,
		id, token, extended, expiresAt)
	return err
}

// ViewResponseMap enriches a view with the caller's favorite/hidden flags.
func (s *Store) ViewResponseMap(ctx context.Context, v *View, userID string) map[string]any {
	favorite, hidden := false, false
	if userID != "" {
		_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(is_favorite,false),COALESCE(is_hidden,false)
			FROM project_view_preference WHERE view_id=$1 AND user_id=$2`, v.ID, userID).Scan(&favorite, &hidden)
	}
	return map[string]any{
		"id": v.ID, "projectId": v.ProjectID, "name": v.Name, "icon": v.Icon,
		"filters": v.Filters, "display": v.Display, "position": v.Position,
		"isPrivate": v.IsPrivate, "ownerUserId": v.OwnerUserID, "shareToken": v.ShareToken,
		"favorite": favorite, "hidden": hidden, "createdAt": v.CreatedAt,
	}
}

// ---------------- custom fields ----------------

// CustomFields lists a project's fields with options.
func (s *Store) CustomFields(ctx context.Context, projectID int) ([]CustomField, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,issue_type_id,name,field_type,show_in_body,position
		FROM custom_field WHERE project_id=$1 ORDER BY position,id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CustomField
	for rows.Next() {
		var f CustomField
		if err := rows.Scan(&f.ID, &f.ProjectID, &f.IssueTypeID, &f.Name, &f.FieldType, &f.ShowInBody, &f.Position); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	orows, err := s.Pool.Query(ctx, `SELECT o.id,o.field_id,o.value,o.color FROM custom_field_option o
		JOIN custom_field f ON f.id=o.field_id WHERE f.project_id=$1 ORDER BY o.position,o.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer orows.Close()
	idx := map[int]int{}
	for i := range out {
		idx[out[i].ID] = i
	}
	for orows.Next() {
		var id, fieldID int
		var o CustomFieldOption
		if err := orows.Scan(&id, &fieldID, &o.Value, &o.Color); err != nil {
			return nil, err
		}
		o.ID = id
		if i, ok := idx[fieldID]; ok {
			out[i].Options = append(out[i].Options, o)
		}
	}
	return out, orows.Err()
}

// CustomFieldsMaps lists fields in the upstream response shape.
func (s *Store) CustomFieldsMaps(ctx context.Context, projectID int, issueTypeID *int) ([]map[string]any, error) {
	q := `SELECT id,project_id,issue_type_id,name,field_type,member_scope,show_in_body,position
		FROM custom_field WHERE project_id=$1`
	args := []any{projectID}
	if issueTypeID != nil {
		q += ` AND (issue_type_id IS NULL OR issue_type_id=$2)`
		args = append(args, *issueTypeID)
	} else {
		q += ` AND issue_type_id IS NULL`
	}
	q += ` ORDER BY position,id`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	fields := []CustomField{}
	scopes := map[int]*string{}
	for rows.Next() {
		var f CustomField
		var scope *string
		if err := rows.Scan(&f.ID, &f.ProjectID, &f.IssueTypeID, &f.Name, &f.FieldType, &scope, &f.ShowInBody, &f.Position); err != nil {
			rows.Close()
			return nil, err
		}
		fields = append(fields, f)
		scopes[f.ID] = scope
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return []map[string]any{}, nil
	}
	orows, err := s.Pool.Query(ctx, `SELECT o.id,o.field_id,o.value,o.color FROM custom_field_option o
		JOIN custom_field f ON f.id=o.field_id WHERE f.project_id=$1 ORDER BY o.position,o.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer orows.Close()
	idx := map[int]int{}
	for i := range fields {
		idx[fields[i].ID] = i
	}
	for orows.Next() {
		var id, fieldID int
		var o CustomFieldOption
		if err := orows.Scan(&id, &fieldID, &o.Value, &o.Color); err != nil {
			return nil, err
		}
		o.ID = id
		if i, ok := idx[fieldID]; ok {
			fields[i].Options = append(fields[i].Options, o)
		}
	}
	if err := orows.Err(); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, f := range fields {
		var scope any
		if sc := scopes[f.ID]; sc != nil && *sc != "" {
			scope = *sc
		}
		opts := []map[string]any{}
		for i, o := range f.Options {
			opts = append(opts, map[string]any{"id": o.ID, "value": o.Value, "color": o.Color, "position": i})
		}
		out = append(out, map[string]any{
			"id": f.ID, "projectId": f.ProjectID, "issueTypeId": f.IssueTypeID,
			"name": f.Name, "fieldType": f.FieldType, "memberScope": scope,
			"showInBody": f.ShowInBody, "position": f.Position, "options": opts,
		})
	}
	return out, nil
}

// CreateCustomField inserts a field and its options.
func (s *Store) CreateCustomField(ctx context.Context, f *CustomField) error {
	if err := s.Pool.QueryRow(ctx, `INSERT INTO custom_field(project_id,issue_type_id,name,field_type,show_in_body,position)
		VALUES($1,$2,$3,$4,$5,COALESCE((SELECT max(position)+1 FROM custom_field WHERE project_id=$1),0)) RETURNING id`,
		f.ProjectID, f.IssueTypeID, f.Name, f.FieldType, f.ShowInBody).Scan(&f.ID); err != nil {
		return err
	}
	for i, o := range f.Options {
		if _, err := s.Pool.Exec(ctx, `INSERT INTO custom_field_option(field_id,value,color,position) VALUES($1,$2,$3,$4)`,
			f.ID, o.Value, o.Color, i); err != nil {
			return err
		}
	}
	return nil
}

// UpdateCustomField saves a field and replaces its options.
func (s *Store) UpdateCustomField(ctx context.Context, f *CustomField) error {
	if _, err := s.Pool.Exec(ctx, `UPDATE custom_field SET name=$2,field_type=$3,show_in_body=$4,position=$5 WHERE id=$1`,
		f.ID, f.Name, f.FieldType, f.ShowInBody, f.Position); err != nil {
		return err
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM custom_field_option WHERE field_id=$1`, f.ID); err != nil {
		return err
	}
	for i, o := range f.Options {
		if _, err := s.Pool.Exec(ctx, `INSERT INTO custom_field_option(field_id,value,color,position) VALUES($1,$2,$3,$4)`,
			f.ID, o.Value, o.Color, i); err != nil {
			return err
		}
	}
	return nil
}

// DeleteCustomField removes a field.
func (s *Store) DeleteCustomField(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM custom_field WHERE id=$1`, id)
	return err
}

// IssueFieldValues returns field values keyed by field id.
func (s *Store) IssueFieldValues(ctx context.Context, issueID int) (map[int]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT field_id,value_text,value_number,value_bool,value_date,value_datetime,value_datetime_end,value_user_id
		FROM issue_field_value WHERE issue_id=$1`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]map[string]any{}
	for rows.Next() {
		var fieldID int
		var text, userID *string
		var num *float64
		var b *bool
		var d, dt, dtEnd *time.Time
		if err := rows.Scan(&fieldID, &text, &num, &b, &d, &dt, &dtEnd, &userID); err != nil {
			return nil, err
		}
		out[fieldID] = map[string]any{"text": text, "number": num, "bool": b, "date": d, "datetime": dt, "datetimeEnd": dtEnd, "userId": userID}
	}
	return out, rows.Err()
}

// SetIssueFieldValue upserts a typed value.
func (s *Store) SetIssueFieldValue(ctx context.Context, issueID, fieldID int, value map[string]any) error {
	getS := func(k string) *string {
		if v, ok := value[k].(string); ok {
			return &v
		}
		return nil
	}
	var num *float64
	if v, ok := value["number"].(float64); ok {
		num = &v
	}
	var b *bool
	if v, ok := value["bool"].(bool); ok {
		b = &v
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO issue_field_value(issue_id,field_id,value_text,value_number,value_bool,value_date,value_datetime,value_user_id)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (issue_id,field_id) DO UPDATE SET value_text=EXCLUDED.value_text,value_number=EXCLUDED.value_number,
		value_bool=EXCLUDED.value_bool,value_date=EXCLUDED.value_date,value_datetime=EXCLUDED.value_datetime,value_user_id=EXCLUDED.value_user_id`,
		issueID, fieldID, getS("text"), num, b, getS("date"), getS("datetime"), getS("userId"))
	return err
}

// ---------------- dashboards ----------------

// Dashboards lists a project's dashboards.
func (s *Store) Dashboards(ctx context.Context, projectID int) ([]Dashboard, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,icon,layout,position,created_at FROM project_dashboard
		WHERE project_id=$1 ORDER BY position,id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Dashboard{}
	for rows.Next() {
		var d Dashboard
		var layout []byte
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.Name, &d.Icon, &layout, &d.Position, &d.CreatedAt); err != nil {
			return nil, err
		}
		d.Layout = []map[string]any{}
		DecodeJSON(layout, &d.Layout)
		out = append(out, d)
	}
	return out, rows.Err()
}

// DashboardByID loads a dashboard.
func (s *Store) DashboardByID(ctx context.Context, id int) (*Dashboard, error) {
	var d Dashboard
	var layout []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,name,icon,layout,position,created_at FROM project_dashboard WHERE id=$1`, id).
		Scan(&d.ID, &d.ProjectID, &d.Name, &d.Icon, &layout, &d.Position, &d.CreatedAt)
	if err != nil {
		return nil, err
	}
	d.Layout = []map[string]any{}
	DecodeJSON(layout, &d.Layout)
	return &d, nil
}

// CreateDashboard inserts a dashboard.
func (s *Store) CreateDashboard(ctx context.Context, d *Dashboard) error {
	if d.Layout == nil {
		d.Layout = []map[string]any{}
	}
	return s.Pool.QueryRow(ctx, `INSERT INTO project_dashboard(project_id,name,icon,layout,position,created_at)
		VALUES($1,$2,$3,$4,COALESCE((SELECT max(position)+1 FROM project_dashboard WHERE project_id=$1),0),now())
		RETURNING id,position,created_at`, d.ProjectID, d.Name, d.Icon, JSON(d.Layout)).Scan(&d.ID, &d.Position, &d.CreatedAt)
}

// UpdateDashboard saves a dashboard.
func (s *Store) UpdateDashboard(ctx context.Context, d *Dashboard) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_dashboard SET name=$2,icon=$3,layout=$4,position=$5 WHERE id=$1`,
		d.ID, d.Name, d.Icon, JSON(d.Layout), d.Position)
	return err
}

// DeleteDashboard removes a dashboard.
func (s *Store) DeleteDashboard(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM project_dashboard WHERE id=$1`, id)
	return err
}

// ---------------- initiative extras ----------------

// ToggleInitiativeFavorite flips a user's favorite.
func (s *Store) ToggleInitiativeFavorite(ctx context.Context, initiativeID int, userID string) (bool, error) {
	var exists bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM initiative_favorite WHERE initiative_id=$1 AND user_id=$2)`,
		initiativeID, userID).Scan(&exists); err != nil {
		return false, err
	}
	if exists {
		_, err := s.Pool.Exec(ctx, `DELETE FROM initiative_favorite WHERE initiative_id=$1 AND user_id=$2`, initiativeID, userID)
		return false, err
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO initiative_favorite(initiative_id,user_id) VALUES($1,$2)`, initiativeID, userID)
	return true, err
}

// InitiativeFavoriteIDs lists favorites for a user within a project.
func (s *Store) InitiativeFavoriteIDs(ctx context.Context, projectID int, userID string) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT f.initiative_id FROM initiative_favorite f
		JOIN initiative i ON i.id=f.initiative_id WHERE i.project_id=$1 AND f.user_id=$2 ORDER BY f.created_at DESC`, projectID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// InitiativeFeed lists comments on an initiative.
func (s *Store) InitiativeFeed(ctx context.Context, initiativeID int) ([]Activity, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,issue_id,initiative_id,kind,reply_to_id,actor_user_id,actor_name,actor_source,
		body,action,payload,edited_at,created_at FROM issue_activity WHERE initiative_id=$1 ORDER BY created_at,id`, initiativeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		var a Activity
		var payload []byte
		if err := rows.Scan(&a.ID, &a.IssueID, &a.InitiativeID, &a.Kind, &a.ReplyToID, &a.ActorUserID, &a.ActorName,
			&a.ActorSource, &a.Body, &a.Action, &payload, &a.EditedAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Payload = map[string]any{}
		DecodeJSON(payload, &a.Payload)
		out = append(out, a)
	}
	return out, rows.Err()
}

// InitiativeIssues lists work items linked to an initiative.
func (s *Store) InitiativeIssues(ctx context.Context, initiativeID int) ([]IssueWithMeta, error) {
	rows, err := s.Pool.Query(ctx, `SELECT i.project_id, i.id FROM issue i WHERE i.initiative_id=$1 AND i.archived_at IS NULL ORDER BY i.position`, initiativeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var pid, id int
		if err := rows.Scan(&pid, &id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	out := []IssueWithMeta{}
	for _, id := range ids {
		if x, err := s.IssueByID(ctx, id); err == nil {
			out = append(out, *x)
		}
	}
	return out, nil
}

// InitiativeAttachments lists uploaded files.
func (s *Store) InitiativeAttachments(ctx context.Context, initiativeID int) ([]Attachment, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,public_id::text,initiative_id,filename,content_type,size_bytes,created_at
		FROM initiative_attachment WHERE initiative_id=$1 ORDER BY id`, initiativeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.PublicID, &a.IssueID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.SetURL(initiativeAttachmentURL(a.PublicID))
		out = append(out, a)
	}
	return out, rows.Err()
}

// initiativeAttachmentURL is the no-auth raw link for an initiative file.
func initiativeAttachmentURL(publicID string) string {
	if publicID == "" {
		return ""
	}
	return "/initiative-attachments/" + publicID + "/raw"
}

// CreateInitiativeAttachment records an upload.
func (s *Store) CreateInitiativeAttachment(ctx context.Context, initiativeID int, key, filename, ct string, size int64) (*Attachment, error) {
	var a Attachment
	err := s.Pool.QueryRow(ctx, `INSERT INTO initiative_attachment(initiative_id,storage_key,filename,content_type,size_bytes)
		VALUES($1,$2,$3,$4,$5) RETURNING id,public_id::text,initiative_id,filename,content_type,size_bytes,created_at`,
		initiativeID, key, filename, ct, size).Scan(&a.ID, &a.PublicID, &a.IssueID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt)
	a.SetURL(initiativeAttachmentURL(a.PublicID))
	return &a, err
}

// InitiativeAttachmentByPublicID loads an upload.
func (s *Store) InitiativeAttachmentByPublicID(ctx context.Context, publicID string) (*Attachment, string, error) {
	var a Attachment
	var key string
	err := s.Pool.QueryRow(ctx, `SELECT id,public_id::text,initiative_id,storage_key,filename,content_type,size_bytes,created_at
		FROM initiative_attachment WHERE public_id::text=$1`, publicID).
		Scan(&a.ID, &a.PublicID, &a.IssueID, &key, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt)
	a.SetURL(initiativeAttachmentURL(a.PublicID))
	return &a, key, err
}

// DeleteInitiativeAttachment removes an upload.
func (s *Store) DeleteInitiativeAttachment(ctx context.Context, publicID string) (string, error) {
	var key string
	err := s.Pool.QueryRow(ctx, `DELETE FROM initiative_attachment WHERE public_id::text=$1 RETURNING storage_key`, publicID).Scan(&key)
	return key, err
}

// CycleIssues lists the issues in a cycle.
func (s *Store) CycleIssues(ctx context.Context, cycleID int) ([]IssueWithMeta, error) {
	c, err := s.CycleByID(ctx, cycleID)
	if err != nil {
		return nil, err
	}
	id := cycleID
	if c.TeamID != nil {
		projects, _ := s.ProjectsOfTeam(ctx, *c.TeamID)
		out := []IssueWithMeta{}
		for _, p := range projects {
			list, _ := s.ListIssues(ctx, IssueFilter{ProjectID: p.ID, CycleID: &id, Limit: 500})
			out = append(out, list...)
		}
		return out, nil
	}
	return s.ListIssues(ctx, IssueFilter{ProjectID: c.ProjectID, CycleID: &id, Limit: 500})
}

// DashboardStats returns a compact bundle for a dashboard view.
func (s *Store) DashboardStats(ctx context.Context, projectID int) (map[string]any, error) {
	st, err := s.Stats(ctx, projectID)
	if err != nil {
		return nil, err
	}
	velocity, _ := s.Velocity(ctx, projectID, 8)
	throughput, _ := s.Throughput(ctx, projectID, 30)
	return map[string]any{"stats": st, "velocity": velocity, "throughput": throughput}, nil
}

// ReorderDashboards stores dashboard ordering.
func (s *Store) ReorderDashboards(ctx context.Context, projectID int, ids []int) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		for i, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE project_dashboard SET position=$3 WHERE id=$1 AND project_id=$2`, id, projectID, i); err != nil {
				return err
			}
		}
		return nil
	})
}
