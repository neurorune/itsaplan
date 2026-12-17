package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// OIDCState is one in-flight authorization request. It is consumed exactly
// once by the callback so a replayed state cannot mint a second session.
type OIDCState struct {
	State        string
	Nonce        string
	CodeVerifier string
	RedirectTo   string
	LinkUserID   *string
}

// CreateOIDCState stores state/nonce/PKCE verifier for one sign-in attempt.
func (s *Store) CreateOIDCState(ctx context.Context, st OIDCState, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO oidc_auth_state(state,nonce,code_verifier,redirect_to,link_user_id,created_at,expires_at)
		VALUES($1,$2,NULLIF($3,''),NULLIF($4,''),$5,now(),now()+make_interval(secs => $6::double precision))`,
		st.State, st.Nonce, st.CodeVerifier, st.RedirectTo, st.LinkUserID, int(ttl.Seconds()))
	return err
}

// ConsumeOIDCState atomically deletes and returns an unexpired state row.
func (s *Store) ConsumeOIDCState(ctx context.Context, state string) (*OIDCState, error) {
	var st OIDCState
	var verifier, redirect *string
	err := s.Pool.QueryRow(ctx, `DELETE FROM oidc_auth_state WHERE state=$1 AND expires_at>now()
		RETURNING state,nonce,code_verifier,redirect_to,link_user_id`, state).
		Scan(&st.State, &st.Nonce, &verifier, &redirect, &st.LinkUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if verifier != nil {
		st.CodeVerifier = *verifier
	}
	if redirect != nil {
		st.RedirectTo = *redirect
	}
	return &st, nil
}

// CleanupOIDCStates removes expired authorization requests.
func (s *Store) CleanupOIDCStates(ctx context.Context) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM oidc_auth_state WHERE expires_at < now() - interval '1 hour'`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
