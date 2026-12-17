package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

// IssueIDsForGitLink returns the issues linked to a provider pull request or
// issue number, used when an inbound git webhook changes its state.
func (s *Store) IssueIDsForGitLink(ctx context.Context, provider, repo string, number int) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT issue_id FROM git_issue_link
		WHERE lower(provider)=lower($1) AND lower(repo)=lower($2) AND number=$3`, provider, repo, number)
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

// WebhookDeliveriesPage lists deliveries newest first with keyset paging.
// before is the last id of the previous page; next is nil on the last page.
func (s *Store) WebhookDeliveriesPage(ctx context.Context, webhookID int, before *int, limit int) ([]map[string]any, *int, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 50 {
		limit = 50
	}
	args := []any{webhookID}
	q := `SELECT id,event_id::text,event_type,status,attempts,payload,response_status,response_body,
		last_error,next_attempt_at,created_at FROM webhook_delivery WHERE webhook_id=$1`
	if before != nil && *before > 0 {
		args = append(args, *before)
		q += ` AND id < $2`
	}
	args = append(args, limit+1)
	q += ` ORDER BY id DESC LIMIT $` + itoa(len(args))
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	type row struct {
		id            int
		eventID       string
		eventType     string
		status        string
		attempts      int
		payload       []byte
		responseCode  sql.NullInt64
		responseBody  sql.NullString
		lastError     sql.NullString
		nextAttemptAt time.Time
		createdAt     time.Time
	}
	all := []row{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.eventID, &r.eventType, &r.status, &r.attempts, &r.payload,
			&r.responseCode, &r.responseBody, &r.lastError, &r.nextAttemptAt, &r.createdAt); err != nil {
			return nil, nil, err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	var next *int
	if len(all) > limit {
		all = all[:limit]
		last := all[len(all)-1].id
		next = &last
	}
	out := []map[string]any{}
	for _, r := range all {
		var payload any
		if len(r.payload) > 0 {
			_ = json.Unmarshal(r.payload, &payload)
		}
		var responseStatus any
		if r.responseCode.Valid {
			responseStatus = int(r.responseCode.Int64)
		}
		var responseBody any
		if r.responseBody.Valid {
			responseBody = r.responseBody.String
		}
		var lastError any
		if r.lastError.Valid {
			lastError = r.lastError.String
		}
		out = append(out, map[string]any{
			"id": r.id, "eventId": r.eventID, "eventType": r.eventType, "status": r.status,
			"attempts": r.attempts, "payload": payload, "responseStatus": responseStatus,
			"responseBody": responseBody, "lastError": lastError,
			"nextAttemptAt": r.nextAttemptAt, "createdAt": r.createdAt,
		})
	}
	return out, next, nil
}

// ResetWebhookFailures clears the failure counter after a successful delivery.
func (s *Store) ResetWebhookFailures(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE webhook SET consecutive_failures=0 WHERE id=$1`, id)
	return err
}

// RecordGitRepositoryEvent remembers the last webhook event for a repository
// so project settings can list repositories that have delivered events.
func (s *Store) RecordGitRepositoryEvent(ctx context.Context, projectID int, repo, provider string) error {
	repo = strings.TrimSpace(repo)
	if repo == "" {
		return nil
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO git_repository_event(project_id,repo,provider,last_event_at)
		VALUES($1,$2,$3,now())
		ON CONFLICT (project_id,repo) DO UPDATE SET provider=EXCLUDED.provider,last_event_at=now()`,
		projectID, repo, provider)
	return err
}

// GitRepositoryEvents lists repositories that have delivered events for a project.
func (s *Store) GitRepositoryEvents(ctx context.Context, projectID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT repo,provider,last_event_at FROM git_repository_event
		WHERE project_id=$1 ORDER BY lower(repo)`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var repo, provider string
		var at time.Time
		if err := rows.Scan(&repo, &provider, &at); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"repo": repo, "provider": provider, "lastEventAt": at})
	}
	return out, rows.Err()
}

// UpdateGitLinkStateForRepoNumber updates state/title on any dev link matching
// a repository issue/PR number within a project.
func (s *Store) UpdateGitLinkStateForRepoNumber(ctx context.Context, projectID int, provider, repo string, number int, state, title string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE git_issue_link SET state=$4,
		title=CASE WHEN $5<>'' THEN $5 ELSE title END, updated_at=now()
		WHERE issue_id IN (SELECT id FROM issue WHERE project_id=$1)
		  AND provider=$2 AND repo=$3 AND number=$6`, projectID, provider, repo, state, title, number)
	return err
}

// LinkedIssueIDsForGit finds local issues linked to a repository issue/PR number.
func (s *Store) LinkedIssueIDsForGit(ctx context.Context, projectID int, provider, repo string, number int) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT l.issue_id FROM git_issue_link l
		JOIN issue i ON i.id=l.issue_id
		WHERE i.project_id=$1 AND l.provider=$2 AND l.repo=$3 AND l.number=$4`,
		projectID, provider, repo, number)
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
