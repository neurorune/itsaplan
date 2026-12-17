package store

import (
	"context"
	"time"
)

// issue_attachment

// Attachments lists an issue's uploaded files.
func (s *Store) Attachments(ctx context.Context, issueID int) ([]Attachment, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,public_id::text,issue_id,filename,content_type,size_bytes,created_at
		FROM issue_attachment WHERE issue_id=$1 ORDER BY id`, issueID)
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
		a.SetURL(attachmentURL(a.PublicID))
		out = append(out, a)
	}
	return out, rows.Err()
}

// attachmentURL is the no-auth raw link the web app renders for a file.
func attachmentURL(publicID string) string {
	if publicID == "" {
		return ""
	}
	return "/attachments/" + publicID + "/raw"
}

// AttachmentByPublicID loads one attachment and its storage key.
func (s *Store) AttachmentByPublicID(ctx context.Context, publicID string) (*Attachment, string, error) {
	var a Attachment
	var key string
	err := s.Pool.QueryRow(ctx, `SELECT id,public_id::text,issue_id,storage_key,filename,content_type,size_bytes,created_at
		FROM issue_attachment WHERE public_id::text=$1`, publicID).
		Scan(&a.ID, &a.PublicID, &a.IssueID, &key, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt)
	if err != nil {
		return nil, "", err
	}
	a.SetURL(attachmentURL(a.PublicID))
	return &a, key, nil
}

// CreateAttachment records an uploaded file.
func (s *Store) CreateAttachment(ctx context.Context, issueID int, storageKey, filename, contentType string, size int64, sourceURL string) (*Attachment, error) {
	var a Attachment
	var nilSource *string
	if sourceURL != "" {
		nilSource = &sourceURL
	}
	err := s.Pool.QueryRow(ctx, `INSERT INTO issue_attachment(issue_id,storage_key,filename,content_type,size_bytes,source_url,created_at)
		VALUES($1,$2,$3,$4,$5,$6,now()) RETURNING id,public_id::text,issue_id,filename,content_type,size_bytes,created_at`,
		issueID, storageKey, filename, contentType, size, nilSource).
		Scan(&a.ID, &a.PublicID, &a.IssueID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt)
	a.SetURL(attachmentURL(a.PublicID))
	return &a, err
}

// DeleteAttachment removes an attachment row and returns its storage key.
func (s *Store) DeleteAttachment(ctx context.Context, id int, issueID int) (string, error) {
	var key string
	err := s.Pool.QueryRow(ctx, `DELETE FROM issue_attachment WHERE id=$1 AND issue_id=$2 RETURNING storage_key`, id, issueID).Scan(&key)
	return key, err
}

// AttachmentStorageKeys returns every key used by an issue (for images endpoint).
func (s *Store) AttachmentStorageKeys(ctx context.Context, issueID int, imagesOnly bool) ([]string, error) {
	q := `SELECT storage_key FROM issue_attachment WHERE issue_id=$1`
	if imagesOnly {
		q += ` AND content_type LIKE 'image/%'`
	}
	rows, err := s.Pool.Query(ctx, q+` ORDER BY id`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// UpdateWorklog edits an existing time entry.
func (s *Store) UpdateWorklog(ctx context.Context, id int, minutes *int, note *string, startedAt *time.Time) error {
	if minutes != nil {
		if _, err := s.Pool.Exec(ctx, `UPDATE issue_worklog SET minutes=$2 WHERE id=$1`, id, *minutes); err != nil {
			return err
		}
	}
	if note != nil {
		if _, err := s.Pool.Exec(ctx, `UPDATE issue_worklog SET note=$2 WHERE id=$1`, id, *note); err != nil {
			return err
		}
	}
	if startedAt != nil {
		if _, err := s.Pool.Exec(ctx, `UPDATE issue_worklog SET started_at=$2 WHERE id=$1`, id, *startedAt); err != nil {
			return err
		}
	}
	return nil
}

// WorklogIssue returns which issue a worklog belongs to (for permission checks).
func (s *Store) WorklogIssue(ctx context.Context, id int) (int, error) {
	var issueID int
	err := s.Pool.QueryRow(ctx, `SELECT issue_id FROM issue_worklog WHERE id=$1`, id).Scan(&issueID)
	return issueID, err
}

// ReorderFavorites stores an explicit favorite order.
func (s *Store) ReorderFavorites(ctx context.Context, userID string, issueIDs []int) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		for i, id := range issueIDs {
			if _, err := tx.Exec(ctx, `UPDATE issue_favorite SET position=$3 WHERE user_id=$1 AND issue_id=$2`, userID, id, i); err != nil {
				return err
			}
		}
		return nil
	})
}

// IsFavorite reports whether a user favorited an issue.
func (s *Store) IsFavorite(ctx context.Context, issueID int, userID string) bool {
	var ok bool
	s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM issue_favorite WHERE issue_id=$1 AND user_id=$2)`, issueID, userID).Scan(&ok)
	return ok
}

// IsWatching reports whether a user watches an issue.
func (s *Store) IsWatching(ctx context.Context, issueID int, userID string) bool {
	var ok bool
	s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM issue_watcher WHERE issue_id=$1 AND user_id=$2 AND subscribed)`, issueID, userID).Scan(&ok)
	return ok
}

// Watchers lists everyone watching an issue with user details.
func (s *Store) Watchers(ctx context.Context, issueID int) ([]User, error) {
	rows, err := s.Pool.Query(ctx, `SELECT u.id,u.name,u.email,u.email_verified,u.image,u.username,u.display_username,u.role,u.active,u.is_agent,u.last_seen_at,u.created_at,u.updated_at
		FROM issue_watcher w JOIN "user" u ON u.id=w.user_id WHERE w.issue_id=$1 AND w.subscribed ORDER BY u.name`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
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

// MoveIssueToProject renumbers an issue in the destination project.
func (s *Store) MoveIssueToProject(ctx context.Context, issueID, targetProjectID, targetColumnID int) (*IssueWithMeta, error) {
	err := s.Tx(ctx, func(tx pgxTx) error {
		var seq int
		if err := tx.QueryRow(ctx, `UPDATE project SET next_sequence=next_sequence+1 WHERE id=$1 RETURNING next_sequence-1`, targetProjectID).Scan(&seq); err != nil {
			return err
		}
		var typeID *int
		if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT id FROM issue_type WHERE project_id=$1 AND is_default LIMIT 1),(SELECT id FROM issue_type WHERE project_id=$1 LIMIT 1))`, targetProjectID).Scan(&typeID); err != nil {
			typeID = nil
		}
		tag, err := tx.Exec(ctx, `UPDATE issue SET project_id=$2,sequence_number=$3,column_id=$4,type_id=$5,cycle_id=NULL,initiative_id=NULL,parent_id=NULL,updated_at=now() WHERE id=$1`,
			issueID, targetProjectID, seq, targetColumnID, typeID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM issue_label WHERE issue_id=$1`, issueID); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.IssueByID(ctx, issueID)
}

// StaleIssueRuns counts active runs for an issue (used before delete).
func (s *Store) IssueActiveRunCount(ctx context.Context, issueID int) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM agent_run WHERE issue_id=$1 AND status IN ('queued','running')`, issueID).Scan(&n)
	return n, err
}

// ProjectActiveRunCount counts running agent runs in a project.
func (s *Store) ProjectActiveRunCount(ctx context.Context, projectID int) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM agent_run WHERE project_id=$1 AND status='running'`, projectID).Scan(&n)
	return n, err
}

// DeleteAttachmentByPublicID removes one attachment by its public id.
func (s *Store) DeleteAttachmentByPublicID(ctx context.Context, publicID string) (string, error) {
	var key string
	err := s.Pool.QueryRow(ctx, `DELETE FROM issue_attachment WHERE public_id::text=$1 RETURNING storage_key`, publicID).Scan(&key)
	return key, err
}

// ReplaceAttachmentContent swaps the file behind an attachment, keeping its
// public id and so its URL. It returns the updated row; the caller deletes the
// storage key it replaced.
func (s *Store) ReplaceAttachmentContent(ctx context.Context, publicID, storageKey, filename, contentType string, size int64) (*Attachment, error) {
	var a Attachment
	err := s.Pool.QueryRow(ctx, `UPDATE issue_attachment
		SET storage_key=$2,filename=$3,content_type=$4,size_bytes=$5
		WHERE public_id::text=$1
		RETURNING id,public_id::text,issue_id,filename,content_type,size_bytes,created_at`,
		publicID, storageKey, filename, contentType, size).
		Scan(&a.ID, &a.PublicID, &a.IssueID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	a.SetURL(attachmentURL(a.PublicID))
	return &a, nil
}
