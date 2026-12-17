package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ChatAttachmentByID loads a chat attachment and its storage key by numeric id.
func (s *Store) ChatAttachmentByID(ctx context.Context, id int) (*ChatAttachment, string, error) {
	var a ChatAttachment
	var key string
	err := s.Pool.QueryRow(ctx, `SELECT id,public_id::text,project_id,filename,content_type,size_bytes,created_at,storage_key
		FROM chat_attachment WHERE id=$1`, id).
		Scan(&a.ID, &a.PublicID, &a.ProjectID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.CreatedAt, &key)
	if err == pgx.ErrNoRows {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return &a, key, nil
}
