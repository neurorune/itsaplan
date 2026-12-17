package store

import (
	"context"
	"strings"
	"time"
)

const userCols = `id, name, email, email_verified, image, username, display_username, role, active, is_agent, password_hash, last_seen_at, created_at, updated_at`

func scanUser(row Scanner) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.EmailVerified, &u.Image, &u.Username,
		&u.DisplayUsername, &u.Role, &u.Active, &u.IsAgent, &u.PasswordHash,
		&u.LastSeenAt, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// UserByID looks a user up by id.
func (s *Store) UserByID(ctx context.Context, id string) (*User, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+userCols+` FROM "user" WHERE id=$1`, id), scanUser)
}

// UserByEmail looks a user up by email, case-insensitively.
func (s *Store) UserByEmail(ctx context.Context, email string) (*User, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+userCols+` FROM "user" WHERE lower(email)=lower($1)`, email), scanUser)
}

// UserByUsername looks a user up by username.
func (s *Store) UserByUsername(ctx context.Context, username string) (*User, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+userCols+` FROM "user" WHERE lower(username)=lower($1)`, username), scanUser)
}

// UserByLogin accepts an email or username.
func (s *Store) UserByLogin(ctx context.Context, login string) (*User, error) {
	return One(s.Pool.QueryRow(ctx,
		`SELECT `+userCols+` FROM "user" WHERE lower(email)=lower($1) OR lower(username)=lower($1) LIMIT 1`, login), scanUser)
}

// CreateUser inserts a user and their default preferences.
func (s *Store) CreateUser(ctx context.Context, u *User) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO "user" (id,name,email,email_verified,image,username,display_username,role,active,is_agent,password_hash,last_seen_at,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,now(),now())`,
		u.ID, u.Name, u.Email, u.EmailVerified, u.Image, u.Username, u.DisplayUsername, u.Role, u.Active, u.IsAgent, u.PasswordHash, u.LastSeenAt)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO user_preference(user_id) VALUES($1) ON CONFLICT DO NOTHING`, u.ID)
	return err
}

// UpdateUser saves editable profile fields.
func (s *Store) UpdateUser(ctx context.Context, u *User) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE "user" SET name=$2, email=$3, image=$4, username=$5, display_username=$6,
		role=$7, active=$8, password_hash=$9, updated_at=now() WHERE id=$1`,
		u.ID, u.Name, u.Email, u.Image, u.Username, u.DisplayUsername, u.Role, u.Active, u.PasswordHash)
	return err
}

// SetPassword updates only the password hash.
func (s *Store) SetPassword(ctx context.Context, userID, hash string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE "user" SET password_hash=$2, updated_at=now() WHERE id=$1`, userID, hash)
	return err
}

// TouchUser records activity.
func (s *Store) TouchUser(ctx context.Context, userID string) {
	s.Pool.Exec(ctx, `UPDATE "user" SET last_seen_at=now() WHERE id=$1`, userID)
}

// CountUsers is used to detect first-run setup.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM "user" WHERE is_agent=false`).Scan(&n)
	return n, err
}

// ListUsers returns all human users in the workspace.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+userCols+` FROM "user" WHERE is_agent=false ORDER BY lower(name)`)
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

// ---------------- sessions ----------------

type Session struct {
	ID        string
	UserID    string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// CreateSession stores a hashed session token.
func (s *Store) CreateSession(ctx context.Context, id, tokenHash, userID, ip, ua string, ttl time.Duration) (*Session, error) {
	var sess Session
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO session(id,token_hash,user_id,ip_address,user_agent,expires_at,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,now(),now()) RETURNING id,user_id,expires_at,created_at`,
		id, tokenHash, userID, ip, ua, time.Now().Add(ttl)).Scan(&sess.ID, &sess.UserID, &sess.ExpiresAt, &sess.CreatedAt)
	return &sess, err
}

// UserBySessionToken resolves a session token hash to its user.
func (s *Store) UserBySessionToken(ctx context.Context, tokenHash string) (*User, *Session, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT u.id,u.name,u.email,u.email_verified,u.image,u.username,u.display_username,u.role,u.active,u.is_agent,u.password_hash,u.last_seen_at,u.created_at,u.updated_at,
		       s.id,s.user_id,s.expires_at,s.created_at
		FROM session s JOIN "user" u ON u.id=s.user_id
		WHERE s.token_hash=$1 AND s.expires_at > now() AND u.active`, tokenHash)
	var u User
	var sess Session
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.EmailVerified, &u.Image, &u.Username,
		&u.DisplayUsername, &u.Role, &u.Active, &u.IsAgent, &u.PasswordHash,
		&u.LastSeenAt, &u.CreatedAt, &u.UpdatedAt,
		&sess.ID, &sess.UserID, &sess.ExpiresAt, &sess.CreatedAt)
	if err != nil {
		return nil, nil, err
	}
	return &u, &sess, nil
}

// DeleteSession removes one session.
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM session WHERE id=$1`, id)
	return err
}

// DeleteExpiredSessions housekeeping.
func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM session WHERE expires_at < now()`)
	return err
}

// ---------------- API keys ----------------

// CreateAPIKey stores a hashed key and returns the record.
func (s *Store) CreateAPIKey(ctx context.Context, id, userID, name, prefix, hash string, expires *time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO apikey(id,user_id,name,prefix,key_hash,expires_at) VALUES($1,$2,$3,$4,$5,$6)`,
		id, userID, name, prefix, hash, expires)
	return err
}

// UserByAPIKeyHash resolves a key to its owner, if not expired.
func (s *Store) UserByAPIKeyHash(ctx context.Context, hash string) (*User, error) {
	u, err := One(s.Pool.QueryRow(ctx, `
		SELECT `+userCols+` FROM "user" u JOIN apikey k ON k.user_id=u.id
		WHERE k.key_hash=$1 AND (k.expires_at IS NULL OR k.expires_at > now()) AND u.active`, hash), scanUser)
	if err != nil {
		return nil, err
	}
	s.Pool.Exec(ctx, `UPDATE apikey SET last_used_at=now() WHERE key_hash=$1`, hash)
	return u, nil
}

// ListAPIKeys lists a user's keys.
func (s *Store) ListAPIKeys(ctx context.Context, userID string) ([]APIKey, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,user_id,name,prefix,last_used_at,expires_at,created_at FROM apikey WHERE user_id=$1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIKey
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.UserID, &k.Name, &k.Prefix, &k.LastUsedAt, &k.ExpiresAt, &k.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DeleteAPIKey removes a key owned by userID.
func (s *Store) DeleteAPIKey(ctx context.Context, id, userID string) error {
	res, err := s.Pool.Exec(ctx, `DELETE FROM apikey WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- verification tokens ----------------

// CreateVerification stores a one-time token for invites or password resets.
func (s *Store) CreateVerification(ctx context.Context, id, typ, identifier, value string, ttl time.Duration) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO verification(id,type,identifier,value,expires_at) VALUES($1,$2,$3,$4,$5)`,
		id, typ, strings.ToLower(identifier), value, time.Now().Add(ttl))
	return err
}

// ConsumeVerification returns the value for a valid token and deletes it.
func (s *Store) ConsumeVerification(ctx context.Context, typ, token string) (string, string, error) {
	var id, identifier string
	err := s.Pool.QueryRow(ctx, `DELETE FROM verification WHERE type=$1 AND value=$2 AND expires_at>now() RETURNING id, identifier`, typ, token).Scan(&id, &identifier)
	return identifier, id, err
}

// PeekVerification returns the identifier without consuming the token.
func (s *Store) PeekVerification(ctx context.Context, typ, token string) (string, error) {
	var identifier string
	err := s.Pool.QueryRow(ctx, `SELECT identifier FROM verification WHERE type=$1 AND value=$2 AND expires_at>now()`, typ, token).Scan(&identifier)
	return identifier, err
}
