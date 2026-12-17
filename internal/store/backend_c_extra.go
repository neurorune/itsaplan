package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ---------------- webhook delivery history ----------------

// WebhookDeliveriesPage returns one newest-first page of deliveries using a keyset
// cursor on the delivery id. The returned cursor is the last id on the page when
// another page exists, otherwise nil.
func (s *Store) WebhookDeliveriesPage(ctx context.Context, webhookID int, before *int, limit int) ([]map[string]any, *int, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 50 {
		limit = 50
	}
	args := []any{webhookID}
	q := `SELECT id,event_id,event_type,status,attempts,payload,response_status,response_body,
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
	out := []map[string]any{}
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
			"id":             r.id,
			"eventId":        r.eventID,
			"eventType":      r.eventType,
			"status":         r.status,
			"attempts":       r.attempts,
			"payload":        payload,
			"responseStatus": responseStatus,
			"responseBody":   responseBody,
			"lastError":      lastError,
			"nextAttemptAt":  r.nextAttemptAt,
			"createdAt":      r.createdAt,
		})
	}
	return out, next, nil
}

// ResetWebhookFailures clears the consecutive failure counter when a webhook is
// re-enabled, matching upstream's toggle-on behaviour.
func (s *Store) ResetWebhookFailures(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE webhook SET consecutive_failures=0 WHERE id=$1`, id)
	return err
}

// ---------------- git events / repositories ----------------

// RecordGitRepositoryEvent remembers the last webhook event for a repository so
// project settings can list repositories that have delivered events.
func (s *Store) RecordGitRepositoryEvent(ctx context.Context, projectID int, repo, provider string) error {
	repo = strings.TrimSpace(repo)
	if repo == "" {
		return nil
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO git_repository_event(project_id,repo,provider,last_event_at)
		VALUES($1,$2,$3,CURRENT_TIMESTAMP)
		ON CONFLICT(project_id,repo) DO UPDATE SET provider=EXCLUDED.provider,last_event_at=CURRENT_TIMESTAMP`,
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

// UpdateGitLinkStateForRepoNumber updates state/title on any dev link matching a
// repository issue/PR number within a project.
func (s *Store) UpdateGitLinkStateForRepoNumber(ctx context.Context, projectID int, provider, repo string, number int, state, title string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE git_issue_link SET state=$4,
		title=CASE WHEN $5<>'' THEN $5 ELSE title END, updated_at=CURRENT_TIMESTAMP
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

// GitRepositoriesForConnection lists repositories attached to one connection. When
// projectID is non-zero the list is narrowed to that project.
func (s *Store) GitRepositoriesForConnection(ctx context.Context, connectionID, projectID int) ([]GitRepositoryRow, error) {
	q := `SELECT r.id,r.project_id,r.connection_id,r.provider,COALESCE(r.external_id,''),
		CASE WHEN r.full_name<>'' THEN r.full_name ELSE COALESCE(r.owner_name,'')||CASE WHEN r.owner_name<>'' THEN '/' ELSE '' END||COALESCE(r.repo_name,'') END,
		COALESCE(NULLIF(r.web_url,''),NULLIF(r.owner_name||'/'||r.repo_name,''),r.full_name,''),
		COALESCE(c.provider,r.provider),COALESCE(c.base_url,''),COALESCE(r.status,'connected'),r.last_error,
		COALESCE(r.issue_sync,'off'),r.issue_column_id,COALESCE(r.issue_comments,false),COALESCE(r.issue_comments_push,false),
		COALESCE(r.label_mappings,'[]'),r.created_at,COALESCE(r.updated_at,r.created_at)
		FROM git_repository r LEFT JOIN git_provider_connection c ON c.id=r.connection_id
		WHERE r.connection_id=$1`
	args := []any{connectionID}
	if projectID > 0 {
		args = append(args, projectID)
		q += ` AND r.project_id=$2`
	}
	q += ` ORDER BY lower(r.full_name), r.id`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GitRepositoryRow{}
	for rows.Next() {
		var r GitRepositoryRow
		var connProvider, baseURL, webURL string
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.ConnectionID, &r.Provider, &r.ExternalID, &r.FullName,
			&webURL, &connProvider, &baseURL, &r.Status, &r.LastError, &r.IssueSync, &r.IssueColumnID,
			&r.IssueComments, &r.IssueCommentsPush, &r.LabelMappings, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		_ = connProvider
		r.BaseURL = baseURL
		if r.BaseURL == "" {
			r.BaseURL = defaultGitBaseURL(r.Provider)
		}
		if webURL == "" || !strings.HasPrefix(webURL, "http") {
			webURL = strings.TrimRight(r.BaseURL, "/") + "/" + r.FullName
		}
		r.WebURL = webURL
		out = append(out, r)
	}
	return out, rows.Err()
}

// TeamSyncedRepositoriesForConnection groups repositories attached to a team
// connection by repository, with the team's projects that use each.
func (s *Store) TeamSyncedRepositoriesForConnection(ctx context.Context, teamID, connectionID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT COALESCE(NULLIF(r.external_id,''),r.full_name),
		r.full_name,r.provider,COALESCE(NULLIF(r.web_url,''),''),
		COALESCE(NULLIF(r.connection_id,0),0),c.base_url,p.id,p.name
		FROM git_repository r
		JOIN project p ON p.id=r.project_id
		LEFT JOIN git_provider_connection c ON c.id=r.connection_id
		WHERE p.team_id=$1 AND r.connection_id=$2
		ORDER BY lower(r.full_name), p.name`, teamID, connectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type agg struct {
		key      string
		external string
		fullName string
		provider string
		baseURL  string
		projects []map[string]any
	}
	order := []string{}
	byKey := map[string]*agg{}
	for rows.Next() {
		var key, fullName, provider, webURL, baseURL string
		var connID, projectID int
		var projectName string
		if err := rows.Scan(&key, &fullName, &provider, &webURL, &connID, &baseURL, &projectID, &projectName); err != nil {
			return nil, err
		}
		_ = connID
		if baseURL == "" {
			baseURL = defaultGitBaseURL(provider)
		}
		if webURL == "" {
			webURL = strings.TrimRight(baseURL, "/") + "/" + fullName
		}
		a := byKey[key]
		if a == nil {
			a = &agg{key: key, external: key, fullName: fullName, provider: provider, baseURL: baseURL,
				projects: []map[string]any{}}
			byKey[key] = a
			order = append(order, key)
		}
		a.projects = append(a.projects, map[string]any{"id": projectID, "name": projectName})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, key := range order {
		a := byKey[key]
		out = append(out, map[string]any{
			"externalId": a.external, "fullName": a.fullName, "webUrl": a.baseURL + "/" + a.fullName,
			"projects": a.projects,
		})
	}
	return out, nil
}

// UserSyncedRepositoriesForHost lists repositories on a host that projects the user
// belongs to sync with, grouped by repository.
func (s *Store) UserSyncedRepositoriesForHost(ctx context.Context, userID, baseURL string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT COALESCE(NULLIF(r.external_id,''),r.full_name),
		r.full_name,r.provider,COALESCE(NULLIF(r.web_url,''),''),p.id,p.name
		FROM git_repository r
		JOIN project p ON p.id=r.project_id
		JOIN project_member pm ON pm.project_id=p.id AND pm.user_id=$1
		LEFT JOIN git_provider_connection c ON c.id=r.connection_id
		WHERE c.base_url=$2
		ORDER BY lower(r.full_name), p.name`, userID, baseURL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	order := []string{}
	byKey := map[string]map[string]any{}
	projects := map[string][]map[string]any{}
	for rows.Next() {
		var key, fullName, provider, webURL, projectName string
		var projectID int
		if err := rows.Scan(&key, &fullName, &provider, &webURL, &projectID, &projectName); err != nil {
			return nil, err
		}
		if webURL == "" {
			webURL = strings.TrimRight(baseURL, "/") + "/" + fullName
		}
		if _, ok := byKey[key]; !ok {
			byKey[key] = map[string]any{
				"externalId": key, "fullName": fullName, "webUrl": webURL,
			}
			order = append(order, key)
		}
		projects[key] = append(projects[key], map[string]any{"id": projectID, "name": projectName})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, key := range order {
		item := byKey[key]
		item["projects"] = projects[key]
		out = append(out, item)
	}
	return out, nil
}

// ---------------- issue import drafts ----------------

// ChatAttachmentByID loads a chat attachment and its storage key by numeric id.
// Import drafts reference the attachment by id rather than public id.
func (s *Store) ChatAttachmentByID(ctx context.Context, id int) (*ChatAttachment, string, error) {
	var a ChatAttachment
	var key string
	err := s.Pool.QueryRow(ctx, `SELECT id,public_id,project_id,filename,content_type,size_bytes,created_at,storage_key
		FROM chat_attachment WHERE id=$1`, id).
		Scan(&a.ID, &a.PublicID, &a.ProjectID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt, &key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return &a, key, nil
}

// IssueImportRow is an issue import draft joined with its chat attachment.
type IssueImportRow struct {
	ID           string
	ProjectID    int
	AttachmentID int
	StorageKey   string
	Filename     string
	ContentType  string
	SizeBytes    int64
	Status       string
	Mapping      map[string]any
	ErrorText    *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// CreateIssueImport stores a draft pointing at an uploaded chat attachment.
func (s *Store) CreateIssueImport(ctx context.Context, projectID, attachmentID int, mapping any) (*IssueImportRow, error) {
	var id string
	err := s.Pool.QueryRow(ctx, `INSERT INTO issue_import(project_id,attachment_id,status,mapping,created_at,updated_at)
		VALUES($1,$2,'mapped',$3,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) RETURNING public_id`,
		projectID, attachmentID, JSON(mapping)).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.IssueImportByPublicID(ctx, id)
}

// IssueImportByPublicID loads a draft and its attachment metadata.
func (s *Store) IssueImportByPublicID(ctx context.Context, publicID string) (*IssueImportRow, error) {
	var r IssueImportRow
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT i.public_id,i.project_id,i.attachment_id,a.storage_key,a.filename,
		a.content_type,a.size_bytes,i.status,COALESCE(i.mapping,'{}'),i.error_text,i.created_at,i.updated_at
		FROM issue_import i JOIN chat_attachment a ON a.id=i.attachment_id
		WHERE i.public_id=$1`, publicID).
		Scan(&r.ID, &r.ProjectID, &r.AttachmentID, &r.StorageKey, &r.Filename, &r.ContentType,
			&r.SizeBytes, &r.Status, &raw, &r.ErrorText, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.Mapping = map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &r.Mapping)
	}
	return &r, nil
}

// ClaimIssueImport atomically moves a mapped draft to confirmed. It returns false
// when the draft was not in the mapped state.
func (s *Store) ClaimIssueImport(ctx context.Context, publicID string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE issue_import SET status='confirmed',updated_at=CURRENT_TIMESTAMP
		WHERE public_id=$1 AND status='mapped'`, publicID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// SetIssueImportStatus updates a draft's status and optional error text.
func (s *Store) SetIssueImportStatus(ctx context.Context, publicID, status string, errorText *string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE issue_import SET status=$2,
		error_text=COALESCE($3,error_text),updated_at=CURRENT_TIMESTAMP WHERE public_id=$1`,
		publicID, status, NullStr(errorText))
	return err
}
