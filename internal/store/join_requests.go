package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---------------- join requests ----------------

// JoinableWorkspaceWhere keeps the workspaces a person may ask to join: open
// ones with an owner to answer, and none they already belong to.
const joinableWorkspaceWhere = `NOT EXISTS (SELECT 1 FROM workspace_manager m WHERE m.workspace_id=w.id AND m.user_id=$1)
	AND EXISTS (SELECT 1 FROM workspace_manager m WHERE m.workspace_id=w.id AND m.role='owner')
	AND NOT EXISTS (SELECT 1 FROM team_member tm JOIN team t ON t.id=tm.team_id WHERE t.workspace_id=w.id AND tm.user_id=$1)`

// JoinableWorkspaces lists the workspaces a person may ask to join, with
// whether they already asked. A search matches the name and returns up to ten.
func (s *Store) JoinableWorkspaces(ctx context.Context, userID, search string) ([]map[string]any, int, error) {
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM workspace w WHERE `+joinableWorkspaceWhere, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	requestOf := `(SELECT jr.id FROM workspace_join_request jr WHERE jr.workspace_id=w.id AND jr.user_id=$1
		AND jr.status IN ('pending','declined') LIMIT 1)`
	people := `(SELECT count(DISTINCT tm.user_id) FROM team_member tm JOIN team t ON t.id=tm.team_id
		WHERE t.workspace_id=w.id AND tm.role<>'agent')`
	q := `SELECT w.id,w.name,w.color,w.image,` + requestOf + ` AS request_id FROM workspace w WHERE ` + joinableWorkspaceWhere
	args := []any{userID}
	term := strings.TrimSpace(search)
	if term != "" {
		args = append(args, "%"+term+"%")
		q += ` AND w.name ILIKE $2 ORDER BY ` + people + ` DESC, w.name, w.id LIMIT 10`
	} else {
		q += ` ORDER BY (` + requestOf + `) IS NULL, ` + people + ` DESC, w.name, w.id`
	}
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id int
		var name string
		var color, image sql.NullString
		var requestID sql.NullInt64
		if err := rows.Scan(&id, &name, &color, &image, &requestID); err != nil {
			return nil, 0, err
		}
		items = append(items, map[string]any{
			"id": id, "name": name, "color": nullString(color), "image": nullString(image),
			"requested": requestID.Valid,
		})
	}
	return items, total, rows.Err()
}

// JoinTargets keeps the ids among ids that the person may ask to join.
func (s *Store) JoinTargets(ctx context.Context, userID string, ids []int) ([]int, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := []any{userID}
	args = append(args, intsToAny(ids)...)
	marks := placeholderRange(2, len(ids))
	rows, err := s.Pool.Query(ctx, `SELECT w.id FROM workspace w WHERE `+joinableWorkspaceWhere+` AND w.id IN (`+marks+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// CreateJoinRequests files a request for each workspace, replacing an earlier
// accepted one. It returns the requests filed, so one already asked is not
// among them.
func (s *Store) CreateJoinRequests(ctx context.Context, userID string, workspaceIDs []int) ([]map[string]any, error) {
	filed := []map[string]any{}
	for _, workspaceID := range workspaceIDs {
		var id int
		err := s.Pool.QueryRow(ctx, `INSERT INTO workspace_join_request(workspace_id,user_id)
			VALUES($1,$2)
			ON CONFLICT (workspace_id,user_id) DO UPDATE SET
				status='pending', project_id=NULL, role_id=NULL, responded_by_user_id=NULL,
				responded_at=NULL, created_at=now()
			WHERE workspace_join_request.status='accepted'
			RETURNING id`, workspaceID, userID).Scan(&id)
		if err == sql.ErrNoRows || IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		filed = append(filed, map[string]any{"id": id, "workspaceId": workspaceID})
	}
	return filed, nil
}

// NotifyJoinRequest tells the people who answer a workspace's requests about
// one, replacing the cards about an earlier answer to it.
func (s *Store) NotifyJoinRequest(ctx context.Context, workspaceID, joinRequestID int, requesterID string, recipientIDs []string) error {
	var actorName sql.NullString
	_ = s.Pool.QueryRow(ctx, `SELECT name FROM "user" WHERE id=$1`, requesterID).Scan(&actorName)
	_, _ = s.Pool.Exec(ctx, `DELETE FROM notification WHERE join_request_id=$1`, joinRequestID)
	for _, recipient := range recipientIDs {
		_, err := s.Pool.Exec(ctx, `INSERT INTO notification(user_id,workspace_id,join_request_id,type,actor_user_id,actor_name)
			VALUES($1,$2,$3,'join_request',$4,$5)`, recipient, workspaceID, joinRequestID, requesterID, actorName)
		if err != nil {
			return err
		}
	}
	return nil
}

// JoinRequestResponders lists the people who answer a workspace's requests.
func (s *Store) JoinRequestResponders(ctx context.Context, workspaceID int) []string {
	var mode string
	_ = s.Pool.QueryRow(ctx, `SELECT join_request_responders FROM workspace WHERE id=$1`, workspaceID).Scan(&mode)
	if mode == "" {
		mode = "owner"
	}
	where := `workspace_id=$1 AND role='owner'`
	if mode == "managers" {
		where = `workspace_id=$1`
	} else if mode == "chosen" {
		where = `workspace_id=$1 AND answers_join_requests=true`
	}
	rows, err := s.Pool.Query(ctx, `SELECT user_id FROM workspace_manager WHERE `+where+` ORDER BY user_id`, workspaceID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	if mode == "chosen" && len(out) == 0 {
		return s.JoinRequestRespondersOwner(ctx, workspaceID)
	}
	return out
}

func (s *Store) JoinRequestRespondersOwner(ctx context.Context, workspaceID int) []string {
	rows, err := s.Pool.Query(ctx, `SELECT user_id FROM workspace_manager WHERE workspace_id=$1 AND role='owner' ORDER BY user_id`, workspaceID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}

// AnswersJoinRequests reports whether the user answers a workspace's requests.
func (s *Store) AnswersJoinRequests(ctx context.Context, workspaceID int, userID string) bool {
	for _, id := range s.JoinRequestResponders(ctx, workspaceID) {
		if id == userID {
			return true
		}
	}
	return false
}

// JoinRequestByID loads one request as the person who answers it sees it.
func (s *Store) JoinRequestByID(ctx context.Context, id int) (map[string]any, error) {
	var (
		status                                     string
		createdAt                                  time.Time
		respondedAt                                sql.NullTime
		workspaceID                                int
		workspaceName, workspaceSlug               string
		requesterID, requesterName, requesterEmail string
		requesterImage                             sql.NullString
		requesterVerified                          bool
		requesterCreated                           time.Time
		responderName, responderImage              sql.NullString
		projectID                                  sql.NullInt64
		projectKey, projectName                    sql.NullString
		roleName                                   sql.NullString
	)
	err := s.Pool.QueryRow(ctx, `SELECT jr.id,jr.status,jr.created_at,jr.responded_at,
		w.id,w.name,w.slug,
		u.id,u.name,u.email,u.image,u.email_verified,u.created_at,
		ru.name,ru.image, p.id,p.key,p.name, tr.name
		FROM workspace_join_request jr
		JOIN workspace w ON w.id=jr.workspace_id
		JOIN "user" u ON u.id=jr.user_id
		LEFT JOIN "user" ru ON ru.id=jr.responded_by_user_id
		LEFT JOIN project p ON p.id=jr.project_id
		LEFT JOIN team_role tr ON tr.id=jr.role_id
		WHERE jr.id=$1`, id).Scan(&id, &status, &createdAt, &respondedAt,
		&workspaceID, &workspaceName, &workspaceSlug,
		&requesterID, &requesterName, &requesterEmail, &requesterImage, &requesterVerified, &requesterCreated,
		&responderName, &responderImage, &projectID, &projectKey, &projectName, &roleName)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var responded any
	if respondedAt.Valid {
		responded = respondedAt.Time.UTC().Format(time.RFC3339)
	}
	var project any
	if projectID.Valid {
		project = map[string]any{"id": projectID.Int64, "key": projectKey.String, "name": projectName.String}
	}
	var requesterImageOut any
	if requesterImage.Valid {
		requesterImageOut = AvatarImage(requesterID, &requesterImage.String)
	}
	return map[string]any{
		"id": id, "status": status,
		"createdAt": createdAt.UTC().Format(time.RFC3339), "respondedAt": responded,
		"workspaceId": workspaceID, "workspaceName": workspaceName, "workspaceSlug": workspaceSlug,
		"requester": map[string]any{
			"id": requesterID, "name": requesterName, "email": requesterEmail,
			"image": requesterImageOut, "emailVerified": requesterVerified,
			"createdAt": requesterCreated.UTC().Format(time.RFC3339),
		},
		"respondedByName":  nullString(responderName),
		"respondedByImage": nullString(responderImage),
		"project":          project,
		"roleName":         nullString(roleName),
	}, nil
}

// AcceptJoinRequest puts the requester into a project on a role and into its
// team as a member.
func (s *Store) AcceptJoinRequest(ctx context.Context, id int, responderID string, projectID int, roleID *int) (map[string]any, error) {
	var requesterID, status string
	var workspaceID int
	err := s.Pool.QueryRow(ctx, `SELECT user_id,workspace_id,status FROM workspace_join_request WHERE id=$1`, id).
		Scan(&requesterID, &workspaceID, &status)
	if err != nil {
		return nil, ErrNotFound
	}
	if status != "pending" {
		return nil, fmt.Errorf("answered")
	}
	var teamID int
	var projectWorkspace int
	var archivedAt sql.NullTime
	err = s.Pool.QueryRow(ctx, `SELECT p.team_id,t.workspace_id,p.archived_at FROM project p JOIN team t ON t.id=p.team_id WHERE p.id=$1`, projectID).
		Scan(&teamID, &projectWorkspace, &archivedAt)
	if err != nil || projectWorkspace != workspaceID || archivedAt.Valid {
		return nil, fmt.Errorf("project")
	}
	if roleID == nil {
		var defID sql.NullInt64
		_ = s.Pool.QueryRow(ctx, `SELECT id FROM team_role WHERE (team_id=$1 OR team_id IS NULL) AND is_default=true ORDER BY team_id IS NULL LIMIT 1`, teamID).Scan(&defID)
		if defID.Valid {
			v := int(defID.Int64)
			roleID = &v
		}
	} else {
		var exists bool
		_ = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM team_role WHERE id=$1 AND (team_id=$2 OR team_id IS NULL))`, *roleID, teamID).Scan(&exists)
		if !exists {
			return nil, fmt.Errorf("role")
		}
	}
	var already bool
	_ = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM project_member WHERE project_id=$1 AND user_id=$2)`, projectID, requesterID).Scan(&already)
	if already {
		return nil, fmt.Errorf("member")
	}
	err = s.Tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE workspace_join_request SET status='accepted', project_id=$2, role_id=$3,
			responded_by_user_id=$4, responded_at=now() WHERE id=$1 AND status='pending'`, id, projectID, NullInt(roleID), responderID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("answered")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO team_member(team_id,user_id,role,source) VALUES($1,$2,'member','join_request')
			ON CONFLICT (team_id,user_id) DO NOTHING`, teamID, requesterID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO project_member(project_id,user_id,role,role_id,source) VALUES($1,$2,'member',$3,'join_request')
			ON CONFLICT (project_id,user_id) DO NOTHING`, projectID, requesterID, NullInt(roleID))
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.JoinRequestByID(ctx, id)
}

// DeclineJoinRequest declines a pending request.
func (s *Store) DeclineJoinRequest(ctx context.Context, id int, responderID string) (map[string]any, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE workspace_join_request SET status='declined',
		responded_by_user_id=$2, responded_at=now() WHERE id=$1 AND status='pending'`, id, responderID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, fmt.Errorf("answered")
	}
	return s.JoinRequestByID(ctx, id)
}

// ReopenJoinRequest takes a decline back.
func (s *Store) ReopenJoinRequest(ctx context.Context, id int) (map[string]any, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE workspace_join_request SET status='pending',
		responded_by_user_id=NULL, responded_at=NULL WHERE id=$1 AND status='declined'`, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, fmt.Errorf("reopen")
	}
	return s.JoinRequestByID(ctx, id)
}

// WorkspaceJoinRequests lists the requests filed to a workspace.
func (s *Store) WorkspaceJoinRequests(ctx context.Context, workspaceID int) ([]map[string]any, error) {
	return s.joinRequestsWhere(ctx, `jr.workspace_id=$1`, workspaceID)
}

// JoinRequestsForResponder lists the requests to the workspaces a person
// answers, and the ones they filed themselves.
func (s *Store) JoinRequestsForResponder(ctx context.Context, userID string) ([]map[string]any, error) {
	return s.joinRequestsWhere(ctx, `(jr.user_id=$1 OR EXISTS (SELECT 1 FROM workspace w JOIN workspace_manager m
		ON m.workspace_id=w.id WHERE w.id=jr.workspace_id AND m.user_id=$1
		AND (w.join_request_responders<>'chosen' OR m.answers_join_requests=true
			OR (w.join_request_responders='owner' AND m.role='owner'))))`, userID)
}

func (s *Store) joinRequestsWhere(ctx context.Context, where string, arg any) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT jr.id FROM workspace_join_request jr WHERE `+where+` ORDER BY jr.created_at DESC, jr.id DESC LIMIT 200`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	out := []map[string]any{}
	for _, id := range ids {
		if item, err := s.JoinRequestByID(ctx, id); err == nil {
			out = append(out, item)
		}
	}
	return out, rows.Err()
}

// SetJoinRequestResponders stores who answers a workspace's requests and, for
// the chosen mode, which managers are picked.
func (s *Store) SetJoinRequestResponders(ctx context.Context, workspaceID int, mode string, chosen []string) error {
	if _, err := s.Pool.Exec(ctx, `UPDATE workspace SET join_request_responders=$2 WHERE id=$1`, workspaceID, mode); err != nil {
		return err
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE workspace_manager SET answers_join_requests=false WHERE workspace_id=$1`, workspaceID); err != nil {
		return err
	}
	for _, userID := range chosen {
		if _, err := s.Pool.Exec(ctx, `UPDATE workspace_manager SET answers_join_requests=true WHERE workspace_id=$1 AND user_id=$2`, workspaceID, userID); err != nil {
			return err
		}
	}
	return nil
}

func nullString(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func intsToAny(ids []int) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

func placeholderRange(from, n int) string {
	parts := make([]string, n)
	for i := 0; i < n; i++ {
		parts[i] = fmt.Sprintf("$%d", from+i)
	}
	return strings.Join(parts, ",")
}
