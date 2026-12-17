package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ---------------- custom fields ----------------

func (s *Store) customFieldsQuery(ctx context.Context, projectID int, issueTypeID *int) ([]CustomField, error) {
	q := `SELECT id,project_id,issue_type_id,name,field_type,show_in_body,position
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
	defer rows.Close()
	out := []CustomField{}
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
	orows, err := s.Pool.Query(ctx, `SELECT o.id,o.field_id,o.value,o.color,o.position FROM custom_field_option o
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
		var id, fieldID, pos int
		var o CustomFieldOption
		if err := orows.Scan(&id, &fieldID, &o.Value, &o.Color, &pos); err != nil {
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
	fields, err := s.customFieldsQuery(ctx, projectID, issueTypeID)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, f := range fields {
		var scope any
		var scopeStr sql.NullString
		_ = s.Pool.QueryRow(ctx, `SELECT member_scope FROM custom_field WHERE id=$1`, f.ID).Scan(&scopeStr)
		if scopeStr.Valid && scopeStr.String != "" {
			scope = scopeStr.String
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

// CustomFieldMap loads one field in the upstream response shape.
func (s *Store) CustomFieldMap(ctx context.Context, projectID, id int) (map[string]any, error) {
	var f CustomField
	var scopeStr sql.NullString
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,issue_type_id,name,field_type,show_in_body,position,member_scope
		FROM custom_field WHERE project_id=$1 AND id=$2`, projectID, id).
		Scan(&f.ID, &f.ProjectID, &f.IssueTypeID, &f.Name, &f.FieldType, &f.ShowInBody, &f.Position, &scopeStr)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,value,color FROM custom_field_option WHERE field_id=$1 ORDER BY position,id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	opts := []map[string]any{}
	pos := 0
	for rows.Next() {
		var oid int
		var val, color string
		if err := rows.Scan(&oid, &val, &color); err != nil {
			return nil, err
		}
		opts = append(opts, map[string]any{"id": oid, "value": val, "color": color, "position": pos})
		pos++
	}
	var scope any
	if scopeStr.Valid && scopeStr.String != "" {
		scope = scopeStr.String
	}
	return map[string]any{
		"id": f.ID, "projectId": f.ProjectID, "issueTypeId": f.IssueTypeID,
		"name": f.Name, "fieldType": f.FieldType, "memberScope": scope,
		"showInBody": f.ShowInBody, "position": f.Position, "options": opts,
	}, rows.Err()
}

// CreateCustomFieldInput inserts a field from a decoded JSON object.
func (s *Store) CreateCustomFieldInput(ctx context.Context, projectID int, in map[string]any) (int, error) {
	name, _ := in["name"].(string)
	fieldType, _ := in["fieldType"].(string)
	if fieldType == "" {
		fieldType = "text"
	}
	showInBody, _ := in["showInBody"].(bool)
	var issueTypeID any
	if v := in["issueTypeId"]; v != nil {
		if n, ok := v.(float64); ok && n > 0 {
			issueTypeID = int(n)
		}
	}
	scope, _ := in["memberScope"].(string)
	var scopeVal any
	if scope != "" {
		scopeVal = scope
	}
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO custom_field(project_id,issue_type_id,name,field_type,member_scope,show_in_body,position)
		VALUES($1,$2,$3,$4,$5,$6,COALESCE((SELECT max(position)+1 FROM custom_field WHERE project_id=$1),0)) RETURNING id`,
		projectID, issueTypeID, name, fieldType, scopeVal, showInBody).Scan(&id)
	if err != nil {
		return 0, err
	}
	if arr, ok := in["options"].([]any); ok {
		for i, raw := range arr {
			value := ""
			color := "#9aa0aa"
			switch o := raw.(type) {
			case string:
				value = o
			case map[string]any:
				value, _ = o["value"].(string)
				if c, ok := o["color"].(string); ok && c != "" {
					color = c
				}
			}
			if strings.TrimSpace(value) == "" {
				continue
			}
			if _, err := s.Pool.Exec(ctx, `INSERT INTO custom_field_option(field_id,value,color,position) VALUES($1,$2,$3,$4)`,
				id, value, color, i); err != nil {
				return 0, err
			}
		}
	}
	return id, nil
}

// UpdateCustomFieldInput updates field metadata and its option list.
func (s *Store) UpdateCustomFieldInput(ctx context.Context, projectID, id int, in map[string]any) error {
	var oldType string
	var oldName, oldScope sql.NullString
	var oldShow bool
	var oldPos int
	err := s.Pool.QueryRow(ctx, `SELECT field_type,name,member_scope,show_in_body,position FROM custom_field WHERE project_id=$1 AND id=$2`,
		projectID, id).Scan(&oldType, &oldName, &oldScope, &oldShow, &oldPos)
	if err != nil {
		return ErrNotFound
	}
	fieldType := oldType
	if v, ok := in["fieldType"].(string); ok && v != "" {
		fieldType = v
	}
	name := oldName.String
	if v, ok := in["name"].(string); ok && v != "" {
		name = v
	}
	show := oldShow
	if v, ok := in["showInBody"].(bool); ok {
		show = v
	}
	scope := oldScope
	if v, ok := in["memberScope"]; ok {
		if v == nil {
			scope = sql.NullString{}
		} else if s, ok := v.(string); ok {
			scope = sql.NullString{String: s, Valid: true}
		}
	}
	var issueTypeID any
	if v, ok := in["issueTypeId"]; ok {
		if v == nil {
			issueTypeID = nil
		} else if n, ok := v.(float64); ok && n > 0 {
			issueTypeID = int(n)
		}
	} else {
		var cur sql.NullInt64
		_ = s.Pool.QueryRow(ctx, `SELECT issue_type_id FROM custom_field WHERE id=$1`, id).Scan(&cur)
		if cur.Valid {
			issueTypeID = int(cur.Int64)
		}
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE custom_field SET name=$2,field_type=$3,issue_type_id=$4,member_scope=$5,show_in_body=$6 WHERE id=$1`,
		id, name, fieldType, issueTypeID, NullStr(func() *string {
			if scope.Valid {
				v := scope.String
				return &v
			}
			return nil
		}()), show); err != nil {
		return err
	}
	if fieldType != oldType {
		if _, err := s.Pool.Exec(ctx, `DELETE FROM issue_field_value WHERE field_id=$1`, id); err != nil {
			return err
		}
	}
	if arr, ok := in["options"].([]any); ok {
		keep := map[int]bool{}
		for i, raw := range arr {
			switch o := raw.(type) {
			case string:
				if strings.TrimSpace(o) == "" {
					continue
				}
				if _, err := s.Pool.Exec(ctx, `INSERT INTO custom_field_option(field_id,value,color,position) VALUES($1,$2,'#9aa0aa',$3)`,
					id, o, i); err != nil {
					return err
				}
			case map[string]any:
				value, _ := o["value"].(string)
				if strings.TrimSpace(value) == "" {
					continue
				}
				color, _ := o["color"].(string)
				if color == "" {
					color = "#9aa0aa"
				}
				if oid, ok := o["id"].(float64); ok && oid > 0 {
					keep[int(oid)] = true
					if _, err := s.Pool.Exec(ctx, `UPDATE custom_field_option SET value=$2,color=$3,position=$4 WHERE id=$1 AND field_id=$5`,
						int(oid), value, color, i, id); err != nil {
						return err
					}
				} else {
					if _, err := s.Pool.Exec(ctx, `INSERT INTO custom_field_option(field_id,value,color,position) VALUES($1,$2,$3,$4)`,
						id, value, color, i); err != nil {
						return err
					}
				}
			}
		}
		// Remove options left out of the list.
		rows, err := s.Pool.Query(ctx, `SELECT id FROM custom_field_option WHERE field_id=$1`, id)
		if err != nil {
			return err
		}
		var remove []int
		for rows.Next() {
			var oid int
			if err := rows.Scan(&oid); err != nil {
				rows.Close()
				return err
			}
			if !keep[oid] {
				remove = append(remove, oid)
			}
		}
		rows.Close()
		for _, oid := range remove {
			if _, err := s.Pool.Exec(ctx, `DELETE FROM custom_field_option WHERE id=$1 AND field_id=$2`, oid, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---------------- issue search / detail extras ----------------

// SearchIssuesRich searches across projects with identifier and word matching.
func (s *Store) SearchIssuesRich(ctx context.Context, projectIDs []int, q string, excludeProjectID, limit, perProjectLimit int) ([]IssueWithMeta, error) {
	if len(projectIDs) == 0 {
		return []IssueWithMeta{}, nil
	}
	q = strings.TrimSpace(q)
	if q == "" {
		return []IssueWithMeta{}, nil
	}
	if limit <= 0 || limit > 50 {
		if limit <= 0 {
			limit = 20
		}
	}
	if perProjectLimit <= 0 {
		perProjectLimit = 5
	}
	words := strings.Fields(strings.ToLower(q))
	rows, err := s.Pool.Query(ctx, `SELECT `+issueCols+`, p.key,p.name,c.name,c.state_type,u.name,0,0,0
		FROM issue i JOIN project p ON p.id=i.project_id JOIN project_column c ON c.id=i.column_id
		LEFT JOIN "user" u ON u.id=i.assignee_user_id
		WHERE i.project_id = ANY($1) AND i.archived_at IS NULL
		ORDER BY i.updated_at DESC, i.id DESC LIMIT 500`, projectIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type hit struct {
		x     IssueWithMeta
		score int
	}
	var hits []hit
	for rows.Next() {
		var x IssueWithMeta
		var assignee *string
		if err := rows.Scan(&x.ID, &x.ProjectID, &x.SequenceNumber, &x.TypeID, &x.InitiativeID, &x.CycleID, &x.ColumnID,
			&x.ParentID, &x.AssigneeUserID, &x.DelegateUserID, &x.CreatedByUserID, &x.Title, &x.Description,
			&x.Priority, &x.EstimatePoints, &x.EstimateMinutes, &x.StartDate, &x.DueDate, &x.Position,
			&x.ArchivedAt, &x.ShareToken, &x.ShareExtended, &x.ShareExpiresAt, &x.CreatedAt, &x.UpdatedAt,
			&x.ProjectKey, &x.ProjectName, &x.ColumnName, &x.StateType, &assignee, &x.SubtaskCount, &x.DoneSubtasks, &x.CommentCount); err != nil {
			return nil, err
		}
		if excludeProjectID > 0 && x.ProjectID == excludeProjectID {
			continue
		}
		x.Key = x.ProjectKey + "-" + fmt.Sprint(x.SequenceNumber)
		x.AssigneeName = assignee
		x.Labels = []Label{}
		titleLower := strings.ToLower(x.Title)
		descLower := strings.ToLower(x.Description)
		keyLower := strings.ToLower(x.Key)
		all, any := true, false
		for _, w := range words {
			inTitle := strings.Contains(titleLower, w)
			inDesc := strings.Contains(descLower, w)
			inKey := strings.Contains(keyLower, w)
			if !(inTitle || inDesc || inKey) {
				all = false
			} else {
				any = true
				if inTitle {
					break
				}
			}
		}
		if !all && !any {
			continue
		}
		if qNumber := strings.TrimPrefix(q, "#"); qNumber != "" && qNumber == fmt.Sprint(x.SequenceNumber) {
			all = true
		}
		score := 0
		if all {
			score += 2
		}
		if strings.Contains(titleLower, words[0]) {
			score += 1
		}
		hits = append(hits, hit{x: x, score: score})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Stable sort: all-word hits first, then title hits, then updated desc preserved.
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].score > hits[j-1].score; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	out := []IssueWithMeta{}
	perProject := map[int]int{}
	for _, h := range hits {
		if perProject[h.x.ProjectID] >= perProjectLimit {
			continue
		}
		perProject[h.x.ProjectID]++
		out = append(out, h.x)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// ---------------- issue relationship helpers ----------------

// IssueHasSubtasks reports whether an issue has children.
func (s *Store) IssueHasSubtasks(ctx context.Context, issueID int) (bool, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM issue WHERE parent_id=$1`, issueID).Scan(&n)
	return n > 0, err
}

// IssueSubtreeDepth returns how many levels of subtasks hang below issueID.
func (s *Store) IssueSubtreeDepth(ctx context.Context, issueID int) int {
	depth := 0
	level := []int{issueID}
	for len(level) > 0 && depth < 32 {
		placeholders := make([]string, len(level))
		args := make([]any, len(level))
		for i, id := range level {
			placeholders[i] = "?"
			args[i] = id
		}
		rows, err := s.Pool.Query(ctx, `SELECT id FROM issue WHERE parent_id IN (`+strings.Join(placeholders, ",")+`)`, args...)
		if err != nil {
			break
		}
		var next []int
		for rows.Next() {
			var id int
			if rows.Scan(&id) == nil {
				next = append(next, id)
			}
		}
		rows.Close()
		if len(next) == 0 {
			break
		}
		depth++
		level = next
	}
	return depth
}

// IssueAncestorDepth returns how many ancestors an issue has.
func (s *Store) IssueAncestorDepth(ctx context.Context, issueID int) int {
	return len(s.IssueAncestorIDs(ctx, issueID))
}

// SubtasksForMove list direct children.
func (s *Store) SubtasksForMove(ctx context.Context, parentID int) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id FROM issue WHERE parent_id=$1`, parentID)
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

// MoveSubtree sets the parent for a batch of issues (used when a parent moves).
func (s *Store) MoveSubtree(ctx context.Context, ids []int, parentID *int) error {
	for _, id := range ids {
		if _, err := s.Pool.Exec(ctx, `UPDATE issue SET parent_id=$2,updated_at=now() WHERE id=$1`, id, NullInt(parentID)); err != nil {
			return err
		}
	}
	return nil
}

// IssueProjectID returns the project id of an issue.
func (s *Store) IssueProjectID(ctx context.Context, issueID int) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `SELECT project_id FROM issue WHERE id=$1`, issueID).Scan(&id)
	return id, err
}

// ---------------- project activity / dashboard helpers ----------------

// ProjectLastActivity returns the newest issue update or activity time.
func (s *Store) ProjectLastActivity(ctx context.Context, projectID int) *time.Time {
	var t *time.Time
	_ = s.Pool.QueryRow(ctx, `SELECT max(updated_at) FROM issue WHERE project_id=$1`, projectID).Scan(&t)
	return t
}

// ---------------- workspaces users / members ----------------

// WorkspaceUsers lists distinct users in a workspace (managers + team members).
func (s *Store) WorkspaceUsers(ctx context.Context, workspaceID int) ([]User, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT `+prefixed("u", userCols)+`
		FROM "user" u WHERE u.is_agent=false AND (
			EXISTS (SELECT 1 FROM workspace_manager m WHERE m.workspace_id=$1 AND m.user_id=u.id)
			OR EXISTS (SELECT 1 FROM team_member tm JOIN team t ON t.id=tm.team_id WHERE t.workspace_id=$1 AND tm.user_id=u.id)
		) ORDER BY lower(u.name)`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		u.Image = AvatarImage(u.ID, u.Image)
		out = append(out, *u)
	}
	return out, rows.Err()
}

// UserByIDMap returns the current-user response map including timezone.
func (s *Store) UserByIDMap(ctx context.Context, u *User) map[string]any {
	prefs, _ := s.PreferenceMap(ctx, u.ID)
	timezone := "UTC"
	if v, ok := prefs["timezone"].(string); ok && v != "" {
		timezone = v
	}
	return map[string]any{
		"id": u.ID, "name": u.Name, "email": u.Email, "emailVerified": u.EmailVerified,
		"image": AvatarImage(u.ID, u.Image), "createdAt": u.CreatedAt, "updatedAt": u.UpdatedAt,
		"username": u.Username, "displayUsername": u.DisplayUsername, "role": u.Role,
		"active": u.Active, "isAgent": u.IsAgent, "timezone": timezone,
		"lastSeenAt": u.LastSeenAt,
	}
}

// ---------------- activity feed ----------------

// IssueFeedAll lists the full feed for an issue (comments and history).
func (s *Store) IssueFeedAll(ctx context.Context, issueID int) ([]Activity, error) {
	return s.IssueFeed(ctx, issueID, 10000)
}

// LogActivityFull records activity with action and payload.
func (s *Store) LogActivityFull(ctx context.Context, issueID *int, initiativeID *int, actorID, actorName, action string, payload map[string]any) {
	if actorName == "" && actorID != "" {
		if u, err := s.UserByID(ctx, actorID); err == nil {
			actorName = u.Name
		}
	}
	_, _ = s.Pool.Exec(ctx, `INSERT INTO issue_activity(issue_id,initiative_id,kind,actor_user_id,actor_name,actor_source,action,payload,created_at)
		VALUES($1,$2,'activity',$3,$4,'user',$5,$6,now())`, NullInt(issueID), NullInt(initiativeID),
		nullIfEmpty(actorID), nullIfEmpty(actorName), action, JSON(payload))
}

// DeleteIssueCascade deletes an issue's subtasks or detaches/reassigns them.
func (s *Store) DeleteIssueWithSubtasks(ctx context.Context, issueID int, mode string, newParentID *int) error {
	return s.Tx(ctx, func(tx dbTx) error {
		children, err := s.SubtasksForMove(ctx, issueID)
		if err != nil {
			return err
		}
		switch mode {
		case "detach":
			if _, err := tx.Exec(ctx, `UPDATE issue SET parent_id=NULL,updated_at=now() WHERE parent_id=$1`, issueID); err != nil {
				return err
			}
		case "reassign":
			if newParentID != nil {
				if _, err := tx.Exec(ctx, `UPDATE issue SET parent_id=$2,updated_at=now() WHERE parent_id=$1`, issueID, *newParentID); err != nil {
					return err
				}
			}
		default:
			for _, child := range children {
				if err := s.deleteSubtreeTx(ctx, tx, child); err != nil {
					return err
				}
			}
		}
		_, err = tx.Exec(ctx, `DELETE FROM issue WHERE id=$1`, issueID)
		return err
	})
}

func (s *Store) deleteSubtreeTx(ctx context.Context, tx dbTx, issueID int) error {
	rows, err := tx.Query(ctx, `SELECT id FROM issue WHERE parent_id=$1`, issueID)
	if err != nil {
		return err
	}
	var kids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		kids = append(kids, id)
	}
	rows.Close()
	for _, kid := range kids {
		if err := s.deleteSubtreeTx(ctx, tx, kid); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `DELETE FROM issue WHERE id=$1`, issueID)
	return err
}

// ArchiveIssueWithSubtasks archives/restores an issue and its subtasks.
func (s *Store) ArchiveIssueWithSubtasks(ctx context.Context, issueID int, archived bool) error {
	return s.Tx(ctx, func(tx dbTx) error {
		ids := []int{issueID}
		level := []int{issueID}
		for i := 0; i < 16 && len(level) > 0; i++ {
			placeholders := make([]string, len(level))
			args := make([]any, len(level))
			for j, id := range level {
				placeholders[j] = "?"
				args[j] = id
			}
			rows, err := tx.Query(ctx, `SELECT id FROM issue WHERE parent_id IN (`+strings.Join(placeholders, ",")+`)`, args...)
			if err != nil {
				return err
			}
			var next []int
			for rows.Next() {
				var id int
				if err := rows.Scan(&id); err == nil {
					next = append(next, id)
				}
			}
			rows.Close()
			ids = append(ids, next...)
			level = next
		}
		// Cascade only within the same project.
		var projectID int
		if err := tx.QueryRow(ctx, `SELECT project_id FROM issue WHERE id=$1`, issueID).Scan(&projectID); err != nil {
			return err
		}
		for _, id := range ids {
			if archived {
				if _, err := tx.Exec(ctx, `UPDATE issue SET archived_at=now(),updated_at=now() WHERE id=$1 AND project_id=$2`, id, projectID); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(ctx, `UPDATE issue SET archived_at=NULL,updated_at=now() WHERE id=$1 AND project_id=$2`, id, projectID); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// ---------------- better-auth compatibility helpers ----------------

// UserAgentHandleTaken reports whether an AI agent already answers to a handle.
func (s *Store) UserAgentHandleTaken(ctx context.Context, username string) bool {
	var n int
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM ai_agent WHERE lower(username)=lower($1)`, username).Scan(&n)
	return n > 0
}

// UpdateAPIKeyName renames a key owned by userID.
func (s *Store) UpdateAPIKeyName(ctx context.Context, id, userID, name string) error {
	res, err := s.Pool.Exec(ctx, `UPDATE apikey SET name=$3 WHERE id=$1 AND user_id=$2`, id, userID, name)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// APIKeyByID loads one key owned by userID.
func (s *Store) APIKeyByID(ctx context.Context, id, userID string) (*APIKey, error) {
	var k APIKey
	err := s.Pool.QueryRow(ctx, `SELECT id,user_id,name,prefix,last_used_at,expires_at,created_at
		FROM apikey WHERE id=$1 AND user_id=$2`, id, userID).
		Scan(&k.ID, &k.UserID, &k.Name, &k.Prefix, &k.LastUsedAt, &k.ExpiresAt, &k.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &k, nil
}

// UserEmailVerified marks an email confirmed.
func (s *Store) UserEmailVerifiedByID(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE "user" SET email_verified=true, updated_at=now() WHERE id=$1`, userID)
	return err
}

// Ensure encoding/json import used in this file.
var _ = json.Marshal
