package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// APIKeyByID loads one key owned by userID. It backs the better-auth shaped
// /auth/api-key/* management endpoints.
func (s *Store) APIKeyByID(ctx context.Context, id, userID string) (*APIKey, error) {
	var k APIKey
	err := s.Pool.QueryRow(ctx, `SELECT id,user_id,name,prefix,last_used_at,expires_at,created_at
		FROM apikey WHERE id=$1 AND user_id=$2`, id, userID).
		Scan(&k.ID, &k.UserID, &k.Name, &k.Prefix, &k.LastUsedAt, &k.ExpiresAt, &k.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &k, nil
}

// UpdateAPIKeyName renames a key owned by userID.
func (s *Store) UpdateAPIKeyName(ctx context.Context, id, userID, name string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE apikey SET name=$3 WHERE id=$1 AND user_id=$2`, id, userID, name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
