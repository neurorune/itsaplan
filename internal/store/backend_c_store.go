package store

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var pgxNoRows = pgx.ErrNoRows

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func ptrVal(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ---------------- push subscriptions ----------------

type PushSubscriptionRow struct {
	ID        int       `json:"id"`
	Endpoint  string    `json:"endpoint"`
	CreatedAt time.Time `json:"createdAt"`
}

const maxPushSubscriptions = 10

// ListPushSubscriptions lists a user's browser subscriptions newest first.
func (s *Store) ListPushSubscriptions(ctx context.Context, userID string) ([]PushSubscriptionRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, endpoint, created_at FROM push_subscription WHERE user_id=$1
		ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PushSubscriptionRow{}
	for rows.Next() {
		var id int64
		var p PushSubscriptionRow
		if err := rows.Scan(&id, &p.Endpoint, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.ID = int(id)
		out = append(out, p)
	}
	return out, rows.Err()
}

// SavePushSubscription upserts a browser subscription for a user, keeping at
// most ten per user by dropping the oldest.
func (s *Store) SavePushSubscription(ctx context.Context, userID, endpoint, p256dh, auth, vapidKey string) (*PushSubscriptionRow, error) {
	var out PushSubscriptionRow
	err := s.Tx(ctx, func(tx pgxTx) error {
		var owner string
		err := tx.QueryRow(ctx, `SELECT user_id FROM push_subscription WHERE endpoint=$1`, endpoint).Scan(&owner)
		if err == nil && owner != userID {
			return errors.New("push subscription belongs to another account")
		}
		if err != nil && !errors.Is(err, pgxNoRows) {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO push_subscription(user_id,endpoint,p256dh,auth,vapid_public_key)
			VALUES($1,$2,$3,$4,$5)
			ON CONFLICT (endpoint) DO UPDATE SET p256dh=EXCLUDED.p256dh, auth=EXCLUDED.auth,
				vapid_public_key=EXCLUDED.vapid_public_key
			RETURNING id, endpoint, created_at`, userID, endpoint, p256dh, auth, vapidKey).
			Scan(&id, &out.Endpoint, &out.CreatedAt); err != nil {
			return err
		}
		out.ID = int(id)
		_, err = tx.Exec(ctx, `DELETE FROM push_subscription WHERE user_id=$1 AND id NOT IN (
			SELECT id FROM push_subscription WHERE user_id=$1 ORDER BY created_at DESC, id DESC LIMIT $2)`,
			userID, maxPushSubscriptions)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// DeletePushSubscription removes a user's subscription by endpoint or id.
func (s *Store) DeletePushSubscription(ctx context.Context, userID, endpoint string) error {
	if endpoint != "" {
		_, err := s.Pool.Exec(ctx, `DELETE FROM push_subscription WHERE user_id=$1 AND endpoint=$2`, userID, endpoint)
		return err
	}
	return nil
}

func (s *Store) DeletePushSubscriptionByID(ctx context.Context, userID string, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM push_subscription WHERE user_id=$1 AND id=$2`, userID, id)
	return err
}

func (s *Store) DeletePushSubscriptionByIDGlobal(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM push_subscription WHERE id=$1`, id)
	return err
}

// PushSubscriptionKeys returns encryption keys for a user (used by delivery).
func (s *Store) PushSubscriptionKeys(ctx context.Context, userID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, endpoint, p256dh, auth, vapid_public_key FROM push_subscription WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var endpoint, p256dh, auth, vapid string
		if err := rows.Scan(&id, &endpoint, &p256dh, &auth, &vapid); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": int(id), "endpoint": endpoint, "p256dh": p256dh, "auth": auth, "vapidPublicKey": vapid})
	}
	return out, rows.Err()
}

// PushSubscriptionByID loads one subscription for the worker.
func (s *Store) PushSubscriptionByID(ctx context.Context, id int) (map[string]any, error) {
	var endpoint, p256dh, auth, vapid string
	err := s.Pool.QueryRow(ctx, `SELECT endpoint, p256dh, auth, vapid_public_key FROM push_subscription WHERE id=$1`, id).
		Scan(&endpoint, &p256dh, &auth, &vapid)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "endpoint": endpoint, "p256dh": p256dh, "auth": auth, "vapidPublicKey": vapid}, nil
}

// ---------------- Slack / Discord accounts ----------------

type SlackAccountRow struct {
	SlackTeamID   string     `json:"slackTeamId"`
	SlackTeamName *string    `json:"slackTeamName"`
	Available     bool       `json:"available"`
	Name          *string    `json:"-"`
	LinkedAt      *time.Time `json:"-"`
}

type SlackSetting struct {
	WorkspaceID   int    `json:"workspaceId,omitempty"`
	Enabled       bool   `json:"enabled"`
	Own           bool   `json:"own"`
	BotToken      string `json:"-"`
	ClientID      string `json:"clientId"`
	ClientSecret  string `json:"-"`
	SlackTeamID   string `json:"-"`
	SlackTeamName string `json:"slackTeamName"`
}

func (s *Store) GetSlackSetting(ctx context.Context, workspaceID int) (*SlackSetting, error) {
	st := &SlackSetting{WorkspaceID: workspaceID}
	err := s.Pool.QueryRow(ctx, `SELECT enabled, own, bot_token, client_id, client_secret, slack_team_id, slack_team_name
		FROM workspace_slack_setting WHERE workspace_id=$1`, workspaceID).
		Scan(&st.Enabled, &st.Own, &st.BotToken, &st.ClientID, &st.ClientSecret, &st.SlackTeamID, &st.SlackTeamName)
	if errors.Is(err, pgxNoRows) {
		return st, nil
	}
	return st, err
}

func (s *Store) SaveSlackSetting(ctx context.Context, st *SlackSetting) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO workspace_slack_setting(workspace_id,enabled,own,bot_token,client_id,client_secret,slack_team_id,slack_team_name,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,now())
		ON CONFLICT (workspace_id) DO UPDATE SET enabled=EXCLUDED.enabled, own=EXCLUDED.own,
		bot_token=EXCLUDED.bot_token, client_id=EXCLUDED.client_id, client_secret=EXCLUDED.client_secret,
		slack_team_id=EXCLUDED.slack_team_id, slack_team_name=EXCLUDED.slack_team_name, updated_at=now()`,
		st.WorkspaceID, st.Enabled, st.Own, st.BotToken, st.ClientID, st.ClientSecret, st.SlackTeamID, st.SlackTeamName)
	return err
}

func (s *Store) ListSlackAccounts(ctx context.Context, userID string) ([]SlackAccountRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT w.slack_team_id, w.slack_team_name, a.name, a.linked_at
		FROM workspace_slack_setting w
		JOIN team t ON t.workspace_id=w.workspace_id
		JOIN project p ON p.team_id=t.id AND p.archived_at IS NULL
		JOIN project_member pm ON pm.project_id=p.id AND pm.user_id=$1
		LEFT JOIN user_slack_account a ON a.user_id=$1 AND a.slack_team_id=w.slack_team_id
		WHERE w.enabled=true AND w.slack_team_id<>''
		ORDER BY w.slack_team_name`, userID)
	if err != nil {
		return nil, err
	}
	out := []SlackAccountRow{}
	seen := map[string]bool{}
	for rows.Next() {
		var teamID string
		var teamName, name *string
		var linkedAt *time.Time
		if err := rows.Scan(&teamID, &teamName, &name, &linkedAt); err != nil {
			rows.Close()
			return nil, err
		}
		seen[teamID] = true
		out = append(out, SlackAccountRow{SlackTeamID: teamID, SlackTeamName: teamName,
			Available: true, Name: name, LinkedAt: linkedAt})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	lrows, err := s.Pool.Query(ctx, `SELECT slack_team_id, name, linked_at FROM user_slack_account WHERE user_id=$1`, userID)
	if err == nil {
		for lrows.Next() {
			var teamID string
			var name *string
			var linkedAt *time.Time
			if err := lrows.Scan(&teamID, &name, &linkedAt); err == nil && !seen[teamID] {
				out = append(out, SlackAccountRow{SlackTeamID: teamID, Available: false, Name: name, LinkedAt: linkedAt})
			}
		}
		lrows.Close()
	}
	return out, nil
}

func (s *Store) CreateSlackLinkRequest(ctx context.Context, state, userID, slackTeamID string, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO slack_link_request(state,user_id,slack_team_id,expires_at) VALUES($1,$2,$3,$4)`,
		state, userID, slackTeamID, expires)
	return err
}

func (s *Store) ConsumeSlackLinkRequest(ctx context.Context, state, userID string) (string, error) {
	var slackTeamID string
	err := s.Pool.QueryRow(ctx, `SELECT slack_team_id FROM slack_link_request WHERE state=$1 AND user_id=$2 AND expires_at>now()`,
		state, userID).Scan(&slackTeamID)
	if errors.Is(err, pgxNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	_, _ = s.Pool.Exec(ctx, `DELETE FROM slack_link_request WHERE state=$1`, state)
	return slackTeamID, nil
}

func (s *Store) SaveSlackAccount(ctx context.Context, slackTeamID, userID, slackUserID, name string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO user_slack_account(slack_team_id,user_id,slack_user_id,name,linked_at)
		VALUES($1,$2,$3,$4,now())
		ON CONFLICT (slack_team_id,user_id) DO UPDATE SET slack_user_id=EXCLUDED.slack_user_id,
		name=EXCLUDED.name, linked_at=now()`, slackTeamID, userID, slackUserID, name)
	return err
}

func (s *Store) DeleteSlackAccount(ctx context.Context, slackTeamID, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM user_slack_account WHERE slack_team_id=$1 AND user_id=$2`, slackTeamID, userID)
	return err
}

// SlackAccountFor returns the Slack user id linked to this workspace account,
// or ErrNotFound when the member has not connected Slack there.
func (s *Store) SlackAccountFor(ctx context.Context, slackTeamID, userID string) (string, error) {
	var slackUserID string
	err := s.Pool.QueryRow(ctx, `SELECT slack_user_id FROM user_slack_account WHERE slack_team_id=$1 AND user_id=$2`,
		slackTeamID, userID).Scan(&slackUserID)
	if errors.Is(err, pgxNoRows) {
		return "", ErrNotFound
	}
	return slackUserID, err
}

type DiscordAccountRow struct {
	DiscordID string     `json:"discordId"`
	Username  *string    `json:"username,omitempty"`
	Name      *string    `json:"name,omitempty"`
	LinkedAt  *time.Time `json:"linkedAt,omitempty"`
}

type DiscordSetting struct {
	WorkspaceID     int    `json:"workspaceId,omitempty"`
	Enabled         bool   `json:"enabled"`
	Own             bool   `json:"own"`
	BotToken        string `json:"-"`
	ClientSecret    string `json:"-"`
	ApplicationID   string `json:"-"`
	ApplicationName string `json:"applicationName"`
}

func (s *Store) GetDiscordSetting(ctx context.Context, workspaceID int) (*DiscordSetting, error) {
	st := &DiscordSetting{WorkspaceID: workspaceID}
	err := s.Pool.QueryRow(ctx, `SELECT enabled, own, bot_token, client_secret, application_id, application_name
		FROM workspace_discord_setting WHERE workspace_id=$1`, workspaceID).
		Scan(&st.Enabled, &st.Own, &st.BotToken, &st.ClientSecret, &st.ApplicationID, &st.ApplicationName)
	if errors.Is(err, pgxNoRows) {
		return st, nil
	}
	return st, err
}

func (s *Store) SaveDiscordSetting(ctx context.Context, st *DiscordSetting) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO workspace_discord_setting(workspace_id,enabled,own,bot_token,client_secret,application_id,application_name,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,now())
		ON CONFLICT (workspace_id) DO UPDATE SET enabled=EXCLUDED.enabled, own=EXCLUDED.own,
		bot_token=EXCLUDED.bot_token, client_secret=EXCLUDED.client_secret,
		application_id=EXCLUDED.application_id, application_name=EXCLUDED.application_name, updated_at=now()`,
		st.WorkspaceID, st.Enabled, st.Own, st.BotToken, st.ClientSecret, st.ApplicationID, st.ApplicationName)
	return err
}

func (s *Store) DiscordAccountFor(ctx context.Context, userID string) (*DiscordAccountRow, error) {
	var a DiscordAccountRow
	err := s.Pool.QueryRow(ctx, `SELECT discord_id, username, name, linked_at FROM user_discord_account WHERE user_id=$1`, userID).
		Scan(&a.DiscordID, &a.Username, &a.Name, &a.LinkedAt)
	if errors.Is(err, pgxNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) CreateDiscordLinkRequest(ctx context.Context, state, userID string, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO discord_link_request(state,user_id,expires_at) VALUES($1,$2,$3)`, state, userID, expires)
	return err
}

func (s *Store) ConsumeDiscordLinkRequest(ctx context.Context, state, userID string) error {
	var id string
	err := s.Pool.QueryRow(ctx, `SELECT user_id FROM discord_link_request WHERE state=$1 AND user_id=$2 AND expires_at>now()`,
		state, userID).Scan(&id)
	if errors.Is(err, pgxNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	_, _ = s.Pool.Exec(ctx, `DELETE FROM discord_link_request WHERE state=$1`, state)
	return nil
}

func (s *Store) SaveDiscordAccount(ctx context.Context, userID, discordID, username, name string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO user_discord_account(user_id,discord_id,username,name,linked_at,updated_at)
		VALUES($1,$2,NULLIF($3,''),NULLIF($4,''),now(),now())
		ON CONFLICT (user_id) DO UPDATE SET discord_id=EXCLUDED.discord_id,
		username=EXCLUDED.username, name=EXCLUDED.name, linked_at=now(), updated_at=now()`,
		userID, discordID, username, name)
	return err
}

func (s *Store) DeleteDiscordAccount(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM user_discord_account WHERE user_id=$1`, userID)
	return err
}

// ---------------- SCIM ----------------

type ScimGroupRow struct {
	ID          string            `json:"id"`
	WorkspaceID *int              `json:"workspaceId,omitempty"`
	ExternalID  *string           `json:"externalId,omitempty"`
	DisplayName string            `json:"displayName"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
	Members     []ScimGroupMember `json:"members"`
}

type ScimGroupMember struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
}

func (s *Store) ScimGroupByID(ctx context.Context, id string) (*ScimGroupRow, error) {
	var g ScimGroupRow
	err := s.Pool.QueryRow(ctx, `SELECT id, workspace_id, external_id, display_name, created_at, updated_at
		FROM scim_group WHERE id=$1`, id).
		Scan(&g.ID, &g.WorkspaceID, &g.ExternalID, &g.DisplayName, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, pgxNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g.Members, _ = s.ScimGroupMembers(ctx, id)
	return &g, nil
}

func (s *Store) ScimGroupMembers(ctx context.Context, groupID string) ([]ScimGroupMember, error) {
	rows, err := s.Pool.Query(ctx, `SELECT m.user_id, u.name FROM scim_group_member m
		JOIN "user" u ON u.id=m.user_id WHERE m.group_id=$1 ORDER BY u.name`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScimGroupMember{}
	for rows.Next() {
		var m ScimGroupMember
		if err := rows.Scan(&m.UserID, &m.Name); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) ListScimGroups(ctx context.Context, workspaceID *int, displayName string, limit, offset int) ([]ScimGroupRow, int, error) {
	if limit <= 0 {
		limit = 100
	}
	q := `SELECT id, workspace_id, external_id, display_name, created_at, updated_at FROM scim_group WHERE 1=1`
	args := []any{}
	if workspaceID == nil {
		q += ` AND workspace_id IS NULL`
	} else {
		args = append(args, *workspaceID)
		q += ` AND workspace_id=$` + itoa(len(args))
	}
	if displayName != "" {
		args = append(args, strings.ToLower(displayName))
		q += ` AND lower(display_name)=$` + itoa(len(args))
	}
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM (`+q+`) x`, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q += ` ORDER BY lower(display_name), id LIMIT $` + itoa(len(args)+1) + ` OFFSET $` + itoa(len(args)+2)
	args = append(args, limit, offset)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []ScimGroupRow{}
	for rows.Next() {
		var g ScimGroupRow
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.ExternalID, &g.DisplayName, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, 0, err
		}
		g.Members, _ = s.ScimGroupMembers(ctx, g.ID)
		out = append(out, g)
	}
	return out, total, rows.Err()
}

func (s *Store) CreateScimGroup(ctx context.Context, g *ScimGroupRow) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO scim_group(id,workspace_id,external_id,display_name,created_at,updated_at)
			VALUES($1,$2,$3,$4,now(),now()) RETURNING created_at, updated_at`,
			g.ID, NullInt(g.WorkspaceID), g.ExternalID, g.DisplayName).Scan(&g.CreatedAt, &g.UpdatedAt); err != nil {
			return err
		}
		return replaceScimMembersTx(ctx, tx, g.ID, g.Members)
	})
}

func replaceScimMembersTx(ctx context.Context, tx pgxTx, groupID string, members []ScimGroupMember) error {
	if _, err := tx.Exec(ctx, `DELETE FROM scim_group_member WHERE group_id=$1`, groupID); err != nil {
		return err
	}
	for _, m := range members {
		if strings.TrimSpace(m.UserID) == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO scim_group_member(group_id,user_id)
			SELECT $1,id FROM "user" WHERE id=$2 ON CONFLICT DO NOTHING`, groupID, m.UserID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) UpdateScimGroup(ctx context.Context, g *ScimGroupRow) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		tag, err := tx.Exec(ctx, `UPDATE scim_group SET display_name=$2, external_id=$3, updated_at=now() WHERE id=$1`,
			g.ID, g.DisplayName, g.ExternalID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return replaceScimMembersTx(ctx, tx, g.ID, g.Members)
	})
}

func (s *Store) DeleteScimGroup(ctx context.Context, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM scim_group WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ScimGroupMapping(ctx context.Context, groupID string) (map[string]any, error) {
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT mapping FROM scim_group_mapping WHERE group_id=$1`, groupID).Scan(&raw)
	if errors.Is(err, pgxNoRows) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out map[string]any
	_ = DecodeJSON(raw, &out)
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

func (s *Store) SetScimGroupMapping(ctx context.Context, groupID string, mapping any) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO scim_group_mapping(group_id,mapping,updated_at) VALUES($1,$2,now())
		ON CONFLICT (group_id) DO UPDATE SET mapping=EXCLUDED.mapping, updated_at=now()`, groupID, JSON(mapping))
	return err
}

func (s *Store) UpdateScimUserAccount(ctx context.Context, id, email, name string, active bool, externalID *string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE "user" SET email=CASE WHEN $2<>'' THEN $2 ELSE email END,
		name=CASE WHEN $3<>'' THEN $3 ELSE name END, active=$4,
		external_id=COALESCE($5,external_id), updated_at=now() WHERE id=$1`,
		id, email, name, active, NullStr(externalID))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetUserExternalID(ctx context.Context, id, externalID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE "user" SET external_id=$2, updated_at=now() WHERE id=$1`, id, externalID)
	return err
}

func (s *Store) UserByExternalID(ctx context.Context, externalID string) (*User, error) {
	return One(s.Pool.QueryRow(ctx, `SELECT `+userCols+` FROM "user" WHERE external_id=$1 LIMIT 1`, externalID), scanUser)
}

// ---------------- Git provider connections / repositories ----------------

type GitConnectionRow struct {
	ID           int       `json:"id"`
	WorkspaceID  int       `json:"workspaceId"`
	Provider     string    `json:"provider"`
	BaseURL      string    `json:"baseUrl"`
	AccountLogin string    `json:"accountLogin"`
	AccountName  *string   `json:"accountName,omitempty"`
	AccountID    *string   `json:"accountId,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

func (s *Store) GitConnectionByID(ctx context.Context, id int) (*GitConnectionRow, error) {
	var g GitConnectionRow
	var baseURL *string
	err := s.Pool.QueryRow(ctx, `SELECT id, workspace_id, provider, base_url,
		COALESCE(account_login,''), account_name, account_id, created_at, COALESCE(updated_at,created_at)
		FROM git_provider_connection WHERE id=$1`, id).
		Scan(&g.ID, &g.WorkspaceID, &g.Provider, &baseURL, &g.AccountLogin, &g.AccountName, &g.AccountID, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, pgxNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if baseURL != nil {
		g.BaseURL = *baseURL
	}
	if g.BaseURL == "" {
		g.BaseURL = defaultGitBaseURL(g.Provider)
	}
	return &g, nil
}

func (s *Store) GitConnectionToken(ctx context.Context, id int) (string, error) {
	var token string
	err := s.Pool.QueryRow(ctx, `SELECT token FROM git_provider_connection WHERE id=$1`, id).Scan(&token)
	return token, err
}

func (s *Store) GitConnectionsForProject(ctx context.Context, workspaceID, projectID int) ([]GitConnectionRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT c.id, c.workspace_id, c.provider, c.base_url,
		COALESCE(c.account_login,''), c.account_name, c.account_id, c.created_at, COALESCE(c.updated_at,c.created_at)
		FROM git_provider_connection c
		LEFT JOIN git_repository r ON r.connection_id=c.id AND r.project_id=$2
		WHERE c.workspace_id=$1 ORDER BY c.id`, workspaceID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GitConnectionRow{}
	for rows.Next() {
		var g GitConnectionRow
		var baseURL *string
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.Provider, &baseURL, &g.AccountLogin, &g.AccountName, &g.AccountID, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		if baseURL != nil {
			g.BaseURL = *baseURL
		}
		if g.BaseURL == "" {
			g.BaseURL = defaultGitBaseURL(g.Provider)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func defaultGitBaseURL(provider string) string {
	switch provider {
	case "gitlab":
		return "https://gitlab.com"
	case "gitea":
		return "https://gitea.com"
	case "forgejo":
		return "https://codeberg.org"
	case "bitbucket":
		return "https://bitbucket.org"
	default:
		return "https://github.com"
	}
}

type GitRepositoryRow struct {
	ID                int       `json:"id"`
	ProjectID         int       `json:"projectId"`
	ConnectionID      *int      `json:"connectionId,omitempty"`
	Provider          string    `json:"provider"`
	ExternalID        string    `json:"externalId"`
	FullName          string    `json:"fullName"`
	WebURL            string    `json:"webUrl"`
	BaseURL           string    `json:"baseUrl"`
	Status            string    `json:"status"`
	LastError         *string   `json:"lastError"`
	IssueSync         string    `json:"issueSync"`
	IssueColumnID     *int      `json:"issueColumnId"`
	IssueComments     bool      `json:"issueComments"`
	IssueCommentsPush bool      `json:"issueCommentsPush"`
	LabelMappings     string    `json:"-"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

func (s *Store) ListGitRepositoryRows(ctx context.Context, projectID int) ([]GitRepositoryRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.id, r.project_id, r.connection_id, r.provider, COALESCE(r.external_id,''),
		CASE WHEN r.full_name<>'' THEN r.full_name ELSE COALESCE(r.owner_name,'')||CASE WHEN r.owner_name<>'' THEN '/' ELSE '' END||COALESCE(r.repo_name,'') END,
		COALESCE(NULLIF(r.web_url,''), ''), r.created_at, COALESCE(r.updated_at,r.created_at),
		COALESCE(r.status,'connected'), r.last_error, COALESCE(r.issue_sync,'off'), r.issue_column_id,
		COALESCE(r.issue_comments,false), COALESCE(r.issue_comments_push,false), COALESCE(r.label_mappings,'[]'::jsonb)
		FROM git_repository r WHERE r.project_id=$1 ORDER BY r.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GitRepositoryRow{}
	for rows.Next() {
		var r GitRepositoryRow
		var webURL string
		var labelMappings []byte
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.ConnectionID, &r.Provider, &r.ExternalID, &r.FullName,
			&webURL, &r.CreatedAt, &r.UpdatedAt, &r.Status, &r.LastError, &r.IssueSync, &r.IssueColumnID,
			&r.IssueComments, &r.IssueCommentsPush, &labelMappings); err != nil {
			return nil, err
		}
		r.LabelMappings = string(labelMappings)
		r.BaseURL = defaultGitBaseURL(r.Provider)
		if r.ConnectionID != nil {
			if conn, err := s.GitConnectionByID(ctx, *r.ConnectionID); err == nil && conn.BaseURL != "" {
				r.BaseURL = conn.BaseURL
			}
		}
		if webURL == "" || !strings.HasPrefix(webURL, "http") {
			webURL = strings.TrimRight(r.BaseURL, "/") + "/" + r.FullName
		}
		r.WebURL = webURL
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GitRepositoryRowByID(ctx context.Context, projectID, id int) (*GitRepositoryRow, error) {
	rows, err := s.ListGitRepositoryRows(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i], nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) AddGitRepositoryManaged(ctx context.Context, r *GitRepositoryRow) error {
	parts := strings.SplitN(r.FullName, "/", 2)
	owner, repo := "", r.FullName
	if len(parts) == 2 {
		owner, repo = parts[0], parts[1]
	}
	var existingID int
	err := s.Pool.QueryRow(ctx, `SELECT id FROM git_repository WHERE project_id=$1 AND lower(full_name)=lower($2)`,
		r.ProjectID, r.FullName).Scan(&existingID)
	if err == nil {
		r.ID = existingID
		_, err = s.Pool.Exec(ctx, `UPDATE git_repository SET connection_id=COALESCE($2,connection_id), provider=$3,
			external_id=NULLIF($4,''), full_name=$5, web_url=$6, owner_name=$7, repo_name=$8, updated_at=now() WHERE id=$1`,
			r.ID, NullInt(r.ConnectionID), r.Provider, r.ExternalID, r.FullName, r.WebURL, owner, repo)
		return err
	}
	if !errors.Is(err, pgxNoRows) {
		return err
	}
	err = s.Pool.QueryRow(ctx, `INSERT INTO git_repository(project_id,connection_id,provider,external_id,full_name,
		web_url,owner_name,repo_name,issue_sync,issue_comments,issue_comments_push,created_at,updated_at)
		VALUES($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10,$11,now(),now()) RETURNING id, created_at, updated_at`,
		r.ProjectID, NullInt(r.ConnectionID), r.Provider, r.ExternalID, r.FullName, r.WebURL, owner, repo,
		r.IssueSync, r.IssueComments, r.IssueCommentsPush).Scan(&r.ID, &r.CreatedAt, &r.UpdatedAt)
	return err
}

func (s *Store) UpdateGitRepositoryManaged(ctx context.Context, id, projectID int, issueSync string, columnID *int, comments, commentsPush *bool, labelMappings *string) error {
	sets := []string{}
	args := []any{id, projectID}
	add := func(expr string, v any) {
		args = append(args, v)
		sets = append(sets, expr+"=$"+itoa(len(args)))
	}
	if issueSync != "" {
		add("issue_sync", issueSync)
	}
	if columnID != nil {
		add("issue_column_id", *columnID)
	}
	if comments != nil {
		add("issue_comments", *comments)
	}
	if commentsPush != nil {
		add("issue_comments_push", *commentsPush)
	}
	if labelMappings != nil {
		args = append(args, *labelMappings)
		sets = append(sets, "label_mappings=$"+itoa(len(args))+"::jsonb")
	}
	sets = append(sets, "updated_at=now()")
	tag, err := s.Pool.Exec(ctx, `UPDATE git_repository SET `+strings.Join(sets, ",")+` WHERE id=$1 AND project_id=$2`, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteGitRepositoryRow(ctx context.Context, id, projectID int) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM git_repository WHERE id=$1 AND project_id=$2`, id, projectID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) TeamSyncedRepositories(ctx context.Context, teamID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.id, r.full_name, p.id, p.name, r.provider, COALESCE(c.base_url,''), COALESCE(r.web_url,'')
		FROM git_repository r JOIN project p ON p.id=r.project_id
		LEFT JOIN git_provider_connection c ON c.id=r.connection_id
		WHERE p.team_id=$1 ORDER BY r.full_name, p.name`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, projectID int
		var fullName, projectName, provider, baseURL, webURL string
		if err := rows.Scan(&id, &fullName, &projectID, &projectName, &provider, &baseURL, &webURL); err != nil {
			return nil, err
		}
		if baseURL == "" {
			baseURL = defaultGitBaseURL(provider)
		}
		if webURL == "" {
			webURL = strings.TrimRight(baseURL, "/") + "/" + fullName
		}
		out = append(out, map[string]any{"externalId": fullName, "fullName": fullName,
			"webUrl": webURL, "projects": []map[string]any{{"id": projectID, "name": projectName}}})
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

// ---------------- Git settings / development links ----------------

func (s *Store) FindProjectByGitWebhookID(ctx context.Context, webhookID string) (int, map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT project_id, value FROM project_setting WHERE key='git'`)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int
		var raw []byte
		if err := rows.Scan(&pid, &raw); err != nil {
			return 0, nil, err
		}
		var m map[string]any
		if DecodeJSON(raw, &m) == nil {
			if id, _ := m["webhookId"].(string); id != "" && id == webhookID {
				return pid, m, nil
			}
		}
	}
	return 0, nil, ErrNotFound
}

func (s *Store) ClaimGitDelivery(ctx context.Context, projectID int, deliveryID string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `INSERT INTO git_webhook_delivery(project_id,delivery_id) VALUES($1,$2)
		ON CONFLICT (project_id,delivery_id) DO NOTHING`, projectID, deliveryID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ReleaseGitDelivery(ctx context.Context, projectID int, deliveryID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM git_webhook_delivery WHERE project_id=$1 AND delivery_id=$2`, projectID, deliveryID)
	return err
}

type GitDevLink struct {
	ID             int              `json:"id"`
	IssueID        int              `json:"issueId,omitempty"`
	Provider       string           `json:"provider"`
	Repository     string           `json:"repository"`
	Kind           string           `json:"kind"`
	Number         *int             `json:"number"`
	Title          string           `json:"title"`
	URL            *string          `json:"url"`
	State          string           `json:"state"`
	Draft          bool             `json:"draft"`
	SourceBranch   *string          `json:"sourceBranch"`
	TargetBranch   string           `json:"targetBranch"`
	HeadSHA        *string          `json:"headSha"`
	PipelineStatus *string          `json:"pipelineStatus"`
	PipelineURL    *string          `json:"pipelineUrl"`
	CheckStatus    *string          `json:"checkStatus"`
	Checks         []map[string]any `json:"checks"`
	ExternalKey    *string          `json:"-"`
	UpdatedAt      time.Time        `json:"updatedAt"`
	CreatedAt      time.Time        `json:"createdAt"`
}

func scanGitDevLinks(rows pgxRows) ([]GitDevLink, error) {
	defer rows.Close()
	out := []GitDevLink{}
	for rows.Next() {
		var l GitDevLink
		var checks []byte
		var repo, url, title, state, target string
		if err := rows.Scan(&l.ID, &l.IssueID, &l.Provider, &repo, &l.Kind, &l.Number, &title, &url,
			&state, &l.Draft, &l.SourceBranch, &target, &l.HeadSHA, &l.PipelineStatus, &l.PipelineURL,
			&l.CheckStatus, &checks, &l.ExternalKey, &l.UpdatedAt, &l.CreatedAt); err != nil {
			return nil, err
		}
		l.Repository = repo
		l.Title = title
		l.State = state
		if url != "" {
			l.URL = &url
		}
		l.TargetBranch = target
		l.Checks = []map[string]any{}
		if len(checks) > 0 {
			_ = DecodeJSON(checks, &l.Checks)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

const gitDevCols = `id,issue_id,provider,repo,kind,number,title,url,state,draft,source_branch,target_branch,
head_sha,pipeline_status,pipeline_url,check_status,checks,external_key,updated_at,created_at`

func (s *Store) GitDevLinksForIssue(ctx context.Context, issueID int) ([]GitDevLink, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+gitDevCols+` FROM git_issue_link WHERE issue_id=$1
		ORDER BY updated_at DESC, id DESC`, issueID)
	if err != nil {
		return nil, err
	}
	return scanGitDevLinks(rows)
}

func (s *Store) UpsertGitDevLink(ctx context.Context, l *GitDevLink) (bool, error) {
	var existingID int
	q := `SELECT id FROM git_issue_link WHERE issue_id=$1 AND provider=$2 AND repo=$3 AND kind=$4`
	args := []any{l.IssueID, l.Provider, l.Repository, l.Kind}
	if l.Number != nil {
		q += ` AND number=$5`
		args = append(args, *l.Number)
	} else if l.ExternalKey != nil {
		q += ` AND external_key=$5`
		args = append(args, *l.ExternalKey)
	} else {
		q += ` AND COALESCE(source_branch,'')=$5`
		src := ""
		if l.SourceBranch != nil {
			src = *l.SourceBranch
		}
		args = append(args, src)
	}
	err := s.Pool.QueryRow(ctx, q+` LIMIT 1`, args...).Scan(&existingID)
	if err == nil {
		l.ID = existingID
		_, err = s.Pool.Exec(ctx, `UPDATE git_issue_link SET title=$2, url=$3, state=$4, draft=$5,
			source_branch=$6, target_branch=$7, head_sha=$8, pipeline_status=$9, pipeline_url=$10,
			check_status=$11, checks=$12, external_key=$13, updated_at=now() WHERE id=$1`,
			l.ID, l.Title, ptrVal(l.URL), l.State, l.Draft, NullStr(l.SourceBranch), l.TargetBranch, NullStr(l.HeadSHA),
			NullStr(l.PipelineStatus), NullStr(l.PipelineURL), NullStr(l.CheckStatus), JSON(l.Checks), NullStr(l.ExternalKey))
		return false, err
	}
	if !errors.Is(err, pgxNoRows) {
		return false, err
	}
	err = s.Pool.QueryRow(ctx, `INSERT INTO git_issue_link(issue_id,provider,repo,number,url,state,title,
		kind,draft,source_branch,target_branch,head_sha,pipeline_status,pipeline_url,check_status,checks,external_key,updated_at,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,now(),now())
		RETURNING id,created_at,updated_at`,
		l.IssueID, l.Provider, l.Repository, NullInt(l.Number), ptrVal(l.URL), l.State, l.Title,
		l.Kind, l.Draft, NullStr(l.SourceBranch), l.TargetBranch, NullStr(l.HeadSHA),
		NullStr(l.PipelineStatus), NullStr(l.PipelineURL), NullStr(l.CheckStatus), JSON(l.Checks), NullStr(l.ExternalKey)).
		Scan(&l.ID, &l.CreatedAt, &l.UpdatedAt)
	return true, err
}

func (s *Store) DeleteGitDevLink(ctx context.Context, issueID, id int) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM git_issue_link WHERE id=$1 AND issue_id=$2`, id, issueID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) DeleteGitBranchLinks(ctx context.Context, issueIDs []int, provider, repo, branch string) error {
	q := `DELETE FROM git_issue_link WHERE kind='branch' AND provider=$1 AND repo=$2 AND source_branch=$3`
	args := []any{provider, repo, branch}
	if len(issueIDs) > 0 {
		args = append(args, issueIDs)
		q += ` AND issue_id = ANY($4)`
	}
	_, err := s.Pool.Exec(ctx, q, args...)
	return err
}

func (s *Store) UpdateGitLinkState(ctx context.Context, issueID int, provider, repo string, number int, state, title string, draft bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE git_issue_link SET state=$5, title=CASE WHEN $6<>'' THEN $6 ELSE title END,
		draft=$7, updated_at=now() WHERE issue_id=$1 AND provider=$2 AND repo=$3 AND number=$4 AND kind='pull_request'`,
		issueID, provider, repo, number, state, title, draft)
	return err
}

// ---------------- git user accounts ----------------

func (s *Store) GitAccountsFull(ctx context.Context, userID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, provider, COALESCE(NULLIF(base_url,''),'https://github.com'),
		COALESCE(NULLIF(account_login,''),username), created_at FROM user_git_account WHERE user_id=$1 ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var provider, baseURL, login string
		var created time.Time
		if err := rows.Scan(&id, &provider, &baseURL, &login, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": int(id), "provider": provider, "baseUrl": baseURL,
			"accountLogin": login, "createdAt": created})
	}
	return out, rows.Err()
}

func (s *Store) SaveGitAccountFull(ctx context.Context, userID, provider, baseURL, accountID, login, name, token string) (int, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `INSERT INTO user_git_account(user_id,provider,username,access_token,base_url,account_login,account_name,account_id,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,now())
		ON CONFLICT (user_id) DO UPDATE SET provider=EXCLUDED.provider, username=EXCLUDED.username,
		access_token=EXCLUDED.access_token, base_url=EXCLUDED.base_url, account_login=EXCLUDED.account_login,
		account_name=EXCLUDED.account_name, account_id=EXCLUDED.account_id, updated_at=now()
		RETURNING id`, userID, provider, login, token, baseURL, login, name, accountID).Scan(&id)
	return int(id), err
}

func (s *Store) GitAccountByID(ctx context.Context, userID string, id int) (map[string]any, error) {
	var provider, baseURL, login, token string
	var name, accountID *string
	err := s.Pool.QueryRow(ctx, `SELECT provider, COALESCE(NULLIF(base_url,''),'https://github.com'),
		COALESCE(NULLIF(account_login,''),username), access_token, account_name, account_id
		FROM user_git_account WHERE user_id=$1 AND id=$2`, userID, id).
		Scan(&provider, &baseURL, &login, &token, &name, &accountID)
	if errors.Is(err, pgxNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "provider": provider, "baseUrl": baseURL, "accountLogin": login,
		"token": token, "accountName": name, "accountId": accountID}, nil
}

func (s *Store) DeleteGitAccountByID(ctx context.Context, userID string, id int) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM user_git_account WHERE user_id=$1 AND id=$2`, userID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- imports ----------------

// ImportJobCounts returns discovered/created counts by entity type.
func (s *Store) ImportJobCounts(ctx context.Context, jobID int) (map[string]map[string]int, error) {
	out := map[string]map[string]int{}
	for _, t := range []string{"issue", "comment", "label", "state", "cycle", "attachment", "checklist", "custom_field", "issue_type", "initiative", "worklog"} {
		out[t] = map[string]int{"discovered": 0, "created": 0}
	}
	rows, err := s.Pool.Query(ctx, `SELECT source_entity_type, count(*), count(local_id) FROM import_record
		WHERE import_job_id=$1 GROUP BY source_entity_type`, jobID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var typ string
		var discovered, created int
		if err := rows.Scan(&typ, &discovered, &created); err != nil {
			return out, err
		}
		out[typ] = map[string]int{"discovered": discovered, "created": created}
	}
	return out, rows.Err()
}

func (s *Store) ImportJobLogSummary(ctx context.Context, jobID int) (map[string]int, error) {
	var lines, warnings, errorsN int
	err := s.Pool.QueryRow(ctx, `SELECT count(*), COALESCE(sum(CASE WHEN level='warn' THEN 1 ELSE 0 END),0),
		COALESCE(sum(CASE WHEN level='error' THEN 1 ELSE 0 END),0) FROM import_job_log WHERE import_job_id=$1`, jobID).
		Scan(&lines, &warnings, &errorsN)
	return map[string]int{"lines": lines, "warnings": warnings, "errors": errorsN}, err
}

func (s *Store) AppendImportLog(ctx context.Context, jobID int, level, message string, count int) error {
	if count <= 0 {
		count = 1
	}
	key := ImportLogLineKey(level, message)
	_, err := s.Pool.Exec(ctx, `INSERT INTO import_job_log(import_job_id,level,message,line_key,count,created_at,last_at)
		VALUES($1,$2,$3,$4,$5,now(),now())
		ON CONFLICT (import_job_id,line_key) DO UPDATE SET count=import_job_log.count+EXCLUDED.count, last_at=now()`,
		jobID, level, message, key, count)
	return err
}

func ImportLogLineKey(level, message string) string {
	return level + ":" + sha1Hex(level+"\x00"+message)
}

func (s *Store) ImportJobLogLines(ctx context.Context, jobID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, level, message, count, created_at, last_at FROM import_job_log
		WHERE import_job_id=$1 ORDER BY id`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var count int
		var level, message string
		var created, last time.Time
		if err := rows.Scan(&id, &level, &message, &count, &created, &last); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": int(id), "level": level, "message": message,
			"count": count, "createdAt": created, "lastAt": last})
	}
	return out, rows.Err()
}

type ImportJobFull struct {
	ID                int
	ProjectID         int
	Source            string
	SourceProjectName *string
	SourceProjectURL  *string
	Phase             string
	Status            string
	Config            map[string]any
	LastError         *string
	NextAttemptAt     time.Time
	Attempts          int
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func (s *Store) GetImportJobFull(ctx context.Context, id int) (*ImportJobFull, error) {
	var j ImportJobFull
	var cfg []byte
	err := s.Pool.QueryRow(ctx, `SELECT id, project_id, source, source_project_name, source_project_url,
		COALESCE(phase,'discover'), COALESCE(status,'pending'), COALESCE(config,'{}'::jsonb), last_error,
		COALESCE(next_attempt_at, now()), attempts, created_at, COALESCE(updated_at,created_at)
		FROM import_job WHERE id=$1`, id).
		Scan(&j.ID, &j.ProjectID, &j.Source, &j.SourceProjectName, &j.SourceProjectURL, &j.Phase, &j.Status,
			&cfg, &j.LastError, &j.NextAttemptAt, &j.Attempts, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, pgxNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	j.Config = map[string]any{}
	_ = DecodeJSON(cfg, &j.Config)
	return &j, nil
}

func (s *Store) InsertImportJob(ctx context.Context, projectID int, actorUserID, source string, config any, credentialCiphertext string) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO import_job(project_id,created_by_user_id,source,config,phase,status,credential_ciphertext,created_at,updated_at)
		VALUES($1,$2,$3,$4,'discover','pending',NULLIF($5,''),now(),now()) RETURNING id`,
		projectID, actorUserID, source, JSON(config), credentialCiphertext).Scan(&id)
	return id, err
}

func (s *Store) ListImportJobsFull(ctx context.Context, projectID int) ([]ImportJobFull, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id FROM import_job WHERE project_id=$1 ORDER BY id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []ImportJobFull{}
	for _, id := range ids {
		j, err := s.GetImportJobFull(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *j)
	}
	return out, nil
}

func (s *Store) ImportJobProjectID(ctx context.Context, id int) (int, error) {
	var pid int
	err := s.Pool.QueryRow(ctx, `SELECT project_id FROM import_job WHERE id=$1`, id).Scan(&pid)
	if errors.Is(err, pgxNoRows) {
		return 0, ErrNotFound
	}
	return pid, err
}

func (s *Store) UpdateImportJobState(ctx context.Context, id int, status, phase, lastError string, clearCredential bool, resetAttempts bool) error {
	if phase != "" {
		_, err := s.Pool.Exec(ctx, `UPDATE import_job SET status=$2, phase=$3,
			last_error=CASE WHEN $4='' THEN NULL ELSE $4 END,
			attempts=CASE WHEN $5 THEN 0 ELSE attempts END,
			credential_ciphertext=CASE WHEN $6 THEN NULL ELSE credential_ciphertext END,
			updated_at=now() WHERE id=$1`, id, status, phase, lastError, resetAttempts, clearCredential)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET status=$2,
		last_error=CASE WHEN $3='' THEN NULL ELSE $3 END,
		attempts=CASE WHEN $4 THEN 0 ELSE attempts END,
		credential_ciphertext=CASE WHEN $5 THEN NULL ELSE credential_ciphertext END,
		updated_at=now() WHERE id=$1`, id, status, lastError, resetAttempts, clearCredential)
	return err
}

func (s *Store) ImportJobNextAttempt(ctx context.Context, id int) (time.Time, *string, error) {
	var next time.Time
	var lastErr *string
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(next_attempt_at, now()), last_error FROM import_job WHERE id=$1`, id).
		Scan(&next, &lastErr)
	return next, lastErr, err
}

func (s *Store) ImportRecordUpsert(ctx context.Context, jobID int, sourceType, sourceID string, localID *int, localType string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO import_record(import_job_id,source_entity_type,source_id,local_entity_type,local_id)
		VALUES($1,$2,$3,NULLIF($4,''),$5)
		ON CONFLICT (import_job_id,source_entity_type,source_id) DO UPDATE SET
		local_entity_type=EXCLUDED.local_entity_type, local_id=EXCLUDED.local_id`, jobID, sourceType, sourceID, localType, NullInt(localID))
	return err
}

func (s *Store) ImportRecordLocalID(ctx context.Context, jobID int, sourceType, sourceID string) (*int, error) {
	var id *int
	err := s.Pool.QueryRow(ctx, `SELECT local_id FROM import_record WHERE import_job_id=$1 AND source_entity_type=$2 AND source_id=$3`,
		jobID, sourceType, sourceID).Scan(&id)
	if errors.Is(err, pgxNoRows) {
		return nil, ErrNotFound
	}
	return id, err
}

// ---------------- CSV issue imports ----------------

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
	err := s.Pool.QueryRow(ctx, `INSERT INTO issue_import(project_id,attachment_id,status,column_mapping,created_at,updated_at)
		VALUES($1,$2,'mapped',$3,now(),now()) RETURNING public_id`,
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
		a.content_type,a.size_bytes,i.status,COALESCE(i.column_mapping,'{}'),i.last_error,i.created_at,i.updated_at
		FROM issue_import i JOIN chat_attachment a ON a.id=i.attachment_id
		WHERE i.public_id=$1`, publicID).
		Scan(&r.ID, &r.ProjectID, &r.AttachmentID, &r.StorageKey, &r.Filename, &r.ContentType,
			&r.SizeBytes, &r.Status, &raw, &r.ErrorText, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgxNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.Mapping = map[string]any{}
	if len(raw) > 0 {
		_ = DecodeJSON(raw, &r.Mapping)
	}
	return &r, nil
}

// ClaimIssueImport atomically moves a mapped draft to confirmed. It returns false
// when the draft was not in the mapped state.
func (s *Store) ClaimIssueImport(ctx context.Context, publicID string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE issue_import SET status='confirmed',updated_at=now()
		WHERE public_id=$1 AND status='mapped'`, publicID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// SetIssueImportStatus updates a draft's status and optional error text.
func (s *Store) SetIssueImportStatus(ctx context.Context, publicID, status string, errorText *string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE issue_import SET status=$2,
		last_error=COALESCE($3,last_error),updated_at=now() WHERE public_id=$1`,
		publicID, status, NullStr(errorText))
	return err
}

// ensure json/errors imports are used even as the file evolves
var _ = errors.Is
