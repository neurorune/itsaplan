package store

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func strconvHex(s string) string { return s }

// ---------------- agent skill / tool links ----------------

// SetAgentSkills replaces the skill links of an agent. Skills outside the team
// are ignored.
func (s *Store) SetAgentSkills(ctx context.Context, agentID, teamID int, skillIDs []int) ([]int, error) {
	valid := []int{}
	seen := map[int]bool{}
	err := s.Tx(ctx, func(tx dbTx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM agent_skill_link WHERE agent_id=$1`, agentID); err != nil {
			return err
		}
		for _, id := range skillIDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			var owner int
			if err := tx.QueryRow(ctx, `SELECT team_id FROM agent_skill WHERE id=$1`, id).Scan(&owner); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				return err
			}
			if owner != teamID {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO agent_skill_link(agent_id,skill_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, agentID, id); err != nil {
				return err
			}
			valid = append(valid, id)
		}
		return nil
	})
	return valid, err
}

// AgentSkillIDs lists linked skill ids for an agent.
func (s *Store) AgentSkillIDs(ctx context.Context, agentID int) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT skill_id FROM agent_skill_link WHERE agent_id=$1 ORDER BY skill_id`, agentID)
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

// AgentSkillsLinked lists the full skill rows linked to an agent.
func (s *Store) AgentSkillsLinked(ctx context.Context, agentID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT s.id,s.team_id,s.name,s.description,s.source,s.source_url,s.files,s.created_at
		FROM agent_skill_link l JOIN agent_skill s ON s.id=l.skill_id WHERE l.agent_id=$1 ORDER BY s.name`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, teamID int
		var name, desc, source string
		var url *string
		var files []byte
		var created time.Time
		if err := rows.Scan(&id, &teamID, &name, &desc, &source, &url, &files, &created); err != nil {
			return nil, err
		}
		var f any
		_ = DecodeJSON(files, &f)
		out = append(out, map[string]any{"id": id, "teamId": teamID, "name": name, "description": desc,
			"source": source, "sourceUrl": url, "files": f, "createdAt": created})
	}
	return out, rows.Err()
}

// SetAgentTools replaces configured tool links of an agent, validating team.
func (s *Store) SetAgentTools(ctx context.Context, agentID, teamID int, toolIDs []int) ([]int, error) {
	valid := []int{}
	seen := map[int]bool{}
	err := s.Tx(ctx, func(tx dbTx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM agent_tool_link WHERE agent_id=$1`, agentID); err != nil {
			return err
		}
		for _, id := range toolIDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			var owner int
			if err := tx.QueryRow(ctx, `SELECT team_id FROM agent_tool WHERE id=$1`, id).Scan(&owner); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				return err
			}
			if owner != teamID {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO agent_tool_link(agent_id,agent_tool_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, agentID, id); err != nil {
				return err
			}
			valid = append(valid, id)
		}
		return nil
	})
	return valid, err
}

// AgentToolIDs lists linked tool ids for an agent.
func (s *Store) AgentToolIDs(ctx context.Context, agentID int) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT agent_tool_id FROM agent_tool_link WHERE agent_id=$1 ORDER BY agent_tool_id`, agentID)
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

// AgentToolsLinked lists tool rows linked to an agent.
func (s *Store) AgentToolsLinked(ctx context.Context, agentID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT t.id,t.tool_key,t.credential_id,t.config,t.created_at
		FROM agent_tool_link l JOIN agent_tool t ON t.id=l.agent_tool_id WHERE l.agent_id=$1 ORDER BY t.tool_key`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var key string
		var credID *int
		var cfg []byte
		var created time.Time
		if err := rows.Scan(&id, &key, &credID, &cfg, &created); err != nil {
			return nil, err
		}
		var c any
		_ = DecodeJSON(cfg, &c)
		out = append(out, map[string]any{"id": id, "toolKey": key, "credentialId": credID, "config": c, "createdAt": created})
	}
	return out, rows.Err()
}

// SetAgentModelCredential stores the LLM credential used by an internal agent.
func (s *Store) SetAgentModelCredential(ctx context.Context, agentID int, credentialID *int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE ai_agent SET model_credential_id=$2 WHERE id=$1`, agentID, NullInt(credentialID))
	return err
}

// ---------------- chat events / runner feed ----------------

// ChatMessageLive is the runner-side view of a chat answer.
type ChatMessageLive struct {
	ID        int         `json:"id"`
	ThreadID  string      `json:"threadId"`
	AgentID   int         `json:"agentId"`
	UserID    string      `json:"userId"`
	Role      string      `json:"role"`
	Content   string      `json:"content"`
	Status    string      `json:"status"`
	Attempts  int         `json:"attempts"`
	LastError *string     `json:"lastError,omitempty"`
	Thread    *ChatThread `json:"-"`
	StartedAt *time.Time
	Finished  *time.Time
	CreatedAt time.Time
}

// NormalizedChatStatus maps legacy status names to upstream ones.
func NormalizedChatStatus(status string) string {
	switch status {
	case "", "queued", "pending":
		return "pending"
	case "sent", "success":
		return "success"
	case "canceled":
		return "canceled"
	case "failed":
		return "failed"
	case "streaming":
		return "streaming"
	default:
		return status
	}
}

// ChatMessageByID loads an answer with its owning thread's user.
func (s *Store) ChatMessageByID(ctx context.Context, id int) (*ChatMessageLive, error) {
	var m ChatMessageLive
	err := s.Pool.QueryRow(ctx, `SELECT m.id,m.thread_id,m.agent_id,t.user_id,m.role,m.content,m.status,m.attempts,
		m.last_error,m.started_at,m.finished_at,m.created_at
		FROM agent_chat_message m JOIN agent_chat_thread t ON t.id=m.thread_id WHERE m.id=$1`, id).
		Scan(&m.ID, &m.ThreadID, &m.AgentID, &m.UserID, &m.Role, &m.Content, &m.Status, &m.Attempts,
			&m.LastError, &m.StartedAt, &m.Finished, &m.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// AppendAgentChatEvents stores runner-reported events for a message.
func (s *Store) AppendAgentChatEvents(ctx context.Context, messageID int, events []any, sessionID string) error {
	return s.Tx(ctx, func(tx dbTx) error {
		for _, ev := range events {
			if _, err := tx.Exec(ctx, `INSERT INTO agent_chat_event(message_id,payload) VALUES($1,$2)`,
				messageID, JSON(ev)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE agent_chat_message SET status='streaming',
			lease_expires_at=datetime('now','+5 minutes') WHERE id=$1 AND status IN ('queued','pending','streaming')`, messageID); err != nil {
			return err
		}
		if strings.TrimSpace(sessionID) != "" {
			if _, err := tx.Exec(ctx, `UPDATE agent_chat_thread SET cli_session_id=$2, updated_at=CURRENT_TIMESTAMP
				WHERE id=(SELECT thread_id FROM agent_chat_message WHERE id=$1)`, messageID, sessionID); err != nil {
				return err
			}
		}
		return nil
	})
}

// ChatEventsPage returns events after the cursor and status details.
func (s *Store) ChatEventsPage(ctx context.Context, messageID int, after int64, limit int) ([]map[string]any, error) {
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,payload,created_at FROM agent_chat_event
		WHERE message_id=$1 AND id>$2 ORDER BY id LIMIT $3`, messageID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var payload []byte
		var created time.Time
		if err := rows.Scan(&id, &payload, &created); err != nil {
			return nil, err
		}
		var ev any
		_ = DecodeJSON(payload, &ev)
		out = append(out, map[string]any{"id": id, "event": ev, "createdAt": created})
	}
	return out, rows.Err()
}

// AllChatEvents returns every raw event for transcript reconstruction.
func (s *Store) AllChatEvents(ctx context.Context, messageID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,payload FROM agent_chat_event WHERE message_id=$1 ORDER BY id`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			return nil, err
		}
		var ev map[string]any
		_ = DecodeJSON(payload, &ev)
		out = append(out, map[string]any{"id": id, "payload": ev})
	}
	return out, rows.Err()
}

// ClaimNextChatMessage leases the agent's oldest due answer.
func (s *Store) ClaimNextChatMessage(ctx context.Context, agentID int, lease time.Duration) (*ChatMessageLive, error) {
	if lease <= 0 {
		lease = 5 * time.Minute
	}
	var id int
	err := s.Pool.QueryRow(ctx, `UPDATE agent_chat_message
		SET status='streaming', attempts=attempts+1, claimed_at=CURRENT_TIMESTAMP,
		    lease_expires_at=datetime('now', '+' || $2 || ' seconds'),
		    started_at=COALESCE(started_at,CURRENT_TIMESTAMP)
		WHERE id=(
			SELECT m.id FROM agent_chat_message m
			WHERE m.agent_id=$1 AND m.role='assistant' AND m.status IN ('queued','pending','streaming')
			  AND (m.lease_expires_at IS NULL OR m.lease_expires_at<CURRENT_TIMESTAMP)
			  AND m.next_attempt_at<=CURRENT_TIMESTAMP AND m.attempts<5
			  AND m.id=(SELECT min(m2.id) FROM agent_chat_message m2 WHERE m2.thread_id=m.thread_id
			             AND m2.role='assistant' AND m2.status IN ('queued','pending','streaming'))
			ORDER BY m.id LIMIT 1
		) RETURNING id`, agentID, int(lease.Seconds())).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.ChatMessageByID(ctx, id)
}

// HeartbeatChatMessage extends the lease and returns whether it was canceled.
func (s *Store) HeartbeatChatMessage(ctx context.Context, agentID, messageID int) (bool, error) {
	m, err := s.ChatMessageByID(ctx, messageID)
	if err != nil || m.AgentID != agentID {
		return false, ErrNotFound
	}
	canceled := NormalizedChatStatus(m.Status) == "canceled"
	if !canceled {
		_, err = s.Pool.Exec(ctx, `UPDATE agent_chat_message SET lease_expires_at=datetime('now','+5 minutes')
			WHERE id=$1 AND status IN ('queued','pending','streaming')`, messageID)
	}
	return canceled, err
}

// FinishChatMessageRunner records the final result of a chat answer.
func (s *Store) FinishChatMessageRunner(ctx context.Context, agentID, messageID int, status, content string, inputTokens, outputTokens *int) error {
	m, err := s.ChatMessageByID(ctx, messageID)
	if err != nil || m.AgentID != agentID {
		return ErrNotFound
	}
	st := NormalizedChatStatus(status)
	if st == "" || st == "pending" || st == "streaming" {
		st = "success"
	}
	_, err = s.Pool.Exec(ctx, `UPDATE agent_chat_message SET status=$2,
		content=CASE WHEN $3<>'' THEN $3 ELSE content END,
		input_tokens=COALESCE($4,input_tokens), output_tokens=COALESCE($5,output_tokens),
		finished_at=CURRENT_TIMESTAMP, lease_expires_at=NULL WHERE id=$1`,
		messageID, st, content, inputTokens, outputTokens)
	return err
}

// CancelChatMessage marks an answer canceled if the user owns the thread.
func (s *Store) CancelChatMessage(ctx context.Context, agentID, messageID int, userID string) (bool, error) {
	m, err := s.ChatMessageByID(ctx, messageID)
	if err != nil || m.AgentID != agentID || m.UserID != userID {
		return false, ErrNotFound
	}
	_, err = s.Pool.Exec(ctx, `UPDATE agent_chat_message SET status='canceled', finished_at=CURRENT_TIMESTAMP,
		lease_expires_at=NULL WHERE id=$1 AND status IN ('queued','pending','streaming','sent','success')`, messageID)
	if err != nil {
		return false, err
	}
	_, _ = s.Pool.Exec(ctx, `UPDATE agent_run SET status='canceled', finished_at=CURRENT_TIMESTAMP
		WHERE thread_id=$1 AND status IN ('queued','running')`, m.ThreadID)
	return true, nil
}

// UpdateChatMessageUsage stores context tokens for a thread.
func (s *Store) UpdateChatThreadContext(ctx context.Context, threadID string, tokens *int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_chat_thread SET context_tokens=$2, updated_at=CURRENT_TIMESTAMP WHERE id=$1`, threadID, NullInt(tokens))
	return err
}

// ChatMessageTokens returns input/output tokens for a message.
func (s *Store) ChatMessageTokens(ctx context.Context, id int) (*int, *int, error) {
	var in, out *int
	err := s.Pool.QueryRow(ctx, `SELECT input_tokens,output_tokens FROM agent_chat_message WHERE id=$1`, id).Scan(&in, &out)
	return in, out, err
}

// ---------------- push subscriptions ----------------

type PushSubscriptionRow struct {
	ID        int       `json:"id"`
	Endpoint  string    `json:"endpoint"`
	CreatedAt time.Time `json:"createdAt"`
}

// ListPushSubscriptions lists a user's browser subscriptions newest first.
func (s *Store) ListPushSubscriptions(ctx context.Context, userID string) ([]PushSubscriptionRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,endpoint,created_at FROM push_subscription WHERE user_id=$1
		ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PushSubscriptionRow{}
	for rows.Next() {
		var p PushSubscriptionRow
		if err := rows.Scan(&p.ID, &p.Endpoint, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

const maxPushSubscriptions = 10

// SavePushSubscription upserts a browser subscription for a user, keeping at
// most ten per user by dropping the oldest. Returns ErrNotFound when another
// user owns the endpoint.
func (s *Store) SavePushSubscription(ctx context.Context, userID, endpoint, p256dh, auth, vapidKey string) (*PushSubscriptionRow, error) {
	var out PushSubscriptionRow
	err := s.Tx(ctx, func(tx dbTx) error {
		var owner string
		err := tx.QueryRow(ctx, `SELECT user_id FROM push_subscription WHERE endpoint=$1`, endpoint).Scan(&owner)
		if err == nil && owner != userID {
			return errors.New("push subscription belongs to another account")
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO push_subscription(user_id,endpoint,p256dh,auth,vapid_public_key)
			VALUES($1,$2,$3,$4,$5)
			ON CONFLICT(endpoint) DO UPDATE SET p256dh=EXCLUDED.p256dh,auth=EXCLUDED.auth,vapid_public_key=EXCLUDED.vapid_public_key
			RETURNING id,endpoint,created_at`, userID, endpoint, p256dh, auth, vapidKey).
			Scan(&out.ID, &out.Endpoint, &out.CreatedAt); err != nil {
			return err
		}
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

// DeletePushSubscription removes a user's subscription by endpoint.
func (s *Store) DeletePushSubscription(ctx context.Context, userID, endpoint string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM push_subscription WHERE user_id=$1 AND endpoint=$2`, userID, endpoint)
	return err
}

// PushSubscriptionKeys returns encryption keys for a user (used by delivery).
func (s *Store) PushSubscriptionKeys(ctx context.Context, userID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,endpoint,p256dh,auth,vapid_public_key FROM push_subscription WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var endpoint, p256dh, auth, vapid string
		if err := rows.Scan(&id, &endpoint, &p256dh, &auth, &vapid); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "endpoint": endpoint, "p256dh": p256dh, "auth": auth, "vapidPublicKey": vapid})
	}
	return out, rows.Err()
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

// GetSlackSetting returns a workspace's Slack configuration.
func (s *Store) GetSlackSetting(ctx context.Context, workspaceID int) (*SlackSetting, error) {
	st := &SlackSetting{WorkspaceID: workspaceID}
	err := s.Pool.QueryRow(ctx, `SELECT enabled,own,bot_token,client_id,client_secret,slack_team_id,slack_team_name
		FROM workspace_slack_setting WHERE workspace_id=$1`, workspaceID).
		Scan(&st.Enabled, &st.Own, &st.BotToken, &st.ClientID, &st.ClientSecret, &st.SlackTeamID, &st.SlackTeamName)
	if errors.Is(err, sql.ErrNoRows) {
		return st, nil
	}
	return st, err
}

// SaveSlackSetting upserts a workspace's Slack configuration.
func (s *Store) SaveSlackSetting(ctx context.Context, st *SlackSetting) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO workspace_slack_setting(workspace_id,enabled,own,bot_token,client_id,client_secret,slack_team_id,slack_team_name,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,CURRENT_TIMESTAMP)
		ON CONFLICT(workspace_id) DO UPDATE SET enabled=$2,own=$3,bot_token=$4,client_id=$5,client_secret=$6,
		slack_team_id=$7,slack_team_name=$8,updated_at=CURRENT_TIMESTAMP`,
		st.WorkspaceID, st.Enabled, st.Own, st.BotToken, st.ClientID, st.ClientSecret, st.SlackTeamID, st.SlackTeamName)
	return err
}

// ListSlackAccounts lists the Slack workspaces the user can connect or has linked.
func (s *Store) ListSlackAccounts(ctx context.Context, userID string) ([]SlackAccountRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT w.slack_team_id,w.slack_team_name,a.name,a.linked_at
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
	// Include accounts the user has already linked even if no project currently maps them.
	lrows, err := s.Pool.Query(ctx, `SELECT slack_team_id,slack_user_id,name,linked_at FROM user_slack_account WHERE user_id=$1`, userID)
	if err == nil {
		for lrows.Next() {
			var teamID, slackUserID string
			var name *string
			var linkedAt *time.Time
			if err := lrows.Scan(&teamID, &slackUserID, &name, &linkedAt); err == nil && !seen[teamID] {
				_ = slackUserID
				out = append(out, SlackAccountRow{SlackTeamID: teamID, Available: false, Name: name, LinkedAt: linkedAt})
			}
		}
		lrows.Close()
	}
	return out, nil
}

// CreateSlackLinkRequest stores an OAuth state for linking.
func (s *Store) CreateSlackLinkRequest(ctx context.Context, state, userID, slackTeamID string, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO slack_link_request(state,user_id,slack_team_id,expires_at) VALUES($1,$2,$3,$4)`,
		state, userID, slackTeamID, expires)
	return err
}

// ConsumeSlackLinkRequest redeems a state once.
func (s *Store) ConsumeSlackLinkRequest(ctx context.Context, state, userID string) (string, error) {
	var slackTeamID string
	err := s.Pool.QueryRow(ctx, `SELECT slack_team_id FROM slack_link_request WHERE state=$1 AND user_id=$2 AND expires_at>CURRENT_TIMESTAMP`,
		state, userID).Scan(&slackTeamID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	_, _ = s.Pool.Exec(ctx, `DELETE FROM slack_link_request WHERE state=$1`, state)
	return slackTeamID, nil
}

// SaveSlackAccount links a user to a Slack workspace.
func (s *Store) SaveSlackAccount(ctx context.Context, slackTeamID, userID, slackUserID, name string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO user_slack_account(slack_team_id,user_id,slack_user_id,name,linked_at)
		VALUES($1,$2,$3,$4,CURRENT_TIMESTAMP)
		ON CONFLICT(slack_team_id,user_id) DO UPDATE SET slack_user_id=$3,name=$4,linked_at=CURRENT_TIMESTAMP`,
		slackTeamID, userID, slackUserID, name)
	return err
}

// DeleteSlackAccount unlinks a Slack workspace from a user.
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
	if errors.Is(err, sql.ErrNoRows) {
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

// GetDiscordSetting returns a workspace's Discord configuration.
func (s *Store) GetDiscordSetting(ctx context.Context, workspaceID int) (*DiscordSetting, error) {
	st := &DiscordSetting{WorkspaceID: workspaceID}
	err := s.Pool.QueryRow(ctx, `SELECT enabled,own,bot_token,client_secret,application_id,application_name
		FROM workspace_discord_setting WHERE workspace_id=$1`, workspaceID).
		Scan(&st.Enabled, &st.Own, &st.BotToken, &st.ClientSecret, &st.ApplicationID, &st.ApplicationName)
	if errors.Is(err, sql.ErrNoRows) {
		return st, nil
	}
	return st, err
}

// SaveDiscordSetting upserts a workspace's Discord configuration.
func (s *Store) SaveDiscordSetting(ctx context.Context, st *DiscordSetting) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO workspace_discord_setting(workspace_id,enabled,own,bot_token,client_secret,application_id,application_name,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,CURRENT_TIMESTAMP)
		ON CONFLICT(workspace_id) DO UPDATE SET enabled=$2,own=$3,bot_token=$4,client_secret=$5,
		application_id=$6,application_name=$7,updated_at=CURRENT_TIMESTAMP`,
		st.WorkspaceID, st.Enabled, st.Own, st.BotToken, st.ClientSecret, st.ApplicationID, st.ApplicationName)
	return err
}

// DiscordAccountFor returns a user's connected Discord account.
func (s *Store) DiscordAccountFor(ctx context.Context, userID string) (*DiscordAccountRow, error) {
	var a DiscordAccountRow
	err := s.Pool.QueryRow(ctx, `SELECT discord_id,username,name,linked_at FROM user_discord_account WHERE user_id=$1`, userID).
		Scan(&a.DiscordID, &a.Username, &a.Name, &a.LinkedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// CreateDiscordLinkRequest stores an OAuth state for linking Discord.
func (s *Store) CreateDiscordLinkRequest(ctx context.Context, state, userID string, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO discord_link_request(state,user_id,expires_at) VALUES($1,$2,$3)`, state, userID, expires)
	return err
}

// ConsumeDiscordLinkRequest redeems a state once.
func (s *Store) ConsumeDiscordLinkRequest(ctx context.Context, state, userID string) error {
	var id string
	err := s.Pool.QueryRow(ctx, `SELECT user_id FROM discord_link_request WHERE state=$1 AND user_id=$2 AND expires_at>CURRENT_TIMESTAMP`,
		state, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	_, _ = s.Pool.Exec(ctx, `DELETE FROM discord_link_request WHERE state=$1`, state)
	return nil
}

// SaveDiscordAccount stores a linked Discord account.
func (s *Store) SaveDiscordAccount(ctx context.Context, userID, discordID, username, name string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO user_discord_account(user_id,discord_id,username,name,linked_at)
		VALUES($1,$2,$3,$4,CURRENT_TIMESTAMP)
		ON CONFLICT(user_id) DO UPDATE SET discord_id=$2,username=$3,name=$4,linked_at=CURRENT_TIMESTAMP`,
		userID, discordID, username, name)
	return err
}

// DeleteDiscordAccount removes a user's Discord link.
func (s *Store) DeleteDiscordAccount(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM user_discord_account WHERE user_id=$1`, userID)
	return err
}

// ---------------- SCIM ----------------

// ScimGroupRow is a provisioned SCIM group.
type ScimGroupRow struct {
	ID          string            `json:"id"`
	WorkspaceID *int              `json:"workspaceId,omitempty"`
	ExternalID  *string           `json:"externalId,omitempty"`
	DisplayName string            `json:"displayName"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
	Members     []ScimGroupMember `json:"members"`
}

// ScimGroupMember is a member reference on a SCIM group.
type ScimGroupMember struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
}

// ScimGroupByID loads a group with its members.
func (s *Store) ScimGroupByID(ctx context.Context, id string) (*ScimGroupRow, error) {
	var g ScimGroupRow
	err := s.Pool.QueryRow(ctx, `SELECT id,workspace_id,external_id,display_name,created_at,updated_at
		FROM scim_group WHERE id=$1`, id).
		Scan(&g.ID, &g.WorkspaceID, &g.ExternalID, &g.DisplayName, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g.Members, _ = s.ScimGroupMembers(ctx, id)
	return &g, nil
}

// ScimGroupMembers lists group members joined to user names.
func (s *Store) ScimGroupMembers(ctx context.Context, groupID string) ([]ScimGroupMember, error) {
	rows, err := s.Pool.Query(ctx, `SELECT m.user_id,u.name FROM scim_group_member m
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

// ListScimGroups lists groups, optionally scoped to a workspace and displayName.
func (s *Store) ListScimGroups(ctx context.Context, workspaceID *int, displayName string, limit, offset int) ([]ScimGroupRow, int, error) {
	if limit <= 0 {
		limit = 100
	}
	q := `SELECT id,workspace_id,external_id,display_name,created_at,updated_at FROM scim_group WHERE 1=1`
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
	countQ := `SELECT count(*) FROM (` + q + `)`
	if err := s.Pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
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

// CreateScimGroup inserts a group and its members.
func (s *Store) CreateScimGroup(ctx context.Context, g *ScimGroupRow) error {
	return s.Tx(ctx, func(tx dbTx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO scim_group(id,workspace_id,external_id,display_name,created_at,updated_at)
			VALUES($1,$2,$3,$4,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) RETURNING created_at,updated_at`,
			g.ID, NullInt(g.WorkspaceID), g.ExternalID, g.DisplayName).Scan(&g.CreatedAt, &g.UpdatedAt); err != nil {
			return err
		}
		return s.replaceScimMembersTx(ctx, tx, g.ID, g.Members)
	})
}

func (s *Store) replaceScimMembersTx(ctx context.Context, tx dbTx, groupID string, members []ScimGroupMember) error {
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

// UpdateScimGroup replaces display name, external id and members.
func (s *Store) UpdateScimGroup(ctx context.Context, g *ScimGroupRow) error {
	return s.Tx(ctx, func(tx dbTx) error {
		tag, err := tx.Exec(ctx, `UPDATE scim_group SET display_name=$2, external_id=$3, updated_at=CURRENT_TIMESTAMP WHERE id=$1`,
			g.ID, g.DisplayName, g.ExternalID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return s.replaceScimMembersTx(ctx, tx, g.ID, g.Members)
	})
}

// DeleteScimGroup removes a group.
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

// ScimGroupMapping reads a group's project mappings.
func (s *Store) ScimGroupMapping(ctx context.Context, groupID string) (map[string]any, error) {
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT mapping FROM scim_group_mapping WHERE group_id=$1`, groupID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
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

// SetScimGroupMapping saves a group's project mappings.
func (s *Store) SetScimGroupMapping(ctx context.Context, groupID string, mapping any) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO scim_group_mapping(group_id,mapping,updated_at) VALUES($1,$2,CURRENT_TIMESTAMP)
		ON CONFLICT(group_id) DO UPDATE SET mapping=$2,updated_at=CURRENT_TIMESTAMP`, groupID, JSON(mapping))
	return err
}

// UpdateScimUserAccount updates account fieldsSCIM can manage.
func (s *Store) UpdateScimUserAccount(ctx context.Context, id, email, name string, active bool, externalID *string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE "user" SET email=CASE WHEN $2<>'' THEN $2 ELSE email END,
		name=CASE WHEN $3<>'' THEN $3 ELSE name END, active=$4,
		external_id=COALESCE($5,external_id), updated_at=CURRENT_TIMESTAMP WHERE id=$1`,
		id, email, name, active, NullStr(externalID))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetUserExternalID stores a SCIM external id for an account.
func (s *Store) SetUserExternalID(ctx context.Context, id, externalID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE "user" SET external_id=$2, updated_at=CURRENT_TIMESTAMP WHERE id=$1`, id, externalID)
	return err
}

// ---------------- Git provider connections / repositories ----------------

// GitConnectionRow is a workspace git provider connection with account details.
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

// GitConnectionByID loads a workspace connection.
func (s *Store) GitConnectionByID(ctx context.Context, id int) (*GitConnectionRow, error) {
	var g GitConnectionRow
	var baseURL *string
	err := s.Pool.QueryRow(ctx, `SELECT id,workspace_id,provider,base_url,
		COALESCE(account_login,''),account_name,account_id,created_at,COALESCE(updated_at,created_at)
		FROM git_provider_connection WHERE id=$1`, id).
		Scan(&g.ID, &g.WorkspaceID, &g.Provider, &baseURL, &g.AccountLogin, &g.AccountName, &g.AccountID, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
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

// GitConnectionToken reads a connection's token.
func (s *Store) GitConnectionToken(ctx context.Context, id int) (string, error) {
	var token string
	err := s.Pool.QueryRow(ctx, `SELECT token FROM git_provider_connection WHERE id=$1`, id).Scan(&token)
	return token, err
}

// GitConnectionsForProject lists team connections available to a project plus
// connections referenced by the project's repositories.
func (s *Store) GitConnectionsForProject(ctx context.Context, workspaceID, projectID int) ([]GitConnectionRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT c.id,c.workspace_id,c.provider,c.base_url,
		COALESCE(c.account_login,''),c.account_name,c.account_id,c.created_at,COALESCE(c.updated_at,c.created_at)
		FROM git_provider_connection c
		LEFT JOIN git_repository r ON r.connection_id=c.id AND r.project_id=$2
		WHERE c.workspace_id=$1 AND (r.id IS NOT NULL OR c.id IN (
			SELECT id FROM git_provider_connection WHERE workspace_id=$1))
		ORDER BY c.id`, workspaceID, projectID)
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

// GitRepositoryRow is a connected repository row.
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

// ListGitRepositoryRows returns connected repositories for a project.
func (s *Store) ListGitRepositoryRows(ctx context.Context, projectID int) ([]GitRepositoryRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.id,r.project_id,r.connection_id,r.provider,COALESCE(r.external_id,''),
		CASE WHEN r.full_name<>'' THEN r.full_name ELSE COALESCE(r.owner_name,'')||CASE WHEN r.owner_name<>'' THEN '/' ELSE '' END||COALESCE(r.repo_name,'') END,
		COALESCE(NULLIF(r.web_url,''),NULLIF(r.owner_name||'/'||r.repo_name,''),r.full_name,''),
		COALESCE(c.provider,r.provider),COALESCE(c.base_url,''),COALESCE(r.status,'connected'),r.last_error,
		COALESCE(r.issue_sync,'off'),r.issue_column_id,COALESCE(r.issue_comments,false),COALESCE(r.issue_comments_push,false),
		COALESCE(r.label_mappings,'[]'),r.created_at,COALESCE(r.updated_at,r.created_at)
		FROM git_repository r LEFT JOIN git_provider_connection c ON c.id=r.connection_id
		WHERE r.project_id=$1 ORDER BY r.id`, projectID)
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

// GitRepositoryRowByID loads one repository.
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

// AddGitRepositoryManaged connects a repository with full metadata.
func (s *Store) AddGitRepositoryManaged(ctx context.Context, r *GitRepositoryRow) error {
	parts := strings.SplitN(r.FullName, "/", 2)
	owner, repo := "", r.FullName
	if len(parts) == 2 {
		owner, repo = parts[0], parts[1]
	}
	// Because the partial unique index has a WHERE clause, use a select-then-insert/update.
	var existingID int
	err := s.Pool.QueryRow(ctx, `SELECT id FROM git_repository WHERE project_id=$1 AND lower(full_name)=lower($2)`,
		r.ProjectID, r.FullName).Scan(&existingID)
	if err == nil {
		r.ID = existingID
		_, err = s.Pool.Exec(ctx, `UPDATE git_repository SET connection_id=COALESCE($2,connection_id),provider=$3,
			external_id=NULLIF($4,''),full_name=$5,web_url=$6,owner_name=$7,repo_name=$8,updated_at=CURRENT_TIMESTAMP WHERE id=$1`,
			r.ID, NullInt(r.ConnectionID), r.Provider, r.ExternalID, r.FullName, r.WebURL, owner, repo)
		return err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	err = s.Pool.QueryRow(ctx, `INSERT INTO git_repository(project_id,connection_id,provider,external_id,full_name,
		web_url,owner_name,repo_name,issue_sync,issue_comments,issue_comments_push,created_at,updated_at)
		VALUES($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10,$11,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) RETURNING id,created_at,updated_at`,
		r.ProjectID, NullInt(r.ConnectionID), r.Provider, r.ExternalID, r.FullName, r.WebURL, owner, repo,
		r.IssueSync, r.IssueComments, r.IssueCommentsPush).Scan(&r.ID, &r.CreatedAt, &r.UpdatedAt)
	return err
}

// UpdateGitRepositoryManaged updates a repository's sync settings.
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
		add("label_mappings", *labelMappings)
	}
	sets = append(sets, "updated_at=CURRENT_TIMESTAMP")
	tag, err := s.Pool.Exec(ctx, `UPDATE git_repository SET `+strings.Join(sets, ",")+` WHERE id=$1 AND project_id=$2`, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteGitRepositoryRow removes a repository from a project.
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

// TeamSyncedRepositories lists repositories connected through a team's projects.
func (s *Store) TeamSyncedRepositories(ctx context.Context, teamID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.id,r.full_name,p.id,p.name,r.provider,COALESCE(c.base_url,''),COALESCE(r.web_url,'')
		FROM git_repository r JOIN project p ON p.id=r.project_id
		LEFT JOIN git_provider_connection c ON c.id=r.connection_id
		WHERE p.team_id=$1 ORDER BY r.full_name,p.name`, teamID)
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

// ---------------- Git settings / development links ----------------

// FindProjectByGitWebhookID scans project git settings for a webhook id.
func (s *Store) FindProjectByGitWebhookID(ctx context.Context, webhookID string) (int, map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT project_id,value FROM project_setting WHERE key='git'`)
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

// ClaimGitDelivery records a provider delivery id, returning false on replay.
func (s *Store) ClaimGitDelivery(ctx context.Context, projectID int, deliveryID string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `INSERT INTO git_webhook_delivery(project_id,delivery_id) VALUES($1,$2)
		ON CONFLICT(project_id,delivery_id) DO NOTHING`, projectID, deliveryID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ReleaseGitDelivery removes a claimed delivery after a processing failure.
func (s *Store) ReleaseGitDelivery(ctx context.Context, projectID int, deliveryID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM git_webhook_delivery WHERE project_id=$1 AND delivery_id=$2`, projectID, deliveryID)
	return err
}

// GitDevLink is a normalized pull request or branch linked to an issue.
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

func scanGitDevLinks(rows Rows) ([]GitDevLink, error) {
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

// GitDevLinksForIssue lists normalized development links for an issue.
func (s *Store) GitDevLinksForIssue(ctx context.Context, issueID int) ([]GitDevLink, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+gitDevCols+` FROM git_issue_link WHERE issue_id=$1
		ORDER BY updated_at DESC, id DESC`, issueID)
	if err != nil {
		return nil, err
	}
	return scanGitDevLinks(rows)
}

// UpsertGitDevLink inserts or updates a development link keyed by issue, repo,
// kind and number/external key.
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
	checks := JSON(l.Checks)
	if err == nil {
		l.ID = existingID
		_, err = s.Pool.Exec(ctx, `UPDATE git_issue_link SET title=$2,url=$3,state=$4,draft=$5,source_branch=$6,
			target_branch=$7,head_sha=$8,pipeline_status=$9,pipeline_url=$10,check_status=$11,checks=$12,
			external_key=$13,updated_at=CURRENT_TIMESTAMP WHERE id=$1`,
			l.ID, l.Title, ptrVal(l.URL), l.State, l.Draft, NullStr(l.SourceBranch), l.TargetBranch, NullStr(l.HeadSHA),
			NullStr(l.PipelineStatus), NullStr(l.PipelineURL), NullStr(l.CheckStatus), checks, NullStr(l.ExternalKey))
		return false, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	err = s.Pool.QueryRow(ctx, `INSERT INTO git_issue_link(issue_id,provider,repo,number,url,state,title,
		kind,draft,source_branch,target_branch,head_sha,pipeline_status,pipeline_url,check_status,checks,external_key,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,CURRENT_TIMESTAMP)
		RETURNING id,created_at,updated_at`,
		l.IssueID, l.Provider, l.Repository, NullInt(l.Number), ptrVal(l.URL), l.State, l.Title,
		l.Kind, l.Draft, NullStr(l.SourceBranch), l.TargetBranch, NullStr(l.HeadSHA),
		NullStr(l.PipelineStatus), NullStr(l.PipelineURL), NullStr(l.CheckStatus), checks, NullStr(l.ExternalKey)).
		Scan(&l.ID, &l.CreatedAt, &l.UpdatedAt)
	return true, err
}

func ptrVal(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// DeleteGitDevLink removes a link from an issue.
func (s *Store) DeleteGitDevLink(ctx context.Context, issueID, id int) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM git_issue_link WHERE id=$1 AND issue_id=$2`, id, issueID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// DeleteGitBranchLinks removes branch links for one repository/branch or issue.
func (s *Store) DeleteGitBranchLinks(ctx context.Context, issueIDs []int, provider, repo, branch string) error {
	q := `DELETE FROM git_issue_link WHERE kind='branch' AND provider=$1 AND repo=$2 AND source_branch=$3`
	args := []any{provider, repo, branch}
	if len(issueIDs) > 0 {
		// Add explicit issue filter.
		for _, id := range issueIDs {
			args = append(args, id)
		}
		placeholders := ""
		for i := len(args) - len(issueIDs); i < len(args); i++ {
			if placeholders != "" {
				placeholders += ","
			}
			placeholders += "$" + itoa(i+1)
		}
		q += ` AND issue_id IN (` + placeholders + `)`
	}
	_, err := s.Pool.Exec(ctx, q, args...)
	return err
}

// UpdateGitLinkState updates the state/title/head of an existing PR link.
func (s *Store) UpdateGitLinkState(ctx context.Context, issueID int, provider, repo string, number int, state, title string, draft bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE git_issue_link SET state=$5,title=CASE WHEN $6<>'' THEN $6 ELSE title END,
		draft=$7,updated_at=CURRENT_TIMESTAMP WHERE issue_id=$1 AND provider=$2 AND repo=$3 AND number=$4 AND kind='pull_request'`,
		issueID, provider, repo, number, state, title, draft)
	return err
}

// ---------------- git user accounts ----------------

// GitAccountsFull lists a user's connected host accounts with numeric row ids.
func (s *Store) GitAccountsFull(ctx context.Context, userID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT rowid,provider,COALESCE(NULLIF(base_url,''),'https://github.com'),
		COALESCE(NULLIF(account_login,''),username),created_at FROM user_git_account WHERE user_id=$1 ORDER BY base_url`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var provider, baseURL, login string
		var created time.Time
		if err := rows.Scan(&id, &provider, &baseURL, &login, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "provider": provider, "baseUrl": baseURL,
			"accountLogin": login, "createdAt": created})
	}
	return out, rows.Err()
}

// SaveGitAccountFull stores a host account (one row per user for the SQLite port).
func (s *Store) SaveGitAccountFull(ctx context.Context, userID, provider, baseURL, accountID, login, name, token string) (int, error) {
	var rowid int
	err := s.Pool.QueryRow(ctx, `INSERT INTO user_git_account(user_id,provider,username,access_token,base_url,account_login,account_name,account_id,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,CURRENT_TIMESTAMP)
		ON CONFLICT(user_id) DO UPDATE SET provider=$2, username=$3, access_token=$4, base_url=$5,
		account_login=$6, account_name=$7, account_id=$8, updated_at=CURRENT_TIMESTAMP
		RETURNING rowid`, userID, provider, login, token, baseURL, login, name, accountID).Scan(&rowid)
	return rowid, err
}

// GitAccountByID returns one account for a user (matching its rowid).
func (s *Store) GitAccountByID(ctx context.Context, userID string, id int) (map[string]any, error) {
	var provider, baseURL, login, token string
	var name, accountID *string
	err := s.Pool.QueryRow(ctx, `SELECT provider,COALESCE(NULLIF(base_url,''),'https://github.com'),
		COALESCE(NULLIF(account_login,''),username),access_token,account_name,account_id
		FROM user_git_account WHERE user_id=$1 AND rowid=$2`, userID, id).
		Scan(&provider, &baseURL, &login, &token, &name, &accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "provider": provider, "baseUrl": baseURL, "accountLogin": login,
		"token": token, "accountName": name, "accountId": accountID}, nil
}

// DeleteGitAccountByID unlinks one host account.
func (s *Store) DeleteGitAccountByID(ctx context.Context, userID string, id int) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM user_git_account WHERE user_id=$1 AND rowid=$2`, userID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- imports ----------------

const importEntityTypes = `'issue','comment','label','state','cycle','attachment','checklist','custom_field','issue_type','initiative','worklog'`

// ImportJobCounts returns discovered/created counts by entity type.
func (s *Store) ImportJobCounts(ctx context.Context, jobID int) (map[string]map[string]int, error) {
	out := map[string]map[string]int{}
	for _, t := range []string{"issue", "comment", "label", "state", "cycle", "attachment", "checklist", "custom_field", "issue_type", "initiative", "worklog"} {
		out[t] = map[string]int{"discovered": 0, "created": 0}
	}
	rows, err := s.Pool.Query(ctx, `SELECT source_entity_type,count(*),count(local_id) FROM import_record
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

// ImportJobLogSummary counts lines/warnings/errors.
func (s *Store) ImportJobLogSummary(ctx context.Context, jobID int) (map[string]int, error) {
	var lines, warnings, errors int
	err := s.Pool.QueryRow(ctx, `SELECT count(*),COALESCE(sum(CASE WHEN level='warn' THEN 1 ELSE 0 END),0),
		COALESCE(sum(CASE WHEN level='error' THEN 1 ELSE 0 END),0) FROM import_job_log WHERE import_job_id=$1`, jobID).
		Scan(&lines, &warnings, &errors)
	return map[string]int{"lines": lines, "warnings": warnings, "errors": errors}, err
}

// AppendImportLog writes or increments a log line.
func (s *Store) AppendImportLog(ctx context.Context, jobID int, level, message string, count int) error {
	if count <= 0 {
		count = 1
	}
	key := ImportLogLineKey(level, message)
	_, err := s.Pool.Exec(ctx, `INSERT INTO import_job_log(import_job_id,level,message,line_key,count,created_at,last_at)
		VALUES($1,$2,$3,$4,$5,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
		ON CONFLICT(import_job_id,line_key) DO UPDATE SET count=import_job_log.count+$5, last_at=CURRENT_TIMESTAMP`,
		jobID, level, message, key, count)
	return err
}

// ImportLogLineKey hashes a level/message pair.
func ImportLogLineKey(level, message string) string {
	return level + ":" + strconvHex(sha1Hex(level+"\x00"+message))
}

// ImportJobLogLines lists log lines oldest first.
func (s *Store) ImportJobLogLines(ctx context.Context, jobID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,level,message,count,created_at,last_at FROM import_job_log
		WHERE import_job_id=$1 ORDER BY id`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, count int
		var level, message string
		var created, last time.Time
		if err := rows.Scan(&id, &level, &message, &count, &created, &last); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "level": level, "message": message,
			"count": count, "createdAt": created, "lastAt": last})
	}
	return out, rows.Err()
}

// ImportJobFull is the upstream-shaped import job row.
type ImportJobFull struct {
	ID                int
	ProjectID         int
	Source            string
	SourceProjectName *string
	SourceProjectURL  *string
	Phase             string
	Status            string
	Config            map[string]any
	Attempts          int
	LastError         *string
	NextAttemptAt     time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// GetImportJobFull loads a job with config decoded.
func (s *Store) GetImportJobFull(ctx context.Context, id int) (*ImportJobFull, error) {
	var j ImportJobFull
	var cfg []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,source,source_project_name,source_project_url,
		COALESCE(phase,'discover'),COALESCE(status,'pending'),COALESCE(config,'{}'),attempts,last_error,
		COALESCE(next_attempt_at,CURRENT_TIMESTAMP),created_at,COALESCE(updated_at,created_at)
		FROM import_job WHERE id=$1`, id).
		Scan(&j.ID, &j.ProjectID, &j.Source, &j.SourceProjectName, &j.SourceProjectURL, &j.Phase, &j.Status,
			&cfg, &j.Attempts, &j.LastError, &j.NextAttemptAt, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	j.Config = map[string]any{}
	_ = DecodeJSON(cfg, &j.Config)
	return &j, nil
}

// InsertImportJob stores an encrypted import credential and config.
func (s *Store) InsertImportJob(ctx context.Context, projectID int, actorUserID, source string, config any, credentialCiphertext string) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO import_job(project_id,created_by_user_id,source,config,phase,status,credential_ciphertext,created_at,updated_at)
		VALUES($1,$2,$3,$4,'discover','pending',NULLIF($5,''),CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) RETURNING id`,
		projectID, actorUserID, source, JSON(config), credentialCiphertext).Scan(&id)
	return id, err
}

// ListImportJobsFull lists jobs newest first.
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

// ImportJobProjectID resolves the project a job belongs to.
func (s *Store) ImportJobProjectID(ctx context.Context, id int) (int, error) {
	var pid int
	err := s.Pool.QueryRow(ctx, `SELECT project_id FROM import_job WHERE id=$1`, id).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return pid, err
}

// UpdateImportJobState changes status fields; clearCredential wipes credential columns.
func (s *Store) UpdateImportJobState(ctx context.Context, id int, status, phase, lastError string, clearCredential bool, resetAttempts bool) error {
	if phase != "" {
		_, err := s.Pool.Exec(ctx, `UPDATE import_job SET status=$2,phase=$3,
			last_error=CASE WHEN $4='' THEN NULL ELSE $4 END,
			attempts=CASE WHEN $5 THEN 0 ELSE attempts END,
			credential_ciphertext=CASE WHEN $6 THEN NULL ELSE credential_ciphertext END,
			updated_at=CURRENT_TIMESTAMP WHERE id=$1`, id, status, phase, lastError, resetAttempts, clearCredential)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET status=$2,
		last_error=CASE WHEN $3='' THEN NULL ELSE $3 END,
		attempts=CASE WHEN $4 THEN 0 ELSE attempts END,
		credential_ciphertext=CASE WHEN $5 THEN NULL ELSE credential_ciphertext END,
		updated_at=CURRENT_TIMESTAMP WHERE id=$1`, id, status, lastError, resetAttempts, clearCredential)
	return err
}

// ImportJobNextAttempt returns attempts and next retry time for resume decisions.
func (s *Store) ImportJobNextAttempt(ctx context.Context, id int) (time.Time, *string, error) {
	var next time.Time
	var lastErr *string
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(next_attempt_at,CURRENT_TIMESTAMP),last_error FROM import_job WHERE id=$1`, id).
		Scan(&next, &lastErr)
	return next, lastErr, err
}

// ImportRecordUpsert records a source-id mapping for a job.
func (s *Store) ImportRecordUpsert(ctx context.Context, jobID int, sourceType, sourceID string, localID *int, localType string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO import_record(import_job_id,source_entity_type,source_id,local_entity_type,local_id)
		VALUES($1,$2,$3,NULLIF($4,''),$5)
		ON CONFLICT(import_job_id,source_entity_type,source_id) DO UPDATE SET
		local_entity_type=EXCLUDED.local_entity_type, local_id=EXCLUDED.local_id`, jobID, sourceType, sourceID, localType, NullInt(localID))
	return err
}

// ensure json is used even if future edits drop it
var _ = json.Marshal

// SetTemplatePublication sets or clears a project template's public link.
// It exists alongside SetProjectTemplatePublication because that helper uses
// now(), which SQLite does not provide.
func (s *Store) SetTemplatePublication(ctx context.Context, id int, pubID, url *string) error {
	if pubID == nil {
		_, err := s.Pool.Exec(ctx, `UPDATE project_template SET publication_id=NULL,publication_url=NULL,published_at=NULL WHERE id=$1`, id)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE project_template SET publication_id=$2,publication_url=$3,published_at=CURRENT_TIMESTAMP WHERE id=$1`, id, *pubID, *url)
	return err
}

// ResumeImportJob and CancelImportJob live in runtime_queue.go with the
// worker's queue state machine so API actions and the worker share one
// definition.
