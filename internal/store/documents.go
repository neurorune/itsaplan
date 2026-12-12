package store

import (
	"context"
	"time"
)

const docCols = `d.id,d.project_id,d.parent_id,d.title,d.content,d.icon,d.metadata,d.full_width,d.is_private,d.is_locked,
d.is_pinned,d.archived_at,d.position,d.version,d.owner_user_id,d.created_by_user_id,d.updated_by_user_id,
d.share_token,d.created_at,d.updated_at`

func scanDoc(row Scanner) (*Document, error) {
	var d Document
	var meta []byte
	err := row.Scan(&d.ID, &d.ProjectID, &d.ParentID, &d.Title, &d.Content, &d.Icon, &meta, &d.FullWidth,
		&d.IsPrivate, &d.IsLocked, &d.IsPinned, &d.ArchivedAt, &d.Position, &d.Version, &d.OwnerUserID,
		&d.CreatedByUserID, &d.UpdatedByUserID, &d.ShareToken, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	d.Metadata = map[string]any{}
	DecodeJSON(meta, &d.Metadata)
	return &d, nil
}

// Documents lists a project's documents. Archived selects the archive.
func (s *Store) Documents(ctx context.Context, projectID int, archived bool) ([]Document, error) {
	cond := "d.archived_at IS NULL"
	if archived {
		cond = "d.archived_at IS NOT NULL"
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+docCols+` FROM project_document d WHERE d.project_id=$1 AND `+cond+`
		ORDER BY d.is_pinned DESC, d.pin_position NULLS LAST, d.position, d.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// DocumentsForProjects lists documents across projects.
func (s *Store) DocumentsForProjects(ctx context.Context, projectIDs []int, limit int) ([]Document, error) {
	if len(projectIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+docCols+` FROM project_document d
		WHERE d.project_id=ANY($1) AND d.archived_at IS NULL ORDER BY d.updated_at DESC LIMIT $2`, projectIDs, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// DocumentByID loads a document.
func (s *Store) DocumentByID(ctx context.Context, id int) (*Document, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+docCols+` FROM project_document d WHERE d.id=$1`, id), scanDoc)
}

// DocumentByShareToken loads a shared document.
func (s *Store) DocumentByShareToken(ctx context.Context, token string) (*Document, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+docCols+` FROM project_document d WHERE d.share_token::text=$1
		AND (d.share_expires_at IS NULL OR d.share_expires_at>now())`, token), scanDoc)
}

// CreateDocument inserts a document.
func (s *Store) CreateDocument(ctx context.Context, d *Document, actorID string) error {
	if d.Metadata == nil {
		d.Metadata = map[string]any{}
	}
	d.OwnerUserID = &actorID
	d.CreatedByUserID = &actorID
	d.UpdatedByUserID = &actorID
	return s.Pool.QueryRow(ctx, `INSERT INTO project_document(project_id,parent_id,title,content,icon,metadata,full_width,
		is_private,is_locked,position,version,owner_user_id,created_by_user_id,updated_by_user_id,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,false,COALESCE((SELECT max(position)+1000 FROM project_document WHERE project_id=$1),1000),1,$9,$9,$9,now(),now())
		RETURNING id,position,version,created_at,updated_at`, d.ProjectID, d.ParentID, d.Title, d.Content, d.Icon,
		JSON(d.Metadata), d.FullWidth, d.IsPrivate, actorID).Scan(&d.ID, &d.Position, &d.Version, &d.CreatedAt, &d.UpdatedAt)
}

// UpdateDocument saves content and snapshots the previous version.
func (s *Store) UpdateDocument(ctx context.Context, d *Document, actorID string) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		var prev Document
		var meta []byte
		err := tx.QueryRow(ctx, `SELECT id,project_id,parent_id,title,content,icon,metadata,version FROM project_document WHERE id=$1 FOR UPDATE`, d.ID).
			Scan(&prev.ID, &prev.ProjectID, &prev.ParentID, &prev.Title, &prev.Content, &prev.Icon, &meta, &prev.Version)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_document_revision(document_id,version,title,content,icon,metadata,created_by_user_id)
			VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (document_id,version) DO NOTHING`,
			prev.ID, prev.Version, prev.Title, prev.Content, prev.Icon, meta, actorID); err != nil {
			return err
		}
		if d.Metadata == nil {
			d.Metadata = map[string]any{}
		}
		tag, err := tx.Exec(ctx, `UPDATE project_document SET title=$2,content=$3,icon=$4,metadata=$5,full_width=$6,
			is_private=$7,is_locked=$8,is_pinned=$9,parent_id=$10,version=version+1,updated_by_user_id=$11,updated_at=now()
			WHERE id=$1`, d.ID, d.Title, d.Content, d.Icon, JSON(d.Metadata), d.FullWidth, d.IsPrivate, d.IsLocked,
			d.IsPinned, d.ParentID, actorID)
		if err != nil {
			return err
		}
		_ = tag
		if err := tx.QueryRow(ctx, `SELECT version,updated_at FROM project_document WHERE id=$1`, d.ID).Scan(&d.Version, &d.UpdatedAt); err != nil {
			return err
		}
		return nil
	})
}

// DeleteDocument removes a document and its children.
func (s *Store) DeleteDocument(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM project_document WHERE id=$1`, id)
	return err
}

// ArchiveDocument archives a subtree.
func (s *Store) ArchiveDocument(ctx context.Context, id int, archived bool) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		if _, err := tx.Exec(ctx, `WITH RECURSIVE tree AS (
			SELECT id FROM project_document WHERE id=$1
			UNION ALL SELECT d.id FROM project_document d JOIN tree t ON d.parent_id=t.id)
			UPDATE project_document SET archived_at=CASE WHEN $2 THEN now() ELSE NULL END WHERE id IN (SELECT id FROM tree)`, id, archived); err != nil {
			return err
		}
		return nil
	})
}

// PinDocument toggles pinning and returns the new state.
func (s *Store) PinDocument(ctx context.Context, id int, pinned bool) (bool, error) {
	if pinned {
		_, err := s.Pool.Exec(ctx, `UPDATE project_document SET is_pinned=true, pin_position=EXTRACT(EPOCH FROM now()) WHERE id=$1`, id)
		return true, err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET is_pinned=false, pin_position=NULL WHERE id=$1`, id)
	return false, err
}

// DocumentRevisions lists previous versions.
func (s *Store) DocumentRevisions(ctx context.Context, docID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.id,r.version,r.title,r.created_at,u.name FROM project_document_revision r
		LEFT JOIN "user" u ON u.id=r.created_by_user_id WHERE r.document_id=$1 ORDER BY r.version DESC`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, version int
		var title string
		var created time.Time
		var author *string
		if err := rows.Scan(&id, &version, &title, &created, &author); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "version": version, "title": title, "createdAt": created, "authorName": author})
	}
	return out, rows.Err()
}

// DocumentRevision loads one version with content.
func (s *Store) DocumentRevision(ctx context.Context, docID, version int) (*Document, error) {
	var d Document
	var meta []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,document_id,title,content,icon,metadata,created_at FROM project_document_revision
		WHERE document_id=$1 AND version=$2`, docID, version).Scan(&d.ID, &d.ProjectID, &d.Title, &d.Content, &d.Icon, &meta, &d.CreatedAt)
	if err != nil {
		return nil, err
	}
	d.Metadata = map[string]any{}
	DecodeJSON(meta, &d.Metadata)
	return &d, nil
}

// RestoreDocumentRevision copies a revision into the live document.
func (s *Store) RestoreDocumentRevision(ctx context.Context, docID, version int, actorID string) error {
	rev, err := s.DocumentRevision(ctx, docID, version)
	if err != nil {
		return err
	}
	doc, err := s.DocumentByID(ctx, docID)
	if err != nil {
		return err
	}
	doc.Title, doc.Content, doc.Icon, doc.Metadata = rev.Title, rev.Content, rev.Icon, rev.Metadata
	return s.UpdateDocument(ctx, doc, actorID)
}

// SearchDocuments searches titles and content.
func (s *Store) SearchDocuments(ctx context.Context, projectIDs []int, q string, limit int) ([]Document, error) {
	if len(projectIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+docCols+` FROM project_document d
		WHERE d.project_id=ANY($1) AND d.archived_at IS NULL AND (d.title ILIKE '%'||$2||'%' OR d.content ILIKE '%'||$2||'%')
		ORDER BY d.updated_at DESC LIMIT $3`, projectIDs, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// ShareDocument sets or clears the share token.
func (s *Store) ShareDocument(ctx context.Context, id int, token *string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET share_token=$2 WHERE id=$1`, id, token)
	return err
}

// LinkedDocumentIssues lists issues linked to a document.
func (s *Store) LinkedDocumentIssues(ctx context.Context, docID int) ([]IssueWithMeta, error) {
	rows, err := s.Pool.Query(ctx, `SELECT i.project_id, i.id FROM project_document_issue di
		JOIN issue i ON i.id=di.issue_id WHERE di.document_id=$1`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IssueWithMeta
	for rows.Next() {
		var pid, id int
		if err := rows.Scan(&pid, &id); err != nil {
			return nil, err
		}
		x, err := s.IssueByID(ctx, id)
		if err != nil {
			continue
		}
		out = append(out, *x)
	}
	return out, rows.Err()
}

// LinkDocumentIssue links an issue.
func (s *Store) LinkDocumentIssue(ctx context.Context, docID, issueID int) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO project_document_issue(document_id,issue_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, docID, issueID)
	return err
}

// UnlinkDocumentIssue removes a link.
func (s *Store) UnlinkDocumentIssue(ctx context.Context, docID, issueID int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM project_document_issue WHERE document_id=$1 AND issue_id=$2`, docID, issueID)
	return err
}

// ---------------- document comments ----------------

// DocumentComments lists comment threads.
func (s *Store) DocumentComments(ctx context.Context, docID int) ([]DocumentComment, error) {
	rows, err := s.Pool.Query(ctx, `SELECT c.id::text,c.document_id,c.parent_id::text,c.author_id,u.name,c.body,c.quote,c.resolved_at,c.created_at
		FROM document_comment c LEFT JOIN "user" u ON u.id=c.author_id WHERE c.document_id=$1 ORDER BY c.created_at`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocumentComment{}
	for rows.Next() {
		var c DocumentComment
		if err := rows.Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.AuthorID, &c.AuthorName, &c.Body, &c.Quote, &c.ResolvedAt, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddDocumentComment inserts a comment.
func (s *Store) AddDocumentComment(ctx context.Context, c *DocumentComment, authorID string) error {
	c.AuthorID = &authorID
	return s.Pool.QueryRow(ctx, `INSERT INTO document_comment(document_id,parent_id,author_id,body,quote,selection_from,selection_to,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,now(),now()) RETURNING id::text,created_at`,
		c.DocumentID, c.ParentID, authorID, c.Body, c.Quote, nil, nil).Scan(&c.ID, &c.CreatedAt)
}

// ResolveDocumentComment toggles resolution.
func (s *Store) ResolveDocumentComment(ctx context.Context, id string, resolved bool, userID string) error {
	if resolved {
		_, err := s.Pool.Exec(ctx, `UPDATE document_comment SET resolved_at=now(), resolved_by_user_id=$2, updated_at=now() WHERE id=$1`, id, userID)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE document_comment SET resolved_at=NULL, resolved_by_user_id=NULL, updated_at=now() WHERE id=$1`, id)
	return err
}

// DeleteDocumentComment removes a comment.
func (s *Store) DeleteDocumentComment(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM document_comment WHERE id=$1`, id)
	return err
}

// ---------------- note boards ----------------

// NoteBoards lists a project's note boards.
func (s *Store) NoteBoards(ctx context.Context, projectID int) ([]NoteBoard, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,canvas,created_at,updated_at FROM note_board WHERE project_id=$1 ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NoteBoard{}
	for rows.Next() {
		var n NoteBoard
		var canvas []byte
		if err := rows.Scan(&n.ID, &n.ProjectID, &n.Name, &canvas, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		n.Canvas = map[string]any{}
		DecodeJSON(canvas, &n.Canvas)
		out = append(out, n)
	}
	return out, rows.Err()
}

// NoteBoardByID loads a board.
func (s *Store) NoteBoardByID(ctx context.Context, id int) (*NoteBoard, error) {
	var n NoteBoard
	var canvas []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,name,canvas,created_at,updated_at FROM note_board WHERE id=$1`, id).
		Scan(&n.ID, &n.ProjectID, &n.Name, &canvas, &n.CreatedAt, &n.UpdatedAt)
	if err != nil {
		return nil, err
	}
	n.Canvas = map[string]any{}
	DecodeJSON(canvas, &n.Canvas)
	return &n, nil
}

// CreateNoteBoard inserts a board.
func (s *Store) CreateNoteBoard(ctx context.Context, n *NoteBoard, actorID string) error {
	if n.Canvas == nil {
		n.Canvas = map[string]any{"notes": []any{}, "connections": []any{}}
	}
	return s.Pool.QueryRow(ctx, `INSERT INTO note_board(project_id,owner_user_id,created_by_user_id,name,canvas,created_at,updated_at)
		VALUES($1,$2,$2,$3,$4,now(),now()) RETURNING id,created_at,updated_at`,
		n.ProjectID, actorID, n.Name, JSON(n.Canvas)).Scan(&n.ID, &n.CreatedAt, &n.UpdatedAt)
}

// UpdateNoteBoard saves name and canvas.
func (s *Store) UpdateNoteBoard(ctx context.Context, n *NoteBoard) error {
	_, err := s.Pool.Exec(ctx, `UPDATE note_board SET name=$2,canvas=$3,updated_at=now() WHERE id=$1`, n.ID, n.Name, JSON(n.Canvas))
	return err
}

// DeleteNoteBoard removes a board.
func (s *Store) DeleteNoteBoard(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM note_board WHERE id=$1`, id)
	return err
}

// DocumentAssets lists uploaded document files.
func (s *Store) DocumentAssets(ctx context.Context, docID int) ([]Attachment, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,public_id::text,document_id,filename,content_type,size_bytes,created_at
		FROM document_asset WHERE document_id=$1 ORDER BY id`, docID)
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
		out = append(out, a)
	}
	return out, rows.Err()
}

// CreateDocumentAsset records an upload.
func (s *Store) CreateDocumentAsset(ctx context.Context, docID int, key, filename, ct string, size int64) (*Attachment, error) {
	var a Attachment
	err := s.Pool.QueryRow(ctx, `INSERT INTO document_asset(document_id,storage_key,filename,content_type,size_bytes)
		VALUES($1,$2,$3,$4,$5) RETURNING id,public_id::text,document_id,filename,content_type,size_bytes,created_at`,
		docID, key, filename, ct, size).Scan(&a.ID, &a.PublicID, &a.IssueID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt)
	return &a, err
}

// DocumentAssetByPublicID loads an upload.
func (s *Store) DocumentAssetByPublicID(ctx context.Context, publicID string) (*Attachment, string, error) {
	var a Attachment
	var key string
	err := s.Pool.QueryRow(ctx, `SELECT id,public_id::text,document_id,storage_key,filename,content_type,size_bytes,created_at
		FROM document_asset WHERE public_id::text=$1`, publicID).
		Scan(&a.ID, &a.PublicID, &a.IssueID, &key, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt)
	return &a, key, err
}

// DeleteDocumentAsset removes an upload.
func (s *Store) DeleteDocumentAsset(ctx context.Context, publicID string) (string, error) {
	var key string
	err := s.Pool.QueryRow(ctx, `DELETE FROM document_asset WHERE public_id::text=$1 RETURNING storage_key`, publicID).Scan(&key)
	return key, err
}

// DocumentsForIssue lists documents linked to an issue.
func (s *Store) DocumentsForIssue(ctx context.Context, issueID int) ([]Document, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+docCols+` FROM project_document d
		JOIN project_document_issue di ON di.document_id=d.id WHERE di.issue_id=$1 AND d.archived_at IS NULL
		ORDER BY d.updated_at DESC`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// DocumentsForInitiative lists documents linked to an initiative.
func (s *Store) DocumentsForInitiative(ctx context.Context, initiativeID int) ([]Document, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+docCols+` FROM project_document d
		JOIN document_initiative di ON di.document_id=d.id WHERE di.initiative_id=$1 AND d.archived_at IS NULL
		ORDER BY d.updated_at DESC`, initiativeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// LinkedDocumentInitiatives lists initiatives linked to a document.
func (s *Store) LinkedDocumentInitiatives(ctx context.Context, docID int) ([]Initiative, error) {
	rows, err := s.Pool.Query(ctx, `SELECT i.id,i.project_id,i.title,i.description,i.status,i.owner_user_id,i.priority,
		i.start_date,i.target_date,i.position,i.created_at,i.updated_at FROM initiative i
		JOIN document_initiative di ON di.initiative_id=i.id WHERE di.document_id=$1 ORDER BY i.position`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Initiative{}
	for rows.Next() {
		var x Initiative
		if err := rows.Scan(&x.ID, &x.ProjectID, &x.Title, &x.Description, &x.Status, &x.OwnerUserID, &x.Priority,
			&x.StartDate, &x.TargetDate, &x.Position, &x.CreatedAt, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// LinkDocumentInitiative links a document to an initiative.
func (s *Store) LinkDocumentInitiative(ctx context.Context, docID, initiativeID int) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO document_initiative(document_id,initiative_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, docID, initiativeID)
	return err
}

// UnlinkDocumentInitiative removes a link.
func (s *Store) UnlinkDocumentInitiative(ctx context.Context, docID, initiativeID int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM document_initiative WHERE document_id=$1 AND initiative_id=$2`, docID, initiativeID)
	return err
}

// DocumentAccessCandidates lists project members who could be granted access.
func (s *Store) DocumentAccessCandidates(ctx context.Context, projectID int) ([]User, error) {
	rows, err := s.Pool.Query(ctx, `SELECT u.id,u.name,u.email,u.username,u.image FROM project_member pm
		JOIN "user" u ON u.id=pm.user_id WHERE pm.project_id=$1 AND u.is_agent=false ORDER BY u.name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Username, &u.Image); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// AppendDocumentStep stores a collaborative edit step.
func (s *Store) AppendDocumentStep(ctx context.Context, docID, version int, clientID string, step any) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO document_collab_step(document_id,client_id,version,step) VALUES($1,$2,$3,$4)`,
		docID, clientID, version, JSON(step))
	return err
}

// DocumentSteps returns steps after a version.
func (s *Store) DocumentSteps(ctx context.Context, docID, afterVersion int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,client_id,version,step,created_at FROM document_collab_step
		WHERE document_id=$1 AND version>$2 ORDER BY version,id`, docID, afterVersion)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var client, created string
		var version int
		var step []byte
		if err := rows.Scan(&id, &client, &version, &step, &created); err != nil {
			return nil, err
		}
		var v any
		_ = DecodeJSON(step, &v)
		out = append(out, map[string]any{"id": id, "clientId": client, "version": version, "step": v, "createdAt": created})
	}
	return out, rows.Err()
}

// MoveDocument reparents or moves a document to another project.
func (s *Store) MoveDocument(ctx context.Context, id, projectID int, parentID *int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET project_id=$2,parent_id=$3,updated_at=now() WHERE id=$1`, id, projectID, parentID)
	return err
}

// DuplicateDocument copies a document into the same project.
func (s *Store) DuplicateDocument(ctx context.Context, id int, actorID string) (*Document, error) {
	src, err := s.DocumentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	cp := *src
	cp.ID = 0
	cp.Title = src.Title + " (copy)"
	cp.ShareToken = nil
	if err := s.CreateDocument(ctx, &cp, actorID); err != nil {
		return nil, err
	}
	return s.DocumentByID(ctx, cp.ID)
}

// SetDocumentAccess updates visibility and ownership.
func (s *Store) SetDocumentAccess(ctx context.Context, id int, isPrivate bool, ownerID *string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET is_private=$2,owner_user_id=COALESCE($3,owner_user_id),updated_at=now() WHERE id=$1`,
		id, isPrivate, ownerID)
	return err
}

// SetDocumentLocked locks or unlocks a document.
func (s *Store) SetDocumentLocked(ctx context.Context, id int, locked bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET is_locked=$2,updated_at=now() WHERE id=$1`, id, locked)
	return err
}

// ProjectShares lists public share links in a project.
func (s *Store) ProjectShares(ctx context.Context, projectID int) (map[string]any, error) {
	out := map[string]any{"issues": []map[string]any{}, "documents": []map[string]any{}, "views": []map[string]any{}}
	rows, err := s.Pool.Query(ctx, `SELECT id,title,share_token::text FROM issue WHERE project_id=$1 AND share_token IS NOT NULL`, projectID)
	if err == nil {
		items := []map[string]any{}
		for rows.Next() {
			var id int
			var title, token string
			if rows.Scan(&id, &title, &token) == nil {
				items = append(items, map[string]any{"id": id, "title": title, "token": token})
			}
		}
		rows.Close()
		out["issues"] = items
	}
	rows, err = s.Pool.Query(ctx, `SELECT id,title,share_token::text FROM project_document WHERE project_id=$1 AND share_token IS NOT NULL`, projectID)
	if err == nil {
		items := []map[string]any{}
		for rows.Next() {
			var id int
			var title, token string
			if rows.Scan(&id, &title, &token) == nil {
				items = append(items, map[string]any{"id": id, "title": title, "token": token})
			}
		}
		rows.Close()
		out["documents"] = items
	}
	rows, err = s.Pool.Query(ctx, `SELECT id,name,share_token::text FROM project_view WHERE project_id=$1 AND share_token IS NOT NULL`, projectID)
	if err == nil {
		items := []map[string]any{}
		for rows.Next() {
			var id int
			var name, token string
			if rows.Scan(&id, &name, &token) == nil {
				items = append(items, map[string]any{"id": id, "title": name, "token": token})
			}
		}
		rows.Close()
		out["views"] = items
	}
	return out, nil
}

// ClearProjectShares revokes every public link in a project.
func (s *Store) ClearProjectShares(ctx context.Context, projectID int) error {
	for _, q := range []string{
		`UPDATE issue SET share_token=NULL WHERE project_id=$1`,
		`UPDATE project_document SET share_token=NULL WHERE project_id=$1`,
		`UPDATE project_view SET share_token=NULL WHERE project_id=$1`,
	} {
		if _, err := s.Pool.Exec(ctx, q, projectID); err != nil {
			return err
		}
	}
	return nil
}

// DocumentInbox lists unresolved comment threads in a project.
func (s *Store) DocumentInbox(ctx context.Context, projectID int, userID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT c.id::text,c.document_id,d.title,c.body,c.quote,c.created_at,u.name
		FROM document_comment c JOIN project_document d ON d.id=c.document_id LEFT JOIN "user" u ON u.id=c.author_id
		WHERE d.project_id=$1 AND d.archived_at IS NULL AND c.resolved_at IS NULL
		ORDER BY c.created_at DESC LIMIT 100`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, body, quote, title string
		var docID int
		var created time.Time
		var author *string
		if err := rows.Scan(&id, &docID, &title, &body, &quote, &created, &author); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "documentId": docID, "documentTitle": title, "body": body,
			"quote": quote, "createdAt": created, "authorName": author})
	}
	return out, rows.Err()
}

// UpdateDocumentComment edits a comment body.
func (s *Store) UpdateDocumentComment(ctx context.Context, id, body string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE document_comment SET body=$2,updated_at=now() WHERE id=$1`, id, body)
	return err
}
