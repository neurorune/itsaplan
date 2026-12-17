package store

import (
	"context"
	"encoding/json"
	"strconv"
	"time"
)

// Helpers the upstream web issue pages read. They mirror the SQLite build's
// backend_a_parity helpers, in PostgreSQL.

// IssueStatusSince is when the issue entered its current column.
func (s *Store) IssueStatusSince(ctx context.Context, issueID int) time.Time {
	var entered time.Time
	err := s.Pool.QueryRow(ctx, `SELECT entered_at FROM issue_status WHERE issue_id=$1 AND left_at IS NULL ORDER BY id DESC LIMIT 1`, issueID).Scan(&entered)
	if err == nil {
		return entered
	}
	var created time.Time
	_ = s.Pool.QueryRow(ctx, `SELECT created_at FROM issue WHERE id=$1`, issueID).Scan(&created)
	return created
}

// IssueLoggedMinutes sums logged time entries for an issue.
func (s *Store) IssueLoggedMinutes(ctx context.Context, issueID int) int {
	var total int
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(sum(minutes),0) FROM issue_worklog WHERE issue_id=$1`, issueID).Scan(&total)
	return total
}

// IssueAncestorIDs climbs parent links and returns ancestors from parent upward.
func (s *Store) IssueAncestorIDs(ctx context.Context, issueID int) []int {
	var out []int
	cur := issueID
	seen := map[int]bool{issueID: true}
	for i := 0; i < 16; i++ {
		var parent *int
		if err := s.Pool.QueryRow(ctx, `SELECT parent_id FROM issue WHERE id=$1`, cur).Scan(&parent); err != nil || parent == nil {
			break
		}
		if seen[*parent] {
			break
		}
		seen[*parent] = true
		out = append(out, *parent)
		cur = *parent
	}
	return out
}

// IssueAncestors returns ancestor issue ids from top level down to the parent.
func (s *Store) IssueAncestors(ctx context.Context, issueID int) []int {
	up := s.IssueAncestorIDs(ctx, issueID)
	out := make([]int, len(up))
	for i := range up {
		out[i] = up[len(up)-1-i]
	}
	return out
}

// IssueRefMap returns the compact issue reference map.
func (s *Store) IssueRefMap(ctx context.Context, issueID int) map[string]any {
	x, err := s.IssueByID(ctx, issueID)
	if err != nil {
		return nil
	}
	return map[string]any{
		"id": x.ID, "sequenceNumber": x.SequenceNumber, "identifier": x.Key,
		"key": x.Key, "title": x.Title, "columnId": x.ColumnID, "typeId": x.TypeID,
		"assigneeUserId": x.AssigneeUserID, "assigneeName": x.AssigneeName,
		"archived": x.ArchivedAt != nil, "source": nil, "projectId": x.ProjectID, "parentId": x.ParentID,
	}
}

// IssueLinksRich lists linked issues in the upstream shape with extras.
func (s *Store) IssueLinksRich(ctx context.Context, issueID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT l.id,l.kind,l.source_issue_id,l.target_issue_id,
		       CASE WHEN l.source_issue_id=$1 THEN 'outward' ELSE 'inward' END,
		       x.id,x.sequence_number,x.title,p.key,x.column_id,x.type_id,x.assignee_user_id,
		       x.archived_at,u.name,x.parent_id,x.project_id
		FROM issue_link l
		JOIN issue x ON x.id = CASE WHEN l.source_issue_id=$1 THEN l.target_issue_id ELSE l.source_issue_id END
		JOIN project p ON p.id=x.project_id
		LEFT JOIN "user" u ON u.id=x.assignee_user_id
		WHERE l.source_issue_id=$1 OR l.target_issue_id=$1
		ORDER BY l.id`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, src, tgt, xid, seq, colID, projID int
		var kind, dir, title, key string
		var typeID, parentID *int
		var assignee, name *string
		var archivedAt *time.Time
		if err := rows.Scan(&id, &kind, &src, &tgt, &dir, &xid, &seq, &title, &key, &colID,
			&typeID, &assignee, &archivedAt, &name, &parentID, &projID); err != nil {
			return nil, err
		}
		issue := map[string]any{
			"id": xid, "sequenceNumber": seq, "identifier": key + "-" + strconv.Itoa(seq),
			"key": key + "-" + strconv.Itoa(seq), "title": title, "columnId": colID,
			"typeId": typeID, "assigneeUserId": assignee, "assigneeName": name,
			"archived": archivedAt != nil, "source": nil, "projectId": projID, "parentId": parentID,
		}
		out = append(out, map[string]any{
			"id": id, "kind": kind, "direction": dir, "issue": issue,
			"issueId": xid, "title": title, "key": issue["key"], "url": nil,
		})
	}
	return out, rows.Err()
}

// ReactionsRich returns reactions grouped by comment id with user lists.
func (s *Store) ReactionsRich(ctx context.Context, issueID int, viewer string) (map[int][]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.activity_id, r.emoji, u.id, u.name, r.created_at,
		EXISTS(SELECT 1 FROM issue_activity_reaction x WHERE x.activity_id=r.activity_id AND x.emoji=r.emoji AND x.user_id=$2)
		FROM issue_activity_reaction r JOIN issue_activity a ON a.id=r.activity_id
		JOIN "user" u ON u.id=r.user_id
		WHERE a.issue_id=$1 ORDER BY r.created_at, r.activity_id, r.emoji, u.name`, issueID, viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type group struct {
		emoji string
		users []map[string]any
		react bool
		order int
	}
	tmp := map[int]map[string]*group{}
	order := 0
	for rows.Next() {
		var aid int
		var emoji, uid, uname string
		var created time.Time
		var reacted bool
		if err := rows.Scan(&aid, &emoji, &uid, &uname, &created, &reacted); err != nil {
			return nil, err
		}
		if tmp[aid] == nil {
			tmp[aid] = map[string]*group{}
		}
		g := tmp[aid][emoji]
		if g == nil {
			g = &group{emoji: emoji, order: order}
			order++
			tmp[aid][emoji] = g
		}
		g.users = append(g.users, map[string]any{"id": uid, "name": uname})
		if reacted {
			g.react = true
		}
	}
	out := map[int][]map[string]any{}
	for aid, groups := range tmp {
		orderOf := []string{}
		for emoji := range groups {
			orderOf = append(orderOf, emoji)
		}
		for i := 0; i < len(orderOf); i++ {
			for j := i + 1; j < len(orderOf); j++ {
				if groups[orderOf[j]].order < groups[orderOf[i]].order {
					orderOf[i], orderOf[j] = orderOf[j], orderOf[i]
				}
			}
		}
		list := make([]map[string]any, 0, len(orderOf))
		for _, emoji := range orderOf {
			g := groups[emoji]
			list = append(list, map[string]any{
				"emoji": g.emoji, "users": g.users, "count": len(g.users), "reacted": g.react,
			})
		}
		out[aid] = list
	}
	return out, rows.Err()
}

// WatchersMap lists watchers in the upstream IssueWatcher shape plus user fields.
func (s *Store) WatchersMap(ctx context.Context, issueID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT u.id,u.name,u.email,u.image,u.username,u.is_agent,w.created_at
		FROM issue_watcher w JOIN "user" u ON u.id=w.user_id
		WHERE w.issue_id=$1 AND w.subscribed ORDER BY u.name`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, email string
		var image, username *string
		var isAgent bool
		var created time.Time
		if err := rows.Scan(&id, &name, &email, &image, &username, &isAgent, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"userId": id, "id": id, "name": name, "email": email, "image": AvatarImage(id, image),
			"username": username, "isAgent": isAgent, "joinedAt": created,
		})
	}
	return out, rows.Err()
}

// IssueFieldsFull lists every applicable field for an issue with its value.
func (s *Store) IssueFieldsFull(ctx context.Context, issueID int) ([]map[string]any, error) {
	var projectID, typeID int
	if err := s.Pool.QueryRow(ctx, `SELECT project_id,COALESCE(type_id,0) FROM issue WHERE id=$1`, issueID).Scan(&projectID, &typeID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT f.id,f.name,f.field_type,f.member_scope,
		v.value_text,v.value_number,v.value_bool,v.value_date,v.value_datetime,v.value_datetime_end,
		v.value_user_id,COALESCE(v.option_ids,'[]'),COALESCE(v.user_ids,'[]')
		FROM custom_field f LEFT JOIN issue_field_value v ON v.field_id=f.id AND v.issue_id=$2
		WHERE f.project_id=$1 AND (f.issue_type_id IS NULL OR f.issue_type_id=$3)
		ORDER BY f.position,f.id`, projectID, issueID, typeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var fieldID int
		var name, fieldType string
		var memberScope *string
		var text, userID, optRaw, usersRaw *string
		var num *float64
		var b *bool
		var d, dt, dtEnd *time.Time
		if err := rows.Scan(&fieldID, &name, &fieldType, &memberScope, &text, &num, &b, &d, &dt, &dtEnd,
			&userID, &optRaw, &usersRaw); err != nil {
			return nil, err
		}
		var value any
		switch {
		case text != nil:
			value = *text
		case num != nil:
			value = *num
		case b != nil:
			value = *b
		case d != nil:
			value = d.Format("2006-01-02")
		case dt != nil:
			value = dt
		case userID != nil:
			value = *userID
		}
		optionIDs := []int{}
		if optRaw != nil {
			_ = json.Unmarshal([]byte(*optRaw), &optionIDs)
		}
		userIDs := []string{}
		if usersRaw != nil {
			_ = json.Unmarshal([]byte(*usersRaw), &userIDs)
		}
		if userID != nil && len(userIDs) == 0 && (fieldType == "member" || fieldType == "multi_member") {
			userIDs = []string{*userID}
		}
		var valueEnd any
		if dtEnd != nil {
			valueEnd = *dtEnd
		}
		out = append(out, map[string]any{
			"fieldId": fieldID, "name": name, "fieldType": fieldType, "memberScope": memberScope,
			"value": value, "valueEnd": valueEnd, "optionIds": optionIDs, "userIds": userIDs,
		})
	}
	return out, rows.Err()
}
