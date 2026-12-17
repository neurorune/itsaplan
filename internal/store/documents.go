package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const docCols = `d.id,COALESCE(d.workspace_id,0),d.team_id,d.project_id,d.parent_id,d.title,d.content,
d.content_json,d.icon,d.cover,COALESCE(d.cover_position,50),d.metadata,d.full_width,d.is_private,
d.is_locked,d.is_pinned,d.pin_position,d.archived_at,d.position,d.version,d.owner_user_id,
d.created_by_user_id,d.updated_by_user_id,d.share_token,d.share_expires_at,
d.share_include_children,d.share_include_issues,d.created_at,d.updated_at`

func scanDoc(row Scanner) (*Document, error) {
	var d Document
	var projectID, workspaceID *int
	var contentJSON, meta []byte
	err := row.Scan(&d.ID, &workspaceID, &d.TeamID, &projectID, &d.ParentID, &d.Title, &d.Content,
		&contentJSON, &d.Icon, &d.Cover, &d.CoverPosition, &meta, &d.FullWidth, &d.IsPrivate, &d.IsLocked,
		&d.IsPinned, &d.PinPosition, &d.ArchivedAt, &d.Position, &d.Version, &d.OwnerUserID,
		&d.CreatedByUserID, &d.UpdatedByUserID, &d.ShareToken, &d.ShareExpiresAt,
		&d.ShareIncludeChildren, &d.ShareIncludeIssues, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if workspaceID != nil {
		d.WorkspaceID = *workspaceID
	}
	if projectID != nil {
		d.ProjectID = *projectID
	}
	d.Metadata = map[string]any{}
	DecodeJSON(meta, &d.Metadata)
	if len(contentJSON) > 0 {
		d.ContentJSON = map[string]any{}
		DecodeJSON(contentJSON, &d.ContentJSON)
	}
	d.MemberIDs = []string{}
	d.Visibility = "public"
	if d.IsPrivate {
		d.Visibility = "private"
	}
	if d.CoverPosition == 0 {
		d.CoverPosition = 50
	}
	return &d, nil
}

func (d *Document) hydrateVisibility(extra map[int]int) {
	if !d.IsPrivate {
		d.Visibility = "public"
		return
	}
	if extra[d.ID] > 0 || len(d.MemberIDs) > 0 {
		d.Visibility = "restricted"
	} else {
		d.Visibility = "private"
	}
}

func (s *Store) hydrateDocMembers(ctx context.Context, docs []Document) {
	for i := range docs {
		ids, err := s.DocumentMemberIDs(ctx, docs[i].ID)
		if err == nil {
			docs[i].MemberIDs = ids
		}
		docs[i].hydrateVisibility(nil)
	}
}

// DocumentSpace identifies where a Docs page lives. ProjectID set means project
// Docs; otherwise TeamID set is a team's own Docs; neither is workspace Docs.
type DocumentSpace struct {
	WorkspaceID int
	TeamID      *int
	ProjectID   *int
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.hydrateDocMembers(ctx, out)
	return out, nil
}

// DocumentsInSpace lists live (or archived) docs of a project, team or workspace,
// filtering by visibility for userID and optional text search q.
func (s *Store) DocumentsInSpace(ctx context.Context, space DocumentSpace, userID string, archived bool, q string) ([]Document, error) {
	cond := "d.archived_at IS NULL"
	if archived {
		cond = "d.archived_at IS NOT NULL"
	}
	where := ""
	var args []any
	add := func(v any) string {
		args = append(args, v)
		return "$" + itoa(len(args))
	}
	userPlaceholder := add(userID)
	vis := `(d.is_private=false OR d.owner_user_id=` + userPlaceholder + ` OR EXISTS (SELECT 1 FROM project_document_member m WHERE m.document_id=d.id AND m.user_id=` + userPlaceholder + `))`
	if space.ProjectID != nil && *space.ProjectID > 0 {
		where = `d.project_id=` + add(*space.ProjectID)
	} else if space.TeamID != nil && *space.TeamID > 0 {
		where = `d.project_id IS NULL AND d.team_id=` + add(*space.TeamID)
	} else {
		where = `d.project_id IS NULL AND d.team_id IS NULL AND d.workspace_id=` + add(space.WorkspaceID)
	}
	qcond := ""
	if q != "" {
		p := add("%" + q + "%")
		qcond = ` AND (d.title ILIKE ` + p + ` OR d.content ILIKE ` + p + `)`
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+docCols+` FROM project_document d WHERE `+where+` AND `+cond+` AND `+vis+qcond+`
		ORDER BY d.is_pinned DESC, d.pin_position NULLS LAST, d.position, d.id`, args...)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.hydrateDocMembers(ctx, out)
	return out, nil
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.hydrateDocMembers(ctx, out)
	return out, nil
}

// DocumentByID loads a document.
func (s *Store) DocumentByID(ctx context.Context, id int) (*Document, error) {
	d, err := One(s.Pool.QueryRow(ctx, `SELECT `+docCols+` FROM project_document d WHERE d.id=$1`, id), scanDoc)
	if err != nil {
		return nil, err
	}
	if ids, err := s.DocumentMemberIDs(ctx, d.ID); err == nil {
		d.MemberIDs = ids
	}
	d.hydrateVisibility(nil)
	return d, nil
}

// DocumentByShareToken loads a shared document.
func (s *Store) DocumentByShareToken(ctx context.Context, token string) (*Document, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+docCols+` FROM project_document d WHERE d.share_token::text=$1
		AND (d.share_expires_at IS NULL OR d.share_expires_at>now())`, token), scanDoc)
}

// DocumentMemberIDs returns the users a private document is shared with.
func (s *Store) DocumentMemberIDs(ctx context.Context, docID int) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT user_id FROM project_document_member WHERE document_id=$1 ORDER BY user_id`, docID)
	if err != nil {
		return []string{}, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SetDocumentMembers replaces the private-document member list.
func (s *Store) SetDocumentMembers(ctx context.Context, docID int, userIDs []string) error {
	return s.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM project_document_member WHERE document_id=$1`, docID); err != nil {
			return err
		}
		for _, uid := range userIDs {
			if uid == "" {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO project_document_member(document_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, docID, uid); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) DocumentIsFavorite(ctx context.Context, docID int, userID string) bool {
	var ok bool
	_ = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM document_favorite WHERE document_id=$1 AND user_id=$2)`, docID, userID).Scan(&ok)
	return ok
}

func (s *Store) SetDocumentFavorite(ctx context.Context, docID int, userID string, favorite bool) error {
	if favorite {
		_, err := s.Pool.Exec(ctx, `INSERT INTO document_favorite(document_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, docID, userID)
		return err
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM document_favorite WHERE document_id=$1 AND user_id=$2`, docID, userID)
	return err
}

func (s *Store) DocumentHasSubpages(ctx context.Context, docID int) bool {
	var ok bool
	_ = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM project_document WHERE parent_id=$1)`, docID).Scan(&ok)
	return ok
}

// CreateDocument inserts a document.
func (s *Store) CreateDocument(ctx context.Context, d *Document, actorID string) error {
	if d.Metadata == nil {
		d.Metadata = map[string]any{}
	}
	if d.WorkspaceID == 0 || d.TeamID == nil {
		if d.ProjectID > 0 {
			var wsID int
			var teamID *int
			if err := s.Pool.QueryRow(ctx, `SELECT t.workspace_id,p.team_id FROM project p JOIN team t ON t.id=p.team_id WHERE p.id=$1`, d.ProjectID).
				Scan(&wsID, &teamID); err == nil {
				if d.WorkspaceID == 0 {
					d.WorkspaceID = wsID
				}
				if d.TeamID == nil && teamID != nil {
					d.TeamID = teamID
				}
			}
		} else if d.TeamID != nil && *d.TeamID > 0 && d.WorkspaceID == 0 {
			var wsID int
			if err := s.Pool.QueryRow(ctx, `SELECT workspace_id FROM team WHERE id=$1`, *d.TeamID).Scan(&wsID); err == nil {
				d.WorkspaceID = wsID
			}
		}
	}
	if d.CoverPosition == 0 {
		d.CoverPosition = 50
	}
	d.OwnerUserID = &actorID
	d.CreatedByUserID = &actorID
	d.UpdatedByUserID = &actorID
	var proj any
	if d.ProjectID > 0 {
		proj = d.ProjectID
	}
	var contentJSON any
	if d.ContentJSON != nil {
		contentJSON = JSON(d.ContentJSON)
	}
	if d.IsPrivate {
		d.Visibility = "private"
	} else {
		d.Visibility = "public"
	}
	var parent any
	if d.ParentID != nil {
		parent = *d.ParentID
	}
	posArg := d.Position
	var err error
	if posArg != 0 {
		err = s.Pool.QueryRow(ctx, `INSERT INTO project_document(workspace_id,team_id,project_id,parent_id,title,content,content_json,
			icon,cover,cover_position,metadata,full_width,is_private,is_locked,position,version,owner_user_id,
			created_by_user_id,updated_by_user_id,share_token,created_at,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,false,$14,1,$15,$15,$15,$16,now(),now())
			RETURNING id,position,version,created_at,updated_at`,
			d.WorkspaceID, d.TeamID, proj, parent, d.Title, d.Content, contentJSON,
			d.Icon, d.Cover, d.CoverPosition, JSON(d.Metadata), d.FullWidth, d.IsPrivate,
			posArg, actorID, d.ShareToken).Scan(&d.ID, &d.Position, &d.Version, &d.CreatedAt, &d.UpdatedAt)
	} else {
		err = s.Pool.QueryRow(ctx, `INSERT INTO project_document(workspace_id,team_id,project_id,parent_id,title,content,content_json,
			icon,cover,cover_position,metadata,full_width,is_private,is_locked,position,version,owner_user_id,
			created_by_user_id,updated_by_user_id,share_token,created_at,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,false,
			COALESCE((SELECT max(position)+1000 FROM project_document WHERE COALESCE(project_id,0)=COALESCE($3,0) AND COALESCE(team_id,0)=COALESCE($2,0) AND COALESCE(workspace_id,0)=$1),1000),
			1,$14,$14,$14,$15,now(),now())
			RETURNING id,position,version,created_at,updated_at`,
			d.WorkspaceID, d.TeamID, proj, parent, d.Title, d.Content, contentJSON,
			d.Icon, d.Cover, d.CoverPosition, JSON(d.Metadata), d.FullWidth, d.IsPrivate,
			actorID, d.ShareToken).Scan(&d.ID, &d.Position, &d.Version, &d.CreatedAt, &d.UpdatedAt)
	}
	if err != nil {
		return err
	}
	if d.ContentJSON == nil {
		d.ContentJSON = nil
	}
	return nil
}

// UpdateDocument saves content and snapshots the previous version.
func (s *Store) UpdateDocument(ctx context.Context, d *Document, actorID string) error {
	return s.Tx(ctx, func(tx pgx.Tx) error {
		var prev Document
		var meta, cj []byte
		var prevProj, prevWS *int
		err := tx.QueryRow(ctx, `SELECT id,workspace_id,team_id,project_id,parent_id,title,content,content_json,
			icon,cover,cover_position,metadata,full_width,is_private,is_locked,archived_at,position,version,owner_user_id,created_by_user_id
			FROM project_document WHERE id=$1 FOR UPDATE`, d.ID).
			Scan(&prev.ID, &prevWS, &prev.TeamID, &prevProj, &prev.ParentID, &prev.Title, &prev.Content, &cj,
				&prev.Icon, &prev.Cover, &prev.CoverPosition, &meta, &prev.FullWidth, &prev.IsPrivate, &prev.IsLocked,
				&prev.ArchivedAt, &prev.Position, &prev.Version, &prev.OwnerUserID, &prev.CreatedByUserID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_document_revision(document_id,version,parent_id,title,content,
			content_json,icon,cover,cover_position,metadata,full_width,is_private,is_locked,archived_at,position,
			owner_user_id,created_by_user_id,created_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,now())
			ON CONFLICT (document_id,version) DO NOTHING`,
			prev.ID, prev.Version, prev.ParentID, prev.Title, prev.Content, cj, prev.Icon, prev.Cover,
			prev.CoverPosition, meta, prev.FullWidth, prev.IsPrivate, prev.IsLocked, prev.ArchivedAt,
			prev.Position, prev.OwnerUserID, prev.CreatedByUserID); err != nil {
			return err
		}
		if d.Metadata == nil {
			d.Metadata = map[string]any{}
		}
		if d.CoverPosition == 0 {
			d.CoverPosition = 50
		}
		var contentJSON any
		if d.ContentJSON != nil {
			contentJSON = JSON(d.ContentJSON)
		}
		if d.IsPrivate {
			if len(d.MemberIDs) > 0 {
				d.Visibility = "restricted"
			} else {
				d.Visibility = "private"
			}
		} else {
			d.Visibility = "public"
		}
		_, err = tx.Exec(ctx, `UPDATE project_document SET title=$2,content=$3,content_json=$4,icon=$5,cover=$6,
			cover_position=$7,metadata=$8,full_width=$9,is_private=$10,is_locked=$11,is_pinned=$12,parent_id=$13,
			version=version+1,updated_by_user_id=$14,updated_at=now() WHERE id=$1`,
			d.ID, d.Title, d.Content, contentJSON, d.Icon, d.Cover, d.CoverPosition, JSON(d.Metadata),
			d.FullWidth, d.IsPrivate, d.IsLocked, d.IsPinned, d.ParentID, actorID)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT version,updated_at FROM project_document WHERE id=$1`, d.ID).Scan(&d.Version, &d.UpdatedAt)
	})
}

// UpdateDocumentAppearance updates cover/title/position without touching content,
// still creating a revision and bumping the version.
func (s *Store) UpdateDocumentMeta(ctx context.Context, d *Document, actorID string) error {
	return s.UpdateDocument(ctx, d, actorID)
}

// DeleteDocument removes a document and moves its children to its parent/top level.
func (s *Store) DeleteDocument(ctx context.Context, id int) error {
	return s.Tx(ctx, func(tx pgx.Tx) error {
		var parent *int
		_ = tx.QueryRow(ctx, `SELECT parent_id FROM project_document WHERE id=$1`, id).Scan(&parent)
		var parentArg any
		if parent != nil {
			parentArg = *parent
		}
		_, err := tx.Exec(ctx, `UPDATE project_document SET parent_id=$2 WHERE parent_id=$1`, id, parentArg)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM project_document WHERE id=$1`, id)
		return err
	})
}

// ArchiveDocument archives or restores a subtree.
func (s *Store) ArchiveDocument(ctx context.Context, id int, archived bool) error {
	return s.Tx(ctx, func(tx pgx.Tx) error {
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
	return s.SetDocumentPin(ctx, id, pinned, nil)
}

// SetDocumentPin pins/unpins a document, optionally at a given pin order.
func (s *Store) SetDocumentPin(ctx context.Context, id int, pinned bool, position *float64) (bool, error) {
	if pinned {
		if position != nil {
			_, err := s.Pool.Exec(ctx, `UPDATE project_document SET is_pinned=true,pin_position=$2,updated_at=now() WHERE id=$1`, id, *position)
			return true, err
		}
		_, err := s.Pool.Exec(ctx, `UPDATE project_document SET is_pinned=true,
			pin_position=COALESCE((SELECT max(pin_position)+1 FROM project_document WHERE is_pinned=true),1),updated_at=now() WHERE id=$1`, id)
		return true, err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET is_pinned=false,pin_position=NULL,updated_at=now() WHERE id=$1`, id)
	return false, err
}

// DocumentRevisions lists previous versions.
func (s *Store) DocumentRevisions(ctx context.Context, docID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.id,r.document_id,r.version,r.title,r.created_by_user_id,r.created_at
		FROM project_document_revision r WHERE r.document_id=$1 ORDER BY r.version DESC`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, doc, version int
		var title string
		var created time.Time
		var createdBy *string
		if err := rows.Scan(&id, &doc, &version, &title, &createdBy, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "documentId": doc, "version": version, "title": title,
			"createdByUserId": createdBy, "createdAt": created})
	}
	return out, rows.Err()
}

// DocumentRevision loads a revision by row id (falling back to version).
func (s *Store) DocumentRevision(ctx context.Context, docID, revisionID int) (*Document, error) {
	var prev Document
	var meta, cj []byte
	var version, rid int
	var created time.Time
	err := s.Pool.QueryRow(ctx, `SELECT id,version,parent_id,title,content,content_json,icon,cover,cover_position,
		metadata,full_width,is_private,is_locked,archived_at,position,created_by_user_id,created_at
		FROM project_document_revision WHERE document_id=$1 AND (id=$2 OR version=$2) ORDER BY (id=$2) DESC LIMIT 1`,
		docID, revisionID).Scan(&rid, &version, &prev.ParentID, &prev.Title, &prev.Content, &cj, &prev.Icon,
		&prev.Cover, &prev.CoverPosition, &meta, &prev.FullWidth, &prev.IsPrivate, &prev.IsLocked,
		&prev.ArchivedAt, &prev.Position, &prev.CreatedByUserID, &created)
	if err != nil {
		return nil, err
	}
	prev.ID = docID
	prev.Version = version
	prev.CreatedAt = created
	prev.Metadata = map[string]any{}
	DecodeJSON(meta, &prev.Metadata)
	if len(cj) > 0 {
		prev.ContentJSON = map[string]any{}
		DecodeJSON(cj, &prev.ContentJSON)
	}
	prev.MemberIDs = []string{}
	prev.Visibility = "public"
	if prev.IsPrivate {
		prev.Visibility = "private"
	}
	return &prev, nil
}

// DocumentRevisionDetail returns a revision in the upstream detail shape.
func (s *Store) DocumentRevisionDetail(ctx context.Context, docID, revisionID int) (map[string]any, error) {
	var id, version int
	var parentID *int
	var title, content string
	var contentJSON, meta []byte
	var icon, cover *string
	var coverPos int
	var fullWidth, isPrivate, isLocked bool
	var archivedAt *time.Time
	var position float64
	var createdBy *string
	var createdAt time.Time
	err := s.Pool.QueryRow(ctx, `SELECT id,version,parent_id,title,content,content_json,icon,cover,cover_position,
		metadata,full_width,is_private,is_locked,archived_at,position,created_by_user_id,created_at
		FROM project_document_revision WHERE document_id=$1 AND (id=$2 OR version=$2) ORDER BY (id=$2) DESC LIMIT 1`,
		docID, revisionID).Scan(&id, &version, &parentID, &title, &content, &contentJSON, &icon, &cover,
		&coverPos, &meta, &fullWidth, &isPrivate, &isLocked, &archivedAt, &position, &createdBy, &createdAt)
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	DecodeJSON(meta, &m)
	var cj any
	if len(contentJSON) > 0 {
		var v any
		_ = DecodeJSON(contentJSON, &v)
		cj = v
	}
	return map[string]any{
		"id": id, "documentId": docID, "version": version, "parentId": parentID, "title": title,
		"content": content, "contentJson": cj, "icon": icon, "cover": cover, "coverPosition": coverPos,
		"metadata": m, "fullWidth": fullWidth, "isPrivate": isPrivate, "isLocked": isLocked,
		"archivedAt": archivedAt, "position": position, "createdByUserId": createdBy, "createdAt": createdAt,
	}, nil
}

// RestoreDocumentRevision copies a revision into the live document.
func (s *Store) RestoreDocumentRevision(ctx context.Context, docID, revisionID int, actorID string) error {
	rev, err := s.DocumentRevision(ctx, docID, revisionID)
	if err != nil {
		return err
	}
	doc, err := s.DocumentByID(ctx, docID)
	if err != nil {
		return err
	}
	doc.Title, doc.Content, doc.ContentJSON, doc.Icon, doc.Cover, doc.CoverPosition = rev.Title, rev.Content, rev.ContentJSON, rev.Icon, rev.Cover, rev.CoverPosition
	doc.Metadata, doc.FullWidth, doc.IsPrivate = rev.Metadata, rev.FullWidth, rev.IsPrivate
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.hydrateDocMembers(ctx, out)
	return out, nil
}

// ShareDocument sets or clears the share token. Clearing it also resets what
// the link opened and when it expired, as upstream's revokedDocumentShare does.
func (s *Store) ShareDocument(ctx context.Context, id int, token *string) error {
	if token == nil {
		_, err := s.Pool.Exec(ctx, `UPDATE project_document SET share_token=NULL,share_expires_at=NULL,
			share_include_children=false,share_include_issues=false,updated_at=now() WHERE id=$1`, id)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET share_token=$2,updated_at=now() WHERE id=$1`, id, token)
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
	rows, err := s.Pool.Query(ctx, `SELECT c.id::text,c.document_id,c.parent_id::text,c.author_id,u.name,u.image,
		c.body,c.quote,c.selection_from,c.selection_to,c.orphaned,c.resolved_at,ru.name,c.created_at,c.updated_at,
		(SELECT version FROM project_document WHERE id=$1)
		FROM document_comment c LEFT JOIN "user" u ON u.id=c.author_id
		LEFT JOIN "user" ru ON ru.id=c.resolved_by_user_id
		WHERE c.document_id=$1 ORDER BY c.created_at`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocumentComment{}
	for rows.Next() {
		var c DocumentComment
		if err := rows.Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.AuthorID, &c.AuthorName, &c.AuthorImage,
			&c.Body, &c.Quote, &c.From, &c.To, &c.Orphaned, &c.ResolvedAt, &c.ResolvedByName,
			&c.CreatedAt, &c.UpdatedAt, &c.DocumentVersion); err != nil {
			return nil, err
		}
		if c.AuthorID != nil {
			c.AuthorImage = AvatarImage(*c.AuthorID, c.AuthorImage)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddDocumentComment inserts a comment.
func (s *Store) AddDocumentComment(ctx context.Context, c *DocumentComment, authorID string) error {
	c.AuthorID = &authorID
	return s.Pool.QueryRow(ctx, `INSERT INTO document_comment(document_id,parent_id,author_id,body,quote,selection_from,selection_to,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,now(),now()) RETURNING id::text,created_at,updated_at`,
		c.DocumentID, c.ParentID, authorID, c.Body, c.Quote, c.From, c.To).Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt)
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

func noteBoardVisibility(owner *string, memberIDs []string) string {
	if owner == nil || *owner == "" {
		return "public"
	}
	if len(memberIDs) > 0 {
		return "restricted"
	}
	return "private"
}

func (s *Store) noteBoardMemberIDs(ctx context.Context, boardID int) []string {
	rows, err := s.Pool.Query(ctx, `SELECT user_id FROM note_board_member WHERE board_id=$1 ORDER BY user_id`, boardID)
	if err != nil {
		return []string{}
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

// NoteBoards lists a project's note boards visible to userID, latest updated first.
func (s *Store) NoteBoards(ctx context.Context, projectID int) ([]NoteBoard, error) {
	return s.NoteBoardsForUser(ctx, projectID, "", "")
}

// NoteBoardsForUser lists visible boards in a project with optional search q.
func (s *Store) NoteBoardsForUser(ctx context.Context, projectID int, userID, q string) ([]NoteBoard, error) {
	query := `SELECT id,project_id,owner_user_id,created_by_user_id,name,canvas,created_at,updated_at
		FROM note_board WHERE project_id=$1`
	args := []any{projectID}
	if userID != "" {
		query += ` AND (owner_user_id IS NULL OR owner_user_id=$2 OR EXISTS (SELECT 1 FROM note_board_member m WHERE m.board_id=note_board.id AND m.user_id=$2))`
		args = append(args, userID)
	}
	if q != "" {
		p := "$" + itoa(len(args)+1)
		query += ` AND name ILIKE '%'||` + p + `||'%'`
		args = append(args, q)
	}
	query += ` ORDER BY updated_at DESC, id`
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NoteBoard{}
	for rows.Next() {
		var n NoteBoard
		var canvas []byte
		if err := rows.Scan(&n.ID, &n.ProjectID, &n.OwnerUserID, &n.CreatedByUserID, &n.Name, &canvas, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		n.Canvas = map[string]any{}
		DecodeJSON(canvas, &n.Canvas)
		n.MemberIDs = s.noteBoardMemberIDs(ctx, n.ID)
		n.Visibility = noteBoardVisibility(n.OwnerUserID, n.MemberIDs)
		out = append(out, n)
	}
	return out, rows.Err()
}

// NoteBoardByID loads a board.
func (s *Store) NoteBoardByID(ctx context.Context, id int) (*NoteBoard, error) {
	var n NoteBoard
	var canvas []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,owner_user_id,created_by_user_id,name,canvas,created_at,updated_at
		FROM note_board WHERE id=$1`, id).
		Scan(&n.ID, &n.ProjectID, &n.OwnerUserID, &n.CreatedByUserID, &n.Name, &canvas, &n.CreatedAt, &n.UpdatedAt)
	if err != nil {
		return nil, err
	}
	n.Canvas = map[string]any{}
	DecodeJSON(canvas, &n.Canvas)
	n.MemberIDs = s.noteBoardMemberIDs(ctx, n.ID)
	n.Visibility = noteBoardVisibility(n.OwnerUserID, n.MemberIDs)
	return &n, nil
}

// CreateNoteBoard inserts a board.
func (s *Store) CreateNoteBoard(ctx context.Context, n *NoteBoard, actorID string) error {
	if n.Canvas == nil {
		n.Canvas = map[string]any{"nodes": []any{}, "edges": []any{}}
	}
	if n.Visibility == "private" {
		n.OwnerUserID = &actorID
	} else {
		n.OwnerUserID = nil
	}
	n.CreatedByUserID = &actorID
	if n.Visibility == "" {
		n.Visibility = "public"
	}
	n.MemberIDs = []string{}
	return s.Pool.QueryRow(ctx, `INSERT INTO note_board(project_id,owner_user_id,created_by_user_id,name,canvas,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,now(),now()) RETURNING id,created_at,updated_at`,
		n.ProjectID, n.OwnerUserID, actorID, n.Name, JSON(n.Canvas)).Scan(&n.ID, &n.CreatedAt, &n.UpdatedAt)
}

// UpdateNoteBoard saves name, canvas, owner and membership.
func (s *Store) UpdateNoteBoard(ctx context.Context, n *NoteBoard) error {
	if n.MemberIDs == nil {
		n.MemberIDs = []string{}
	}
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE note_board SET name=$2,canvas=$3,owner_user_id=$4,updated_at=now() WHERE id=$1`,
			n.ID, n.Name, JSON(n.Canvas), n.OwnerUserID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM note_board_member WHERE board_id=$1`, n.ID); err != nil {
			return err
		}
		for _, uid := range n.MemberIDs {
			if uid == "" {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO note_board_member(board_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, n.ID, uid); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `SELECT updated_at FROM note_board WHERE id=$1`, n.ID).Scan(&n.UpdatedAt)
	})
	if err != nil {
		return err
	}
	n.Visibility = noteBoardVisibility(n.OwnerUserID, n.MemberIDs)
	return nil
}

// DeleteNoteBoard removes a board.
func (s *Store) DeleteNoteBoard(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM note_board WHERE id=$1`, id)
	return err
}

// NoteBoardCreatorOptions returns distinct creators of visible boards in project ids.
func (s *Store) NoteBoardCreatorOptions(ctx context.Context, userID string, projectIDs []int) ([]map[string]any, error) {
	if len(projectIDs) == 0 {
		return []map[string]any{}, nil
	}
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT u.id,u.name,u.image FROM note_board b
		JOIN "user" u ON u.id=b.created_by_user_id
		WHERE b.project_id=ANY($1) AND (b.owner_user_id IS NULL OR b.owner_user_id=$2 OR EXISTS
			(SELECT 1 FROM note_board_member m WHERE m.board_id=b.id AND m.user_id=$2))
		ORDER BY u.name,u.id`, projectIDs, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name string
		var image *string
		if err := rows.Scan(&id, &name, &image); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "name": name, "image": AvatarImage(id, image)})
	}
	return out, rows.Err()
}

// NoteBoardsAcrossPage returns one page of visible note boards across projects.
func (s *Store) NoteBoardsAcrossPage(ctx context.Context, userID string, projectIDs []int, search string, visibilities []string, createdBy []string, sortKey, dir string, limit, offset int) ([]map[string]any, int, error) {
	if len(projectIDs) == 0 {
		return []map[string]any{}, 0, nil
	}
	args := []any{projectIDs, userID}
	where := `b.project_id=ANY($1) AND (b.owner_user_id IS NULL OR b.owner_user_id=$2 OR EXISTS (SELECT 1 FROM note_board_member m WHERE m.board_id=b.id AND m.user_id=$2))`
	if search != "" {
		args = append(args, "%"+search+"%")
		where += ` AND b.name ILIKE $` + itoa(len(args))
	}
	if len(createdBy) > 0 {
		args = append(args, createdBy)
		where += ` AND b.created_by_user_id=ANY($` + itoa(len(args)) + `)`
	}
	visConds := []string{}
	for _, v := range visibilities {
		switch v {
		case "public":
			visConds = append(visConds, `b.owner_user_id IS NULL`)
		case "private":
			visConds = append(visConds, `(b.owner_user_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM note_board_member m WHERE m.board_id=b.id))`)
		case "restricted":
			visConds = append(visConds, `(b.owner_user_id IS NOT NULL AND EXISTS (SELECT 1 FROM note_board_member m WHERE m.board_id=b.id))`)
		}
	}
	if len(visConds) > 0 {
		where += ` AND (` + joinOr(visConds) + `)`
	}
	order := `updated_at DESC`
	switch sortKey {
	case "name":
		order = `lower(b.name) `
	case "createdBy":
		order = `lower(u.name) `
	case "updated":
		order = `b.updated_at `
	default:
		order = `b.updated_at `
	}
	if dir != "asc" {
		dir = "desc"
	}
	if dir == "desc" {
		order += `DESC NULLS LAST, b.id DESC`
	} else {
		order += `ASC NULLS LAST, b.id ASC`
	}
	total := 0
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM note_board b LEFT JOIN "user" u ON u.id=b.created_by_user_id WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.Pool.Query(ctx, `SELECT b.id,b.project_id,b.name,b.owner_user_id,b.updated_at,
		EXISTS (SELECT 1 FROM note_board_member m WHERE m.board_id=b.id),
		u.id,u.name,u.image,p.archived_at
		FROM note_board b JOIN project p ON p.id=b.project_id LEFT JOIN "user" u ON u.id=b.created_by_user_id
		WHERE `+where+` ORDER BY `+order+` LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, projectID int
		var name string
		var owner *string
		var updated time.Time
		var shared bool
		var creatorID, creatorName *string
		var creatorImage *string
		var archivedAt *time.Time
		if err := rows.Scan(&id, &projectID, &name, &owner, &updated, &shared, &creatorID, &creatorName, &creatorImage, &archivedAt); err != nil {
			return nil, 0, err
		}
		members := []string{}
		if shared {
			members = []string{"shared"}
		}
		visibility := noteBoardVisibility(owner, members)
		var creator any
		if creatorID != nil {
			creator = map[string]any{"id": *creatorID, "name": *creatorName, "image": AvatarImage(*creatorID, creatorImage)}
		}
		items = append(items, map[string]any{
			"id": id, "projectId": projectID, "name": name, "visibility": visibility,
			"creator": creator, "updatedAt": updated, "canEdit": archivedAt == nil, "canDelete": archivedAt == nil,
		})
	}
	return items, total, rows.Err()
}

func joinOr(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " OR "
		}
		out += p
	}
	return out
}

// DocumentAssets lists uploaded document files.
func (s *Store) DocumentAssets(ctx context.Context, docID int) ([]DocumentAsset, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,public_id::text,document_id,storage_key,filename,content_type,size_bytes,
		uploaded_by_user_id,created_at FROM document_asset WHERE document_id=$1 ORDER BY id`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocumentAsset{}
	for rows.Next() {
		var a DocumentAsset
		if err := rows.Scan(&a.ID, &a.PublicID, &a.DocumentID, &a.StorageKey, &a.Filename, &a.ContentType, &a.SizeBytes, &a.UploadedByUserID, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.URL = "/documents/" + itoa(a.DocumentID) + "/assets/" + a.PublicID + "/raw"
		a.EmbedURL = "/protected-media/documents/" + itoa(a.DocumentID) + "/assets/" + a.PublicID + "/raw"
		out = append(out, a)
	}
	return out, rows.Err()
}

// CreateDocumentAsset records an upload.
func (s *Store) CreateDocumentAsset(ctx context.Context, docID int, actorID, key, filename, ct string, size int64) (*DocumentAsset, error) {
	var a DocumentAsset
	err := s.Pool.QueryRow(ctx, `INSERT INTO document_asset(document_id,uploaded_by_user_id,storage_key,filename,content_type,size_bytes)
		VALUES($1,$2,$3,$4,$5,$6) RETURNING id,public_id::text,document_id,filename,content_type,size_bytes,uploaded_by_user_id,created_at`,
		docID, actorID, key, filename, ct, size).Scan(&a.ID, &a.PublicID, &a.DocumentID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.UploadedByUserID, &a.CreatedAt)
	if err != nil {
		return &a, err
	}
	a.URL = "/documents/" + itoa(docID) + "/assets/" + a.PublicID + "/raw"
	a.EmbedURL = "/protected-media/documents/" + itoa(docID) + "/assets/" + a.PublicID + "/raw"
	return &a, nil
}

// DocumentAssetByPublicID loads an upload.
func (s *Store) DocumentAssetByPublicID(ctx context.Context, publicID string) (*DocumentAsset, string, error) {
	var a DocumentAsset
	err := s.Pool.QueryRow(ctx, `SELECT id,public_id::text,document_id,storage_key,filename,content_type,size_bytes,
		uploaded_by_user_id,created_at FROM document_asset WHERE public_id::text=$1`, publicID).
		Scan(&a.ID, &a.PublicID, &a.DocumentID, &a.StorageKey, &a.Filename, &a.ContentType, &a.SizeBytes, &a.UploadedByUserID, &a.CreatedAt)
	if err != nil {
		return nil, "", err
	}
	a.URL = "/documents/" + itoa(a.DocumentID) + "/assets/" + a.PublicID + "/raw"
	a.EmbedURL = "/protected-media/documents/" + itoa(a.DocumentID) + "/assets/" + a.PublicID + "/raw"
	return &a, a.StorageKey, nil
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.hydrateDocMembers(ctx, out)
	return out, nil
}

// IssueDocumentShares lists the live shared documents whose link shows an
// issue: the shared page, or a subpage its link opens, names the issue and the
// link includes linked issues. It mirrors upstream listIssueDocumentShares.
func (s *Store) IssueDocumentShares(ctx context.Context, issueID int) ([]IssueDocumentShare, error) {
	var projectID, sequence int
	var key string
	if err := s.Pool.QueryRow(ctx, `SELECT i.project_id,i.sequence_number,p.key FROM issue i
		JOIN project p ON p.id=i.project_id WHERE i.id=$1`, issueID).Scan(&projectID, &sequence, &key); err != nil {
		return nil, err
	}
	type rootShare struct {
		id              int
		title           string
		expiresAt       *time.Time
		includeChildren bool
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,title,share_expires_at,share_include_children
		FROM project_document
		WHERE project_id=$1 AND share_token IS NOT NULL AND share_include_issues=true
		  AND (share_expires_at IS NULL OR share_expires_at>now())
		  AND is_private=false AND archived_at IS NULL
		ORDER BY title,id`, projectID)
	if err != nil {
		return nil, err
	}
	roots := []rootShare{}
	for rows.Next() {
		var rs rootShare
		if err := rows.Scan(&rs.id, &rs.title, &rs.expiresAt, &rs.includeChildren); err != nil {
			rows.Close()
			return nil, err
		}
		roots = append(roots, rs)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(roots) == 0 {
		return []IssueDocumentShare{}, nil
	}

	// The pages a link can open: every readable page of the project, walked
	// down from the shared root. A private or archived page is never reached.
	prows, err := s.Pool.Query(ctx, `SELECT id,parent_id,content,COALESCE(content_json::text,'')
		FROM project_document WHERE project_id=$1 AND is_private=false AND archived_at IS NULL`, projectID)
	if err != nil {
		return nil, err
	}
	contents := map[int]string{}
	children := map[int][]int{}
	for prows.Next() {
		var id int
		var parent *int
		var content, contentJSON string
		if err := prows.Scan(&id, &parent, &content, &contentJSON); err != nil {
			prows.Close()
			return nil, err
		}
		contents[id] = content + "\n" + contentJSON
		if parent != nil {
			children[*parent] = append(children[*parent], id)
		}
	}
	prows.Close()
	if err := prows.Err(); err != nil {
		return nil, err
	}

	out := []IssueDocumentShare{}
	for _, root := range roots {
		pages := []int{root.id}
		if root.includeChildren {
			for i := 0; i < len(pages); i++ {
				pages = append(pages, children[pages[i]]...)
			}
		}
		texts := make([]string, 0, len(pages))
		for _, id := range pages {
			if text, ok := contents[id]; ok {
				texts = append(texts, text)
			}
		}
		for _, seq := range shareNamedSequences(key, texts) {
			if seq == sequence {
				out = append(out, IssueDocumentShare{DocumentID: root.id, Title: root.title, ExpiresAt: root.expiresAt})
				break
			}
		}
	}
	return out, nil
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.hydrateDocMembers(ctx, out)
	return out, nil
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
	rows, err := s.Pool.Query(ctx, `SELECT u.id,u.name,u.email,u.username,u.image,u.is_agent FROM project_member pm
		JOIN "user" u ON u.id=pm.user_id WHERE pm.project_id=$1 ORDER BY u.name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Username, &u.Image, &u.IsAgent); err != nil {
			return nil, err
		}
		u.Image = AvatarImage(u.ID, u.Image)
		out = append(out, u)
	}
	return out, rows.Err()
}

// SpaceEditorCandidates lists team or workspace members who can edit own Docs.
func (s *Store) SpaceEditorCandidates(ctx context.Context, workspaceID int, teamID *int) ([]User, error) {
	var rows pgx.Rows
	var err error
	if teamID != nil && *teamID > 0 {
		rows, err = s.Pool.Query(ctx, `SELECT DISTINCT u.id,u.name,u.email,u.username,u.image,u.is_agent
			FROM team_member tm JOIN "user" u ON u.id=tm.user_id WHERE tm.team_id=$1 ORDER BY u.name`, *teamID)
	} else {
		rows, err = s.Pool.Query(ctx, `SELECT DISTINCT u.id,u.name,u.email,u.username,u.image,u.is_agent
			FROM team_member tm JOIN team t ON t.id=tm.team_id JOIN "user" u ON u.id=tm.user_id
			WHERE t.workspace_id=$1 ORDER BY u.name`, workspaceID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Username, &u.Image, &u.IsAgent); err != nil {
			return nil, err
		}
		u.Image = AvatarImage(u.ID, u.Image)
		out = append(out, u)
	}
	return out, rows.Err()
}

// DocumentSpaceSettings reads editor mode and selected editors for a team/workspace Docs space.
func (s *Store) DocumentSpaceSettings(ctx context.Context, workspaceID int, teamID *int) (string, []string, error) {
	var spaceID int
	var editors string
	var err error
	if teamID != nil && *teamID > 0 {
		err = s.Pool.QueryRow(ctx, `SELECT id,editors FROM document_space WHERE team_id=$1`, *teamID).Scan(&spaceID, &editors)
	} else {
		err = s.Pool.QueryRow(ctx, `SELECT id,editors FROM document_space WHERE workspace_id=$1 AND team_id IS NULL`, workspaceID).Scan(&spaceID, &editors)
	}
	if err != nil && errors.Is(err, pgx.ErrNoRows) {
		return "everyone", []string{}, nil
	}
	if err != nil {
		return "everyone", []string{}, nil
	}
	rows, qerr := s.Pool.Query(ctx, `SELECT user_id FROM document_space_editor WHERE space_id=$1 ORDER BY user_id`, spaceID)
	if qerr != nil {
		return editors, []string{}, nil
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return editors, ids, nil
}

// SetDocumentSpaceSettings updates editor mode and selected editors.
func (s *Store) SetDocumentSpaceSettings(ctx context.Context, workspaceID int, teamID *int, editors string, editorIDs *[]string) error {
	if editors != "selected" {
		editors = "everyone"
	}
	return s.Tx(ctx, func(tx pgx.Tx) error {
		var spaceID int
		var err error
		if teamID != nil && *teamID > 0 {
			err = tx.QueryRow(ctx, `SELECT id FROM document_space WHERE team_id=$1`, *teamID).Scan(&spaceID)
		} else {
			err = tx.QueryRow(ctx, `SELECT id FROM document_space WHERE workspace_id=$1 AND team_id IS NULL`, workspaceID).Scan(&spaceID)
		}
		if err != nil {
			err = tx.QueryRow(ctx, `INSERT INTO document_space(workspace_id,team_id,editors) VALUES($1,$2,$3) RETURNING id`,
				workspaceID, teamID, editors).Scan(&spaceID)
			if err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `UPDATE document_space SET editors=$2,updated_at=now() WHERE id=$1`, spaceID, editors); err != nil {
				return err
			}
		}
		if editorIDs != nil {
			if _, err := tx.Exec(ctx, `DELETE FROM document_space_editor WHERE space_id=$1`, spaceID); err != nil {
				return err
			}
			for _, uid := range *editorIDs {
				if uid == "" {
					continue
				}
				if _, err := tx.Exec(ctx, `INSERT INTO document_space_editor(space_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, spaceID, uid); err != nil {
					return err
				}
			}
		}
		return nil
	})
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

// MoveDocumentToSpace moves a document into a project, team or workspace Docs.
func (s *Store) MoveDocumentToSpace(ctx context.Context, id, workspaceID int, teamID, projectID, parentID *int, position *float64) error {
	var proj any
	if projectID != nil && *projectID > 0 {
		proj = *projectID
	}
	var team any
	if teamID != nil && *teamID > 0 {
		team = *teamID
	}
	return s.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE project_document SET workspace_id=$2,team_id=$3,project_id=$4,parent_id=$5,
			position=COALESCE($6,position),version=version+1,updated_at=now() WHERE id=$1`,
			id, workspaceID, team, proj, parentID, position); err != nil {
			return err
		}
		return nil
	})
}

// DuplicateDocument copies a document into the same space.
func (s *Store) DuplicateDocument(ctx context.Context, id int, actorID string) (*Document, error) {
	src, err := s.DocumentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	cp := *src
	cp.ID = 0
	cp.Title = src.Title + " (copy)"
	cp.ShareToken = nil
	cp.Version = 1
	cp.IsPinned = false
	cp.PinPosition = nil
	cp.MemberIDs = nil
	if err := s.CreateDocument(ctx, &cp, actorID); err != nil {
		return nil, err
	}
	return s.DocumentByID(ctx, cp.ID)
}

// SetDocumentAccess updates visibility and ownership.
func (s *Store) SetDocumentAccess(ctx context.Context, id int, isPrivate bool, ownerID *string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET is_private=$2,owner_user_id=COALESCE($3,owner_user_id),version=version+1,updated_at=now() WHERE id=$1`,
		id, isPrivate, ownerID)
	return err
}

// SetDocumentLocked locks or unlocks a document.
func (s *Store) SetDocumentLocked(ctx context.Context, id int, locked bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET is_locked=$2,version=version+1,updated_at=now() WHERE id=$1`, id, locked)
	return err
}

// ProjectShares lists a project's live public links in the upstream shape:
// what each link exposes and when it expires, never the token itself.
func (s *Store) ProjectShares(ctx context.Context, projectID int) (map[string]any, error) {
	out := map[string]any{"issues": []map[string]any{}, "documents": []map[string]any{}, "views": []map[string]any{}}

	rows, err := s.Pool.Query(ctx, `SELECT id,sequence_number,title,share_extended,share_expires_at
		FROM issue WHERE project_id=$1 AND share_token IS NOT NULL
		  AND (share_expires_at IS NULL OR share_expires_at>now())
		ORDER BY sequence_number`, projectID)
	if err != nil {
		return nil, err
	}
	issues := []map[string]any{}
	for rows.Next() {
		var id, sequence int
		var title string
		var extended bool
		var expires *time.Time
		if err := rows.Scan(&id, &sequence, &title, &extended, &expires); err != nil {
			rows.Close()
			return nil, err
		}
		issues = append(issues, map[string]any{
			"id": id, "sequence": sequence, "title": title, "extended": extended, "expiresAt": expires,
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out["issues"] = issues

	rows, err = s.Pool.Query(ctx, `SELECT id,title,share_include_children,share_include_issues,share_expires_at
		FROM project_document WHERE project_id=$1 AND share_token IS NOT NULL
		  AND (share_expires_at IS NULL OR share_expires_at>now())
		  AND is_private=false AND archived_at IS NULL
		ORDER BY title,id`, projectID)
	if err != nil {
		return nil, err
	}
	documents := []map[string]any{}
	for rows.Next() {
		var id int
		var title string
		var includeChildren, includeIssues bool
		var expires *time.Time
		if err := rows.Scan(&id, &title, &includeChildren, &includeIssues, &expires); err != nil {
			rows.Close()
			return nil, err
		}
		documents = append(documents, map[string]any{
			"id": id, "title": title, "includeChildren": includeChildren,
			"includeIssues": includeIssues, "expiresAt": expires,
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out["documents"] = documents

	rows, err = s.Pool.Query(ctx, `SELECT id,name,share_extended,share_expires_at
		FROM project_view WHERE project_id=$1 AND share_token IS NOT NULL
		  AND (share_expires_at IS NULL OR share_expires_at>now())
		ORDER BY name,id`, projectID)
	if err != nil {
		return nil, err
	}
	views := []map[string]any{}
	for rows.Next() {
		var id int
		var name string
		var extended bool
		var expires *time.Time
		if err := rows.Scan(&id, &name, &extended, &expires); err != nil {
			rows.Close()
			return nil, err
		}
		views = append(views, map[string]any{
			"id": id, "name": name, "extended": extended, "expiresAt": expires,
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out["views"] = views
	return out, nil
}

// ClearProjectShares revokes every public link in a project and reports how
// many it revoked.
func (s *Store) ClearProjectShares(ctx context.Context, projectID int) (int, error) {
	revoked := 0
	for _, q := range []string{
		`UPDATE issue SET share_token=NULL,share_extended=false,share_expires_at=NULL WHERE project_id=$1 AND share_token IS NOT NULL`,
		`UPDATE project_document SET share_token=NULL,share_expires_at=NULL,share_include_children=false,share_include_issues=false WHERE project_id=$1 AND share_token IS NOT NULL`,
		`UPDATE project_view SET share_token=NULL,share_extended=false,share_expires_at=NULL WHERE project_id=$1 AND share_token IS NOT NULL`,
	} {
		res, err := s.Pool.Exec(ctx, q, projectID)
		if err != nil {
			return revoked, err
		}
		revoked += int(res.RowsAffected())
	}
	return revoked, nil
}

// DocumentInbox lists unresolved comment threads in a project.
func (s *Store) DocumentInbox(ctx context.Context, projectID int, userID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT c.id::text,c.document_id,d.title,c.body,c.quote,c.created_at,u.name,
		u.id,u.image,d.workspace_id,d.team_id,d.project_id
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
		var author, authorID, image *string
		var wsID int
		var teamID, projID *int
		if err := rows.Scan(&id, &docID, &title, &body, &quote, &created, &author, &authorID, &image, &wsID, &teamID, &projID); err != nil {
			return nil, err
		}
		if authorID != nil {
			image = AvatarImage(*authorID, image)
		}
		out = append(out, map[string]any{"threadId": id, "documentId": docID, "documentTitle": title, "body": body,
			"quote": quote, "createdAt": created, "authorName": author, "authorId": authorID, "authorImage": image,
			"kind": "reply", "workspaceId": wsID, "teamId": teamID, "projectId": projID})
	}
	return out, rows.Err()
}

// UpdateDocumentComment edits a comment body.
func (s *Store) UpdateDocumentComment(ctx context.Context, id, body string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE document_comment SET body=$2,updated_at=now() WHERE id=$1`, id, body)
	return err
}

// SetDocumentOwner transfers ownership without changing visibility.
func (s *Store) SetDocumentOwner(ctx context.Context, id int, ownerID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET owner_user_id=$2,version=version+1,updated_at=now() WHERE id=$1`, id, ownerID)
	return err
}

// UpdateDocumentContent saves collaborative editor text without snapshotting a revision.
func (s *Store) UpdateDocumentContent(ctx context.Context, id int, content, actorID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET content=$2,updated_by_user_id=$3,version=version+1,updated_at=now() WHERE id=$1`,
		id, content, actorID)
	return err
}

// UpdateDocumentShare stores the share token, expiry and what the link exposes.
func (s *Store) UpdateDocumentShare(ctx context.Context, id int, token *string, expiresAt *time.Time, includeChildren, includeIssues bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE project_document SET share_token=$2,share_expires_at=$3,
		share_include_children=$4,share_include_issues=$5,updated_at=now() WHERE id=$1`,
		id, token, expiresAt, includeChildren, includeIssues)
	return err
}
