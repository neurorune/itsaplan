package store

import "context"

// UserEmailExists reports whether a user account already uses this email.
// Invite previews call it to tell an invitee whether accepting will create an
// account or join an existing one. Emails are compared case-insensitively.
func (s *Store) UserEmailExists(ctx context.Context, email string) bool {
	var exists bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM "user" WHERE lower(email)=lower($1))`, email).Scan(&exists)
	return err == nil && exists
}

// DeleteOtherSessions revokes every session of a user except keepID. An empty
// keepID revokes all of them (used after a password change or reset).
func (s *Store) DeleteOtherSessions(ctx context.Context, userID, keepID string) error {
	if keepID == "" {
		_, err := s.Pool.Exec(ctx, `DELETE FROM session WHERE user_id=$1`, userID)
		return err
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM session WHERE user_id=$1 AND id<>$2`, userID, keepID)
	return err
}
