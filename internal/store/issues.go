package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const issueCols = `i.id,i.project_id,i.sequence_number,i.type_id,i.initiative_id,i.cycle_id,i.column_id,i.parent_id,
i.assignee_user_id,i.delegate_user_id,i.created_by_user_id,i.title,i.description,i.priority,i.estimate_points,
i.estimate_minutes,i.start_date,i.due_date,i.position,i.archived_at,i.share_token,i.share_extended,i.share_expires_at,
i.created_at,i.updated_at`

func scanIssue(row Scanner) (*Issue, error) {
	var x Issue
	err := row.Scan(&x.ID, &x.ProjectID, &x.SequenceNumber, &x.TypeID, &x.InitiativeID, &x.CycleID, &x.ColumnID,
		&x.ParentID, &x.AssigneeUserID, &x.DelegateUserID, &x.CreatedByUserID, &x.Title, &x.Description,
		&x.Priority, &x.EstimatePoints, &x.EstimateMinutes, &x.StartDate, &x.DueDate, &x.Position,
		&x.ArchivedAt, &x.ShareToken, &x.ShareExtended, &x.ShareExpiresAt, &x.CreatedAt, &x.UpdatedAt)
	return &x, err
}

// IssueFilter narrows an issue list.
type IssueFilter struct {
	ProjectID    int
	ColumnID     *int
	AssigneeID   *string
	Priority     *string
	CycleID      *int
	InitiativeID *int
	TypeID       *int
	ParentID     *int
	OnlyRoots    bool
	LabelID      *int
	Search       string
	Archived     bool
	FavoritesOf  string
	Unassigned   bool
	Limit        int
	Offset       int
	Order        string
}

// ListIssues returns issues with computed metadata.
func (s *Store) ListIssues(ctx context.Context, f IssueFilter) ([]IssueWithMeta, error) {
	where := []string{"i.project_id=$1"}
	args := []any{f.ProjectID}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.Archived {
		where = append(where, "i.archived_at IS NOT NULL")
	} else {
		where = append(where, "i.archived_at IS NULL")
	}
	if f.ColumnID != nil {
		add("i.column_id=$%d", *f.ColumnID)
	}
	if f.AssigneeID != nil {
		add("i.assignee_user_id=$%d", *f.AssigneeID)
	} else if f.Unassigned {
		where = append(where, "i.assignee_user_id IS NULL")
	}
	if f.Priority != nil {
		add("i.priority=$%d", *f.Priority)
	}
	if f.CycleID != nil {
		add("i.cycle_id=$%d", *f.CycleID)
	}
	if f.InitiativeID != nil {
		add("i.initiative_id=$%d", *f.InitiativeID)
	}
	if f.TypeID != nil {
		add("i.type_id=$%d", *f.TypeID)
	}
	if f.ParentID != nil {
		add("i.parent_id=$%d", *f.ParentID)
	} else if f.OnlyRoots {
		where = append(where, "i.parent_id IS NULL")
	}
	if f.LabelID != nil {
		add("EXISTS (SELECT 1 FROM issue_label il WHERE il.issue_id=i.id AND il.label_id=$%d)", *f.LabelID)
	}
	if f.Search != "" {
		add("(i.title ILIKE '%%'||$%d||'%%' OR i.description ILIKE '%%'||$%d||'%%')", f.Search)
	}
	if f.FavoritesOf != "" {
		args = append(args, f.FavoritesOf)
		where = append(where, fmt.Sprintf("EXISTS (SELECT 1 FROM issue_favorite fav WHERE fav.issue_id=i.id AND fav.user_id=$%d)", len(args)))
	}
	order := "i.position ASC, i.id DESC"
	switch f.Order {
	case "created", "newest":
		order = "i.created_at DESC"
	case "updated":
		order = "i.updated_at DESC"
	case "priority":
		order = "CASE i.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END, i.position"
	case "due":
		order = "i.due_date NULLS LAST, i.position"
	case "title":
		order = "lower(i.title)"
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	args = append(args, limit, f.Offset)
	q := `SELECT ` + issueCols + `, p.key, p.name, c.name, c.state_type, u.name,
		(SELECT count(*) FROM issue s WHERE s.parent_id=i.id AND s.archived_at IS NULL),
		(SELECT count(*) FROM issue s JOIN project_column sc ON sc.id=s.column_id WHERE s.parent_id=i.id AND sc.state_type='completed'),
		(SELECT count(*) FROM issue_activity a WHERE a.issue_id=i.id AND a.kind='comment')
		FROM issue i
		JOIN project p ON p.id=i.project_id
		JOIN project_column c ON c.id=i.column_id
		LEFT JOIN "user" u ON u.id=i.assignee_user_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY ` + order + `
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IssueWithMeta
	ids := []int{}
	for rows.Next() {
		var x IssueWithMeta
		var assignee *string
		var colName, stateType string
		err := rows.Scan(&x.ID, &x.ProjectID, &x.SequenceNumber, &x.TypeID, &x.InitiativeID, &x.CycleID, &x.ColumnID,
			&x.ParentID, &x.AssigneeUserID, &x.DelegateUserID, &x.CreatedByUserID, &x.Title, &x.Description,
			&x.Priority, &x.EstimatePoints, &x.EstimateMinutes, &x.StartDate, &x.DueDate, &x.Position,
			&x.ArchivedAt, &x.ShareToken, &x.ShareExtended, &x.ShareExpiresAt, &x.CreatedAt, &x.UpdatedAt,
			&x.ProjectKey, &x.ProjectName, &colName, &stateType, &assignee, &x.SubtaskCount, &x.DoneSubtasks, &x.CommentCount)
		if err != nil {
			return nil, err
		}
		x.Key = x.ProjectKey + "-" + fmt.Sprint(x.SequenceNumber)
		x.ColumnName = colName
		x.StateType = stateType
		x.AssigneeName = assignee
		x.LabelIDs = []int{}
		x.Labels = []Label{}
		out = append(out, x)
		ids = append(ids, x.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return out, nil
	}
	lrows, err := s.Pool.Query(ctx, `SELECT il.issue_id, l.id, l.project_id, l.group_id, l.name, l.color
		FROM issue_label il JOIN label l ON l.id=il.label_id WHERE il.issue_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer lrows.Close()
	byIssue := map[int][]Label{}
	for lrows.Next() {
		var issueID int
		var l Label
		if err := lrows.Scan(&issueID, &l.ID, &l.ProjectID, &l.GroupID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		byIssue[issueID] = append(byIssue[issueID], l)
	}
	for i := range out {
		if ls, ok := byIssue[out[i].ID]; ok {
			out[i].Labels = ls
			for _, l := range ls {
				out[i].LabelIDs = append(out[i].LabelIDs, l.ID)
			}
		}
	}
	return out, lrows.Err()
}

// IssueByID loads an issue plus metadata.
func (s *Store) IssueByID(ctx context.Context, id int) (*IssueWithMeta, error) {
	return s.issueWhere(ctx, "i.id=$1", id)
}

// IssueByNumber loads an issue by project and sequence.
func (s *Store) IssueByNumber(ctx context.Context, projectID, seq int) (*IssueWithMeta, error) {
	return s.issueWhere(ctx, "i.project_id=$1 AND i.sequence_number=$2", projectID, seq)
}

// IssueByShareToken loads a publicly shared issue.
func (s *Store) IssueByShareToken(ctx context.Context, token string) (*IssueWithMeta, error) {
	return s.issueWhere(ctx, "i.share_token::text=$1 AND (i.share_expires_at IS NULL OR i.share_expires_at>now())", token)
}

func (s *Store) issueWhere(ctx context.Context, cond string, args ...any) (*IssueWithMeta, error) {
	q := `SELECT ` + issueCols + `, p.key, p.name, c.name, c.state_type, u.name,
		(SELECT count(*) FROM issue s WHERE s.parent_id=i.id AND s.archived_at IS NULL),
		(SELECT count(*) FROM issue s JOIN project_column sc ON sc.id=s.column_id WHERE s.parent_id=i.id AND sc.state_type='completed'),
		(SELECT count(*) FROM issue_activity a WHERE a.issue_id=i.id AND a.kind='comment')
		FROM issue i JOIN project p ON p.id=i.project_id JOIN project_column c ON c.id=i.column_id
		LEFT JOIN "user" u ON u.id=i.assignee_user_id WHERE ` + cond + ` LIMIT 1`
	var x IssueWithMeta
	var assignee *string
	err := s.Pool.QueryRow(ctx, q, args...).Scan(&x.ID, &x.ProjectID, &x.SequenceNumber, &x.TypeID, &x.InitiativeID,
		&x.CycleID, &x.ColumnID, &x.ParentID, &x.AssigneeUserID, &x.DelegateUserID, &x.CreatedByUserID, &x.Title,
		&x.Description, &x.Priority, &x.EstimatePoints, &x.EstimateMinutes, &x.StartDate, &x.DueDate, &x.Position,
		&x.ArchivedAt, &x.ShareToken, &x.ShareExtended, &x.ShareExpiresAt, &x.CreatedAt, &x.UpdatedAt,
		&x.ProjectKey, &x.ProjectName, &x.ColumnName, &x.StateType, &assignee, &x.SubtaskCount, &x.DoneSubtasks, &x.CommentCount)
	if err != nil {
		return nil, err
	}
	x.Key = x.ProjectKey + "-" + fmt.Sprint(x.SequenceNumber)
	x.AssigneeName = assignee
	ls, err := s.IssueLabels(ctx, x.ID)
	if err != nil {
		return nil, err
	}
	x.Labels = ls
	x.LabelIDs = []int{}
	for _, l := range ls {
		x.LabelIDs = append(x.LabelIDs, l.ID)
	}
	return &x, nil
}

// IssueLabels lists an issue's labels.
func (s *Store) IssueLabels(ctx context.Context, issueID int) ([]Label, error) {
	rows, err := s.Pool.Query(ctx, `SELECT l.id,l.project_id,l.group_id,l.name,l.color FROM issue_label il
		JOIN label l ON l.id=il.label_id WHERE il.issue_id=$1 ORDER BY l.name`, issueID)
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

// CreateIssue allocates the next sequence number and inserts the issue.
func (s *Store) CreateIssue(ctx context.Context, x *Issue, columnID int, actorID string) error {
	return s.Tx(ctx, func(tx dbTx) error {
		var seq int
		if err := tx.QueryRow(ctx, `UPDATE project SET next_sequence=next_sequence+1 WHERE id=$1 RETURNING next_sequence-1`, x.ProjectID).Scan(&seq); err != nil {
			return err
		}
		x.SequenceNumber = seq
		if x.ColumnID == 0 {
			x.ColumnID = columnID
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO issue(project_id,sequence_number,type_id,initiative_id,cycle_id,column_id,parent_id,
			assignee_user_id,delegate_user_id,created_by_user_id,title,description,priority,estimate_points,
			estimate_minutes,start_date,due_date,position,created_at,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,
			COALESCE((SELECT max(position)+1000 FROM issue WHERE project_id=$1 AND column_id=$6),1000),now(),now())
			RETURNING id,position,created_at,updated_at`,
			x.ProjectID, x.SequenceNumber, x.TypeID, x.InitiativeID, x.CycleID, x.ColumnID, x.ParentID,
			x.AssigneeUserID, x.DelegateUserID, actorID, x.Title, x.Description, x.Priority, x.EstimatePoints,
			x.EstimateMinutes, x.StartDate, x.DueDate).Scan(&x.ID, &x.Position, &x.CreatedAt, &x.UpdatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO issue_status(issue_id,column_id,column_name,state_type,entered_at)
			SELECT $1,id,name,state_type,now() FROM project_column WHERE id=$2`, x.ID, x.ColumnID); err != nil {
			return err
		}
		if x.CycleID != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO issue_cycle(issue_id,cycle_id) VALUES($1,$2)`, x.ID, *x.CycleID); err != nil {
				return err
			}
		}
		return nil
	})
}

// IssuePatch is a whitelisted partial update.
type IssuePatch map[string]any

var issuePatchable = map[string]bool{
	"title": true, "description": true, "priority": true, "type_id": true, "initiative_id": true,
	"cycle_id": true, "parent_id": true, "assignee_user_id": true, "delegate_user_id": true,
	"estimate_points": true, "estimate_minutes": true, "start_date": true, "due_date": true,
	"position": true, "archived_at": true, "column_id": true, "share_extended": true, "share_expires_at": true,
}

// UpdateIssue applies a patch and records state/cycle history when those change.
func (s *Store) UpdateIssue(ctx context.Context, id int, patch IssuePatch) (*Issue, error) {
	return s.updateIssueTx(ctx, id, patch)
}

func (s *Store) updateIssueTx(ctx context.Context, id int, patch IssuePatch) (*Issue, error) {
	prev, err := s.IssueByID(ctx, id)
	if err != nil {
		return nil, err
	}
	sets := []string{}
	args := []any{id}
	for k, v := range patch {
		if !issuePatchable[k] {
			continue
		}
		args = append(args, v)
		sets = append(sets, fmt.Sprintf("%s=$%d", k, len(args)))
	}
	if len(sets) == 0 {
		return &prev.Issue, nil
	}
	sets = append(sets, "updated_at=now()")
	q := `UPDATE issue SET ` + strings.Join(sets, ",") + ` WHERE id=$1 RETURNING ` + strings.ReplaceAll(issueCols, "i.", "")
	var x Issue
	err = s.Pool.QueryRow(ctx, q, args...).Scan(&x.ID, &x.ProjectID, &x.SequenceNumber, &x.TypeID, &x.InitiativeID, &x.CycleID,
		&x.ColumnID, &x.ParentID, &x.AssigneeUserID, &x.DelegateUserID, &x.CreatedByUserID, &x.Title, &x.Description,
		&x.Priority, &x.EstimatePoints, &x.EstimateMinutes, &x.StartDate, &x.DueDate, &x.Position, &x.ArchivedAt,
		&x.ShareToken, &x.ShareExtended, &x.ShareExpiresAt, &x.CreatedAt, &x.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if x.ColumnID != prev.ColumnID {
		s.recordStateChange(ctx, x.ID, x.ColumnID)
		if patch["cycle_id"] == nil && prev.CycleID != nil {
			// moving between states never clears a cycle
		}
	}
	if patch["cycle_id"] != nil || (x.CycleID == nil && prev.CycleID != nil) {
		s.recordCycleChange(ctx, x.ID, x.CycleID)
	}
	return &x, nil
}

func (s *Store) recordStateChange(ctx context.Context, issueID, columnID int) {
	s.Pool.Exec(ctx, `UPDATE issue_status SET left_at=now() WHERE issue_id=$1 AND left_at IS NULL`, issueID)
	s.Pool.Exec(ctx, `INSERT INTO issue_status(issue_id,column_id,column_name,state_type,entered_at)
		SELECT $1,id,name,state_type,now() FROM project_column WHERE id=$2`, issueID, columnID)
}

func (s *Store) recordCycleChange(ctx context.Context, issueID int, cycleID *int) {
	s.Pool.Exec(ctx, `UPDATE issue_cycle SET left_at=now() WHERE issue_id=$1 AND left_at IS NULL`, issueID)
	if cycleID != nil {
		s.Pool.Exec(ctx, `INSERT INTO issue_cycle(issue_id,cycle_id) VALUES($1,$2)`, issueID, *cycleID)
	}
}

// SetIssueColumn moves an issue and closes the previous state row.
func (s *Store) SetIssueColumn(ctx context.Context, issueID, columnID int, position float64) error {
	return s.Tx(ctx, func(tx dbTx) error {
		if _, err := tx.Exec(ctx, `UPDATE issue_status SET left_at=now() WHERE issue_id=$1 AND left_at IS NULL`, issueID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE issue SET column_id=$2, position=$3, updated_at=now() WHERE id=$1`, issueID, columnID, position); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO issue_status(issue_id,column_id,column_name,state_type,entered_at)
			SELECT $1,id,name,state_type,now() FROM project_column WHERE id=$2`, issueID, columnID)
		return err
	})
}

// SetIssueLabels replaces the label set.
func (s *Store) SetIssueLabels(ctx context.Context, issueID int, labelIDs []int) error {
	return s.Tx(ctx, func(tx dbTx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM issue_label WHERE issue_id=$1`, issueID); err != nil {
			return err
		}
		for _, id := range labelIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO issue_label(issue_id,label_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, issueID, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteIssue removes an issue.
func (s *Store) DeleteIssue(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue WHERE id=$1`, id)
	return err
}

// ArchiveIssue sets or clears archived_at.
func (s *Store) ArchiveIssue(ctx context.Context, id int, archived bool) error {
	if archived {
		_, err := s.Pool.Exec(ctx, `UPDATE issue SET archived_at=now(), updated_at=now() WHERE id=$1`, id)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE issue SET archived_at=NULL, updated_at=now() WHERE id=$1`, id)
	return err
}

// ToggleIssueFavorite adds or removes a favorite.
func (s *Store) ToggleIssueFavorite(ctx context.Context, issueID int, userID string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO issue_favorite(issue_id,user_id)
		VALUES($1,$2) ON CONFLICT (issue_id,user_id) DO NOTHING`, issueID, userID)
	return err
}

// UnfavoriteIssue removes a favorite.
func (s *Store) UnfavoriteIssue(ctx context.Context, issueID int, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_favorite WHERE issue_id=$1 AND user_id=$2`, issueID, userID)
	return err
}

// FavoriteIssueIDs lists a user's favorite issues.
func (s *Store) FavoriteIssueIDs(ctx context.Context, userID string) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT issue_id FROM issue_favorite WHERE user_id=$1 ORDER BY position,created_at`, userID)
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

// WatchIssue adds a watcher.
func (s *Store) WatchIssue(ctx context.Context, issueID int, userID string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO issue_watcher(issue_id,user_id) VALUES($1,$2)
		ON CONFLICT (issue_id,user_id) DO UPDATE SET subscribed=true`, issueID, userID)
	return err
}

// UnwatchIssue removes a watcher.
func (s *Store) UnwatchIssue(ctx context.Context, issueID int, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_watcher WHERE issue_id=$1 AND user_id=$2`, issueID, userID)
	return err
}

// WatcherIDs lists subscribed watchers.
func (s *Store) WatcherIDs(ctx context.Context, issueID int) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT user_id FROM issue_watcher WHERE issue_id=$1 AND subscribed`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Subtasks loads children for an issue (project inferred).
func (s *Store) Subtasks(ctx context.Context, parentID int) ([]IssueWithMeta, error) {
	issue, err := s.IssueByID(ctx, parentID)
	if err != nil {
		return nil, err
	}
	p := parentID
	return s.ListIssues(ctx, IssueFilter{ProjectID: issue.ProjectID, ParentID: &p, Limit: 200})
}

// SearchIssues searches across the given projects.
func (s *Store) SearchIssues(ctx context.Context, projectIDs []int, q string, limit int) ([]IssueWithMeta, error) {
	if len(projectIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 25
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+issueCols+`, p.key,p.name,c.name,c.state_type,u.name,0,0,0
		FROM issue i JOIN project p ON p.id=i.project_id JOIN project_column c ON c.id=i.column_id
		LEFT JOIN "user" u ON u.id=i.assignee_user_id
		WHERE i.project_id = ANY($1) AND i.archived_at IS NULL
		AND (i.title ILIKE '%'||$2||'%' OR i.description ILIKE '%'||$2||'%' OR (p.key||'-'||i.sequence_number) ILIKE '%'||$2||'%')
		ORDER BY i.updated_at DESC LIMIT $3`, projectIDs, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IssueWithMeta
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
		x.Key = x.ProjectKey + "-" + fmt.Sprint(x.SequenceNumber)
		x.AssigneeName = assignee
		x.Labels = []Label{}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ---------------- comments & feed ----------------

// AddComment stores a comment and returns it.
func (s *Store) AddComment(ctx context.Context, issueID *int, initiativeID *int, actor *User, body string, replyTo *int) (*Activity, error) {
	var a Activity
	err := s.Pool.QueryRow(ctx, `INSERT INTO issue_activity(issue_id,initiative_id,kind,reply_to_id,actor_user_id,actor_name,actor_source,body,payload,created_at)
		VALUES($1,$2,'comment',$3,$4,$5,'user',$6,'{}',now()) RETURNING id,created_at`,
		NullInt(issueID), NullInt(initiativeID), NullInt(replyTo), actor.ID, actor.Name, body).Scan(&a.ID, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	a.IssueID = issueID
	a.InitiativeID = initiativeID
	a.Kind = "comment"
	a.ActorUserID = &actor.ID
	a.ActorName = &actor.Name
	a.ActorSource = "user"
	a.Body = &body
	a.Payload = map[string]any{}
	return &a, nil
}

// LogActivity records a non-comment activity entry.
func (s *Store) LogActivity(ctx context.Context, issueID *int, actor *User, action string, payload map[string]any) {
	s.Pool.Exec(ctx, `INSERT INTO issue_activity(issue_id,kind,actor_user_id,actor_name,actor_source,action,payload,created_at)
		VALUES($1,'activity',$2,$3,'user',$4,$5,now())`, NullInt(issueID), actor.ID, actor.Name, action, JSON(payload))
}

// IssueFeed lists comments and activity, oldest first.
func (s *Store) IssueFeed(ctx context.Context, issueID int, limit int) ([]Activity, error) {
	if limit <= 0 {
		limit = 300
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,issue_id,initiative_id,kind,reply_to_id,actor_user_id,actor_name,actor_source,body,action,payload,edited_at,created_at
		FROM issue_activity WHERE issue_id=$1 ORDER BY created_at,id LIMIT $2`, issueID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Activity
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

// CommentByID loads a comment.
func (s *Store) CommentByID(ctx context.Context, id int) (*Activity, error) {
	var a Activity
	var payload []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,issue_id,initiative_id,kind,reply_to_id,actor_user_id,actor_name,actor_source,body,action,payload,edited_at,created_at
		FROM issue_activity WHERE id=$1 AND kind='comment'`, id).Scan(&a.ID, &a.IssueID, &a.InitiativeID, &a.Kind,
		&a.ReplyToID, &a.ActorUserID, &a.ActorName, &a.ActorSource, &a.Body, &a.Action, &payload, &a.EditedAt, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	a.Payload = map[string]any{}
	DecodeJSON(payload, &a.Payload)
	return &a, nil
}

// EditComment updates a comment body.
func (s *Store) EditComment(ctx context.Context, id int, body string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE issue_activity SET body=$2, edited_at=now() WHERE id=$1 AND kind='comment'`, id, body)
	return err
}

// DeleteComment removes a comment.
func (s *Store) DeleteComment(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_activity WHERE id=$1 AND kind='comment'`, id)
	return err
}

// React adds an emoji reaction.
func (s *Store) React(ctx context.Context, commentID int, userID, emoji string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO issue_activity_reaction(activity_id,user_id,emoji) VALUES($1,$2,$3)
		ON CONFLICT DO NOTHING`, commentID, userID, emoji)
	return err
}

// Unreact removes a reaction.
func (s *Store) Unreact(ctx context.Context, commentID int, userID, emoji string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_activity_reaction WHERE activity_id=$1 AND user_id=$2 AND emoji=$3`, commentID, userID, emoji)
	return err
}

// Reactions returns counts and whether the viewer reacted, keyed by emoji.
type Reaction struct {
	Emoji   string `json:"emoji"`
	Count   int    `json:"count"`
	Reacted bool   `json:"reacted"`
}

// IssueReactions returns reactions for every comment on an issue.
func (s *Store) IssueReactions(ctx context.Context, issueID int, viewer string) (map[int][]Reaction, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.activity_id, r.emoji, count(*),
		coalesce(max(CASE WHEN r.user_id=$2 THEN 1 ELSE 0 END),0) FROM issue_activity_reaction r
		JOIN issue_activity a ON a.id=r.activity_id WHERE a.issue_id=$1 GROUP BY r.activity_id,r.emoji`, issueID, viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int][]Reaction{}
	for rows.Next() {
		var id int
		var r Reaction
		if err := rows.Scan(&id, &r.Emoji, &r.Count, &r.Reacted); err != nil {
			return nil, err
		}
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

// ---------------- timelines ----------------

// TimelineItem is one stretch in a state or cycle.
type TimelineItem struct {
	ColumnID   *int       `json:"columnId,omitempty"`
	ColumnName *string    `json:"columnName,omitempty"`
	StateType  *string    `json:"stateType,omitempty"`
	CycleID    *int       `json:"cycleId,omitempty"`
	EnteredAt  time.Time  `json:"enteredAt"`
	LeftAt     *time.Time `json:"leftAt,omitempty"`
}

// IssueTimeline returns state history. The status carries the column's current
// name and state type, falling back to the snapshot recorded when the issue
// entered it (a deleted column keeps the name it had at the time).
func (s *Store) IssueTimeline(ctx context.Context, issueID int) ([]TimelineItem, error) {
	rows, err := s.Pool.Query(ctx, `SELECT st.column_id,COALESCE(c.name,st.column_name),
		COALESCE(c.state_type,st.state_type),st.entered_at,st.left_at
		FROM issue_status st LEFT JOIN project_column c ON c.id=st.column_id
		WHERE st.issue_id=$1 ORDER BY st.entered_at,st.id`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TimelineItem
	for rows.Next() {
		var t TimelineItem
		if err := rows.Scan(&t.ColumnID, &t.ColumnName, &t.StateType, &t.EnteredAt, &t.LeftAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ---------------- links ----------------

// IssueLinks returns linked issues in both directions.
func (s *Store) IssueLinks(ctx context.Context, issueID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT l.id,l.kind,l.source_issue_id,l.target_issue_id,
		       CASE WHEN l.source_issue_id=$1 THEN 'out' ELSE 'in' END,
		       x.id,x.sequence_number,x.title,p.key
		FROM issue_link l
		JOIN issue x ON x.id = CASE WHEN l.source_issue_id=$1 THEN l.target_issue_id ELSE l.source_issue_id END
		JOIN project p ON p.id=x.project_id
		WHERE l.source_issue_id=$1 OR l.target_issue_id=$1`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, kind, dir, xid, seq int
		var src, tgt int
		var title, key string
		if err := rows.Scan(&id, &kind, &src, &tgt, &dir, &xid, &seq, &title, &key); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "kind": kind, "direction": dir, "issueId": xid,
			"key": key + "-" + fmt.Sprint(seq), "title": title})
	}
	return out, rows.Err()
}

// LinkIssues links two issues.
func (s *Store) LinkIssues(ctx context.Context, source, target int, kind string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO issue_link(source_issue_id,target_issue_id,kind) VALUES($1,$2,$3)
		ON CONFLICT DO NOTHING`, source, target, kind)
	return err
}

// UnlinkIssues removes a link.
func (s *Store) UnlinkIssues(ctx context.Context, source, linkID int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_link WHERE id=$1 AND (source_issue_id=$2 OR target_issue_id=$2)`, linkID, source)
	return err
}

// ---------------- checklists ----------------

// Checklists lists an issue's checklists with items.
func (s *Store) Checklists(ctx context.Context, issueID int) ([]Checklist, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,title,position FROM issue_checklist WHERE issue_id=$1 ORDER BY position,id`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Checklist
	for rows.Next() {
		var c Checklist
		if err := rows.Scan(&c.ID, &c.Title, &c.Position); err != nil {
			return nil, err
		}
		c.Items = []ChecklistItem{}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	items, err := s.Pool.Query(ctx, `SELECT i.id,i.checklist_id,i.title,i.done,i.position FROM issue_checklist_item i
		JOIN issue_checklist c ON c.id=i.checklist_id WHERE c.issue_id=$1 ORDER BY i.position,i.id`, issueID)
	if err != nil {
		return nil, err
	}
	defer items.Close()
	idx := map[int]int{}
	for i := range out {
		idx[out[i].ID] = i
	}
	for items.Next() {
		var id, checklistID int
		var it ChecklistItem
		if err := items.Scan(&id, &checklistID, &it.Content, &it.Done, &it.Position); err != nil {
			return nil, err
		}
		it.ID = id
		it.Title = it.Content
		if i, ok := idx[checklistID]; ok {
			out[i].Items = append(out[i].Items, it)
		}
	}
	return out, items.Err()
}

// ChecklistByID loads one checklist with its items.
func (s *Store) ChecklistByID(ctx context.Context, id int) (*Checklist, error) {
	var c Checklist
	if err := s.Pool.QueryRow(ctx, `SELECT id,title,position FROM issue_checklist WHERE id=$1`, id).
		Scan(&c.ID, &c.Title, &c.Position); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,title,done,position FROM issue_checklist_item
		WHERE checklist_id=$1 ORDER BY position,id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	c.Items = []ChecklistItem{}
	for rows.Next() {
		var it ChecklistItem
		if err := rows.Scan(&it.ID, &it.Content, &it.Done, &it.Position); err != nil {
			return nil, err
		}
		it.Title = it.Content
		c.Items = append(c.Items, it)
	}
	return &c, rows.Err()
}

// ChecklistItems lists the items of one checklist in display order.
func (s *Store) ChecklistItems(ctx context.Context, checklistID int) ([]ChecklistItem, error) {
	c, err := s.ChecklistByID(ctx, checklistID)
	if err != nil {
		return nil, err
	}
	return c.Items, nil
}

// ChecklistItemByID loads one item.
func (s *Store) ChecklistItemByID(ctx context.Context, id int) (*ChecklistItem, error) {
	var it ChecklistItem
	err := s.Pool.QueryRow(ctx, `SELECT id,title,done,position FROM issue_checklist_item WHERE id=$1`, id).
		Scan(&it.ID, &it.Content, &it.Done, &it.Position)
	it.Title = it.Content
	return &it, err
}

// CreateChecklist adds a checklist.
func (s *Store) CreateChecklist(ctx context.Context, issueID int, title string) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO issue_checklist(issue_id,title,position)
		VALUES($1,$2,COALESCE((SELECT max(position)+1000 FROM issue_checklist WHERE issue_id=$1),1000)) RETURNING id`, issueID, title).Scan(&id)
	return id, err
}

// RenameChecklist changes a checklist title.
func (s *Store) RenameChecklist(ctx context.Context, id int, title string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE issue_checklist SET title=$2 WHERE id=$1`, id, title)
	return err
}

// DeleteChecklist removes a checklist.
func (s *Store) DeleteChecklist(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_checklist WHERE id=$1`, id)
	return err
}

// AddChecklistItem appends an item. The database column stays "title".
func (s *Store) AddChecklistItem(ctx context.Context, checklistID int, content string) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO issue_checklist_item(checklist_id,title,position)
		VALUES($1,$2,COALESCE((SELECT max(position)+100 FROM issue_checklist_item WHERE checklist_id=$1),100)) RETURNING id`,
		checklistID, content).Scan(&id)
	return id, err
}

// UpdateChecklistItem toggles or renames an item.
func (s *Store) UpdateChecklistItem(ctx context.Context, id int, content *string, done *bool) error {
	if content != nil {
		if _, err := s.Pool.Exec(ctx, `UPDATE issue_checklist_item SET title=$2 WHERE id=$1`, id, *content); err != nil {
			return err
		}
	}
	if done != nil {
		if _, err := s.Pool.Exec(ctx, `UPDATE issue_checklist_item SET done=$2 WHERE id=$1`, id, *done); err != nil {
			return err
		}
	}
	return nil
}

// DeleteChecklistItem removes an item.
func (s *Store) DeleteChecklistItem(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_checklist_item WHERE id=$1`, id)
	return err
}

// ---------------- worklogs ----------------

type Worklog struct {
	ID        int       `json:"id"`
	IssueID   int       `json:"issueId"`
	UserID    *string   `json:"userId,omitempty"`
	UserName  *string   `json:"userName,omitempty"`
	Minutes   int       `json:"minutes"`
	Note      string    `json:"note"`
	StartedAt time.Time `json:"startedAt"`
}

// Worklogs lists time entries.
func (s *Store) Worklogs(ctx context.Context, issueID int) ([]Worklog, error) {
	rows, err := s.Pool.Query(ctx, `SELECT w.id,w.issue_id,w.user_id,u.name,w.minutes,w.note,w.started_at
		FROM issue_worklog w LEFT JOIN "user" u ON u.id=w.user_id WHERE w.issue_id=$1 ORDER BY w.started_at DESC`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Worklog{}
	for rows.Next() {
		var w Worklog
		if err := rows.Scan(&w.ID, &w.IssueID, &w.UserID, &w.UserName, &w.Minutes, &w.Note, &w.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// AddWorklog stores a time entry.
func (s *Store) AddWorklog(ctx context.Context, issueID int, userID string, minutes int, note string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO issue_worklog(issue_id,user_id,minutes,note) VALUES($1,$2,$3,$4)`, issueID, userID, minutes, note)
	return err
}

// DeleteWorklog removes an entry.
func (s *Store) DeleteWorklog(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM issue_worklog WHERE id=$1`, id)
	return err
}

// IssueCycleHistory lists the cycles an issue belonged to.
func (s *Store) IssueCycleHistory(ctx context.Context, issueID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT ic.cycle_id,c.name,ic.entered_at,ic.left_at FROM issue_cycle ic
		JOIN cycle c ON c.id=ic.cycle_id WHERE ic.issue_id=$1 ORDER BY ic.entered_at`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var name string
		var entered time.Time
		var left *time.Time
		if err := rows.Scan(&id, &name, &entered, &left); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"cycleId": id, "name": name, "enteredAt": entered, "leftAt": left})
	}
	return out, rows.Err()
}

// RunsForIssue lists agent runs for an issue.
func (s *Store) RunsForIssue(ctx context.Context, issueID int) ([]AgentRun, error) {
	rows, err := s.Pool.Query(ctx, runSelect+` WHERE r.issue_id=$1 ORDER BY r.id DESC`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentRun{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// ShareIssue sets or clears a public share token.
func (s *Store) ShareIssue(ctx context.Context, issueID int, token *string, extended bool, expires *time.Time) error {
	if token == nil {
		_, err := s.Pool.Exec(ctx, `UPDATE issue SET share_token=NULL,share_extended=false,share_expires_at=NULL WHERE id=$1`, issueID)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE issue SET share_token=$2,share_extended=$3,share_expires_at=$4 WHERE id=$1`,
		issueID, token, extended, expires)
	return err
}

// ChecklistIssueID returns the issue that owns a checklist.
func (s *Store) ChecklistIssueID(ctx context.Context, id int) (int, error) {
	var issueID int
	err := s.Pool.QueryRow(ctx, `SELECT issue_id FROM issue_checklist WHERE id=$1`, id).Scan(&issueID)
	return issueID, err
}

// ChecklistItemIssueID returns the issue that owns a checklist item.
func (s *Store) ChecklistItemIssueID(ctx context.Context, id int) (int, error) {
	var issueID int
	err := s.Pool.QueryRow(ctx, `SELECT c.issue_id FROM issue_checklist_item i
		JOIN issue_checklist c ON c.id=i.checklist_id WHERE i.id=$1`, id).Scan(&issueID)
	return issueID, err
}
