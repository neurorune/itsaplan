package store

import (
	"context"
	"strings"
	"time"
)

// ---------------- notifications ----------------

const notificationSelect = `SELECT n.id,n.user_id,n.project_id,n.issue_id,n.type,n.actor_user_id,n.actor_name,
	n.read_at,n.created_at, i.title, p.key||'-'||i.sequence_number, p.name, p.key
	FROM notification n
	LEFT JOIN issue i ON i.id=n.issue_id
	LEFT JOIN project p ON p.id=n.project_id`

func scanNotification(row Scanner) (*Notification, error) {
	var n Notification
	err := row.Scan(&n.ID, &n.UserID, &n.ProjectID, &n.IssueID, &n.Type, &n.ActorUserID, &n.ActorName,
		&n.ReadAt, &n.CreatedAt, &n.IssueTitle, &n.IssueKey, &n.ProjectName, &n.ProjectKey)
	return &n, err
}

// Notifications lists a user's inbox.
func (s *Store) Notifications(ctx context.Context, userID string, unreadOnly bool, limit int) ([]Notification, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := notificationSelect + ` WHERE n.user_id=$1`
	if unreadOnly {
		q += ` AND n.read_at IS NULL`
	}
	q += ` ORDER BY n.created_at DESC LIMIT $2`
	rows, err := s.Pool.Query(ctx, q, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *n)
	}
	return out, rows.Err()
}

// UnreadNotificationCount counts unread items.
func (s *Store) UnreadNotificationCount(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM notification WHERE user_id=$1 AND read_at IS NULL`, userID).Scan(&n)
	return n, err
}

// MarkNotificationRead updates one notification.
func (s *Store) MarkNotificationRead(ctx context.Context, id int, userID string, read bool) error {
	if read {
		_, err := s.Pool.Exec(ctx, `UPDATE notification SET read_at=now() WHERE id=$1 AND user_id=$2`, id, userID)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE notification SET read_at=NULL WHERE id=$1 AND user_id=$2`, id, userID)
	return err
}

// MarkAllNotificationsRead clears the badge.
func (s *Store) MarkAllNotificationsRead(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE notification SET read_at=now() WHERE user_id=$1 AND read_at IS NULL`, userID)
	return err
}

// SnoozeNotification postpones a notification.
func (s *Store) SnoozeNotification(ctx context.Context, id int, userID string, until time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE notification SET snoozed_until=$3 WHERE id=$1 AND user_id=$2`, id, userID, until)
	return err
}

// DeleteNotification removes one item.
func (s *Store) DeleteNotification(ctx context.Context, id int, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM notification WHERE id=$1 AND user_id=$2`, id, userID)
	return err
}

// ClearNotifications empties the inbox.
func (s *Store) ClearNotifications(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM notification WHERE user_id=$1`, userID)
	return err
}

// CreateNotification inserts an inbox item.
func (s *Store) CreateNotification(ctx context.Context, userID string, projectID *int, issueID *int, typ string, actor *User) error {
	typ = normalizeNotificationType(typ)
	_, err := s.Pool.Exec(ctx, `INSERT INTO notification(user_id,project_id,workspace_id,issue_id,type,actor_user_id,actor_name)
		VALUES($1,$2,(SELECT t.workspace_id FROM project p JOIN team t ON t.id=p.team_id WHERE p.id=$2),$3,$4,$5,$6)`,
		userID, NullInt(projectID), NullInt(issueID), typ, NullStr(&actor.ID), actor.Name)
	return err
}

// ---------------- webhooks ----------------

// Webhooks lists a project's webhooks.
func (s *Store) Webhooks(ctx context.Context, projectID int) ([]Webhook, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,url,events,is_active,consecutive_failures,created_at
		FROM webhook WHERE project_id=$1 ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Webhook{}
	for rows.Next() {
		var w Webhook
		var events []byte
		if err := rows.Scan(&w.ID, &w.ProjectID, &w.URL, &events, &w.IsActive, &w.ConsecutiveFailures, &w.CreatedAt); err != nil {
			return nil, err
		}
		w.Events = []string{}
		DecodeJSON(events, &w.Events)
		out = append(out, w)
	}
	return out, rows.Err()
}

// CreateWebhook inserts a webhook.
func (s *Store) CreateWebhook(ctx context.Context, w *Webhook) error {
	if w.Events == nil {
		w.Events = []string{}
	}
	return s.Pool.QueryRow(ctx, `INSERT INTO webhook(project_id,url,secret,events,is_active) VALUES($1,$2,$3,$4,$5)
		RETURNING id,created_at`, w.ProjectID, w.URL, w.Secret, JSON(w.Events), w.IsActive).Scan(&w.ID, &w.CreatedAt)
}

func (s *Store) UpdateWebhook(ctx context.Context, w *Webhook) error {
	_, err := s.Pool.Exec(ctx, `UPDATE webhook SET url=$2,secret=$3,events=$4,is_active=$5 WHERE id=$1 AND project_id=$6`,
		w.ID, w.URL, w.Secret, JSON(w.Events), w.IsActive, w.ProjectID)
	return err
}

// DeleteWebhook removes a webhook.
func (s *Store) DeleteWebhook(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM webhook WHERE id=$1`, id)
	return err
}

// WebhookByID loads a webhook.
func (s *Store) WebhookByID(ctx context.Context, id int) (*Webhook, error) {
	var w Webhook
	var events []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,url,events,is_active,consecutive_failures,created_at FROM webhook WHERE id=$1`, id).
		Scan(&w.ID, &w.ProjectID, &w.URL, &events, &w.IsActive, &w.ConsecutiveFailures, &w.CreatedAt)
	if err != nil {
		return nil, err
	}
	w.Events = []string{}
	DecodeJSON(events, &w.Events)
	return &w, nil
}

// WebhookSecret returns the signing secret.
func (s *Store) WebhookSecret(ctx context.Context, id int) (string, error) {
	var secret string
	err := s.Pool.QueryRow(ctx, `SELECT secret FROM webhook WHERE id=$1`, id).Scan(&secret)
	return secret, err
}

// ActiveWebhooksForEvent lists subscriptions for a project event.
func (s *Store) ActiveWebhooksForEvent(ctx context.Context, projectID int, event string) ([]Webhook, error) {
	all, err := s.Webhooks(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var out []Webhook
	for _, w := range all {
		if !w.IsActive {
			continue
		}
		for _, e := range w.Events {
			if e == event || e == "*" {
				out = append(out, w)
				break
			}
		}
	}
	return out, nil
}

// EnqueueWebhookDelivery stores a pending delivery.
func (s *Store) EnqueueWebhookDelivery(ctx context.Context, webhookID int, eventType string, payload map[string]any) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO webhook_delivery(webhook_id,event_type,payload,status,next_attempt_at)
		VALUES($1,$2,$3,'pending',now())`, webhookID, eventType, JSON(payload))
	return err
}

// PendingWebhookDeliveries claims due deliveries.
func (s *Store) PendingWebhookDeliveries(ctx context.Context, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,webhook_id,event_type,payload,attempts FROM webhook_delivery
		WHERE status='pending' AND next_attempt_at<=now() ORDER BY id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, webhookID, attempts int
		var eventType string
		var payload []byte
		if err := rows.Scan(&id, &webhookID, &eventType, &payload, &attempts); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "webhookId": webhookID, "eventType": eventType,
			"payload": payload, "attempts": attempts})
	}
	return out, rows.Err()
}

// CompleteWebhookDelivery records the result.
func (s *Store) CompleteWebhookDelivery(ctx context.Context, id int, ok bool, httpStatus int, body, errMsg string, retryAt time.Time) error {
	if ok {
		_, err := s.Pool.Exec(ctx, `UPDATE webhook_delivery SET status='delivered',attempts=attempts+1,response_status=$2,response_body=$3,last_error=NULL WHERE id=$1`,
			id, httpStatus, body)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE webhook_delivery SET status=CASE WHEN attempts+1>=5 THEN 'failed' ELSE 'pending' END,
		attempts=attempts+1,response_status=$2,response_body=$3,last_error=$4,next_attempt_at=$5 WHERE id=$1`,
		id, httpStatus, body, errMsg, retryAt)
	return err
}

// WebhookDeliveries lists recent deliveries for a webhook.
func (s *Store) WebhookDeliveries(ctx context.Context, webhookID int, limit int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,event_type,status,attempts,response_status,last_error,created_at
		FROM webhook_delivery WHERE webhook_id=$1 ORDER BY id DESC LIMIT $2`, webhookID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, attempts int
		var eventType, status string
		var respStatus *int
		var lastErr *string
		var created time.Time
		if err := rows.Scan(&id, &eventType, &status, &attempts, &respStatus, &lastErr, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "eventType": eventType, "status": status, "attempts": attempts,
			"responseStatus": respStatus, "lastError": lastErr, "createdAt": created})
	}
	return out, rows.Err()
}

// ---------------- agents ----------------

const agentSelect = `SELECT a.id,a.team_id,a.user_id,a.username,a.kind,a.model,a.instructions,a.tools,a.temperature,
a.max_steps,a.run_timeout_sec,a.trigger_on_mention,a.trigger_on_assign,a.chat_enabled,a.delegation_delay_sec,
a.owner_user_id,a.runner_scope,a.runner_token,a.last_seen_at,a.created_at,u.name,u.email,u.image
FROM ai_agent a JOIN "user" u ON u.id=a.user_id`

func scanAgent(row Scanner) (*Agent, error) {
	var a Agent
	var tools []byte
	err := row.Scan(&a.ID, &a.TeamID, &a.UserID, &a.Username, &a.Kind, &a.Model, &a.Instructions, &tools,
		&a.Temperature, &a.MaxSteps, &a.RunTimeoutSec, &a.TriggerOnMention, &a.TriggerOnAssign, &a.ChatEnabled,
		&a.DelegationDelay, &a.OwnerUserID, &a.RunnerScope, &a.RunnerToken, &a.LastSeenAt, &a.CreatedAt,
		&a.Name, &a.Email, &a.Image)
	if err != nil {
		return nil, err
	}
	a.Tools = []string{}
	DecodeJSON(tools, &a.Tools)
	a.Image = AvatarImage(a.UserID, a.Image)
	return &a, nil
}

// Agents lists a team's agents.
func (s *Store) Agents(ctx context.Context, teamID int) ([]Agent, error) {
	rows, err := s.Pool.Query(ctx, agentSelect+` WHERE a.team_id=$1 ORDER BY a.created_at`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Agent{}
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// AgentByID loads an agent.
func (s *Store) AgentByID(ctx context.Context, id int) (*Agent, error) {
	return One(s.Pool.QueryRow(ctx, agentSelect+` WHERE a.id=$1`, id), scanAgent)
}

// AgentByUserID loads the agent identity behind a user id.
func (s *Store) AgentByUserID(ctx context.Context, userID string) (*Agent, error) {
	return One(s.Pool.QueryRow(ctx, agentSelect+` WHERE a.user_id=$1`, userID), scanAgent)
}

// AgentByRunnerToken authenticates an external runner.
func (s *Store) AgentByRunnerToken(ctx context.Context, tokenHash string) (*Agent, error) {
	return One(s.Pool.QueryRow(ctx, agentSelect+` WHERE a.runner_token=$1`, tokenHash), scanAgent)
}

// CreateAgent creates the agent's user row and agent record.
func (s *Store) CreateAgent(ctx context.Context, a *Agent, ownerID, userID, email, passwordHash string) error {
	name := a.Name
	if name == "" {
		name = a.Username
	}
	return s.Tx(ctx, func(tx pgxTx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO "user"(id,name,email,email_verified,username,display_username,role,active,is_agent,password_hash)
			VALUES($1,$2,$3,true,$4,$4,'member',true,true,$5)`, userID, name, email, a.Username, passwordHash); err != nil {
			return err
		}
		if a.Tools == nil {
			a.Tools = []string{}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO ai_agent(team_id,user_id,username,kind,model,instructions,tools,temperature,
			max_steps,run_timeout_sec,trigger_on_mention,trigger_on_assign,chat_enabled,delegation_delay_sec,owner_user_id,runner_scope,runner_token,created_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,now())
			RETURNING id,created_at`, a.TeamID, userID, a.Username, a.Kind, a.Model, a.Instructions, JSON(a.Tools),
			a.Temperature, a.MaxSteps, a.RunTimeoutSec, a.TriggerOnMention, a.TriggerOnAssign, a.ChatEnabled,
			a.DelegationDelay, ownerID, a.RunnerScope, a.RunnerToken).Scan(&a.ID, &a.CreatedAt); err != nil {
			return err
		}
		// Agents are project members of every project in their team.
		_, err := tx.Exec(ctx, `INSERT INTO project_member(project_id,user_id,role,source)
			SELECT id,$1,'member','agent' FROM project WHERE team_id=$2 ON CONFLICT DO NOTHING`, userID, a.TeamID)
		_ = err
		return nil
	})
}

// UpdateAgent saves editable fields.
func (s *Store) UpdateAgent(ctx context.Context, a *Agent) error {
	_, err := s.Pool.Exec(ctx, `UPDATE ai_agent SET username=$2,kind=$3,model=$4,instructions=$5,tools=$6,temperature=$7,
		max_steps=$8,run_timeout_sec=$9,trigger_on_mention=$10,trigger_on_assign=$11,chat_enabled=$12,
		delegation_delay_sec=$13,runner_scope=$14 WHERE id=$1`,
		a.ID, a.Username, a.Kind, a.Model, a.Instructions, JSON(a.Tools), a.Temperature, a.MaxSteps,
		a.RunTimeoutSec, a.TriggerOnMention, a.TriggerOnAssign, a.ChatEnabled, a.DelegationDelay, a.RunnerScope)
	return err
}

// TouchAgent records a runner heartbeat.
func (s *Store) TouchAgent(ctx context.Context, id int) {
	s.Pool.Exec(ctx, `UPDATE ai_agent SET last_seen_at=now() WHERE id=$1`, id)
}

// DeleteAgent removes the agent and its identity.
func (s *Store) DeleteAgent(ctx context.Context, id int) error {
	var userID string
	if err := s.Pool.QueryRow(ctx, `DELETE FROM ai_agent WHERE id=$1 RETURNING user_id`, id).Scan(&userID); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM "user" WHERE id=$1`, userID)
	return err
}

// ---------------- agent runs ----------------

const runSelect = `SELECT r.id,r.agent_id,r.project_id,r.issue_id,r.schedule_id,r.trigger,r.prompt,r.thread_id,
r.status,r.attempts,r.claimed_by,r.last_error,r.output,r.input_tokens,r.output_tokens,r.started_at,r.finished_at,r.created_at,
u.name,a.username,i.title,p.key||'-'||i.sequence_number,
r.scheduled_for,r.requested_by_user_id,r.started_by_user_id,r.parent_run_id,r.root_run_id,r.document_id,
r.next_attempt_at,r.execution_started_at,a.kind,u.image,i.sequence_number,p.key,
COALESCE(t.slug, t.id::text),s.name,d.title
FROM agent_run r JOIN ai_agent a ON a.id=r.agent_id JOIN project p ON p.id=r.project_id
JOIN "user" u ON u.id=a.user_id JOIN team t ON t.id=p.team_id
LEFT JOIN issue i ON i.id=r.issue_id
LEFT JOIN agent_schedule s ON s.id=r.schedule_id
LEFT JOIN project_document d ON d.id=r.document_id`

func scanRun(row Scanner) (*AgentRun, error) {
	var r AgentRun
	var agentName, agentUsername string
	err := row.Scan(&r.ID, &r.AgentID, &r.ProjectID, &r.IssueID, &r.ScheduleID, &r.Trigger, &r.Prompt, &r.ThreadID,
		&r.Status, &r.Attempts, &r.ClaimedBy, &r.LastError, &r.Output, &r.InputTokens, &r.OutputTokens, &r.StartedAt,
		&r.FinishedAt, &r.CreatedAt, &agentName, &agentUsername, &r.IssueTitle, &r.IssueKey,
		&r.ScheduledFor, &r.RequestedBy, &r.StartedByUserID, &r.ParentRunID, &r.RootRunID, &r.DocumentID,
		&r.NextAttemptAt, &r.ExecutionStartedAt, &r.AgentKind, &r.AgentImage, &r.IssueSequence, &r.ProjectKey,
		&r.TeamRef, &r.ScheduleName, &r.DocumentTitle)
	if err != nil {
		return nil, err
	}
	r.AgentName = agentName
	r.AgentUsername = agentUsername
	return &r, nil
}

// EnqueueRun adds a run to the queue and returns it.
func (s *Store) EnqueueRun(ctx context.Context, r *AgentRun) error {
	if r.ThreadID == "" {
		r.ThreadID = "run-" + time.Now().Format("20060102150405")
	}
	return s.Pool.QueryRow(ctx, `INSERT INTO agent_run(agent_id,project_id,issue_id,schedule_id,trigger,prompt,thread_id,
		status,requested_by_user_id,parent_run_id,root_run_id,document_id,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,'queued',$8,$9,$10,$11,now()) RETURNING id,created_at`,
		r.AgentID, r.ProjectID, r.IssueID, r.ScheduleID, r.Trigger, r.Prompt, r.ThreadID, r.RequestedBy,
		r.ParentRunID, r.RootRunID, r.DocumentID).Scan(&r.ID, &r.CreatedAt)
}

// Runs lists runs for a project or an agent.
func (s *Store) Runs(ctx context.Context, projectID int, agentID int, status string, limit int) ([]AgentRun, error) {
	if limit <= 0 {
		limit = 50
	}
	q := runSelect + ` WHERE 1=1`
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		q += " AND " + cond + "$" + itoa(len(args))
	}
	if projectID > 0 {
		add("r.project_id=", projectID)
	}
	if agentID > 0 {
		add("r.agent_id=", agentID)
	}
	if status != "" {
		add("r.status=", status)
	}
	q += ` ORDER BY r.id DESC LIMIT ` + itoa(limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentRun{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// RunByID loads a run.
func (s *Store) RunByID(ctx context.Context, id int) (*AgentRun, error) {
	return One(s.Pool.QueryRow(ctx, runSelect+` WHERE r.id=$1`, id), scanRun)
}

// ClaimRun atomically reserves the oldest queued run.
func (s *Store) ClaimRun(ctx context.Context, worker string, lease time.Duration) (*AgentRun, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `
		WITH candidate AS (
			SELECT id FROM agent_run
			WHERE status='queued' AND next_attempt_at<=now()
			  AND (lease_expires_at IS NULL OR lease_expires_at<now())
			ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED
		)
		UPDATE agent_run r SET status='running', claimed_by=$1, claimed_at=now(), lease_expires_at=now()+($2||' seconds')::interval,
			attempts=attempts+1, started_at=COALESCE(r.started_at,now()), execution_started_at=now()
		FROM candidate WHERE r.id=candidate.id RETURNING r.id`, worker, int(lease.Seconds())).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.RunByID(ctx, id)
}

// FinishRun records terminal state.
func (s *Store) FinishRun(ctx context.Context, id int, status, output string, inputTokens, outputTokens int, errMsg string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_run SET status=$2,output=$3,input_tokens=$4,output_tokens=$5,last_error=NULLIF($6,''),
		finished_at=now(),lease_expires_at=NULL WHERE id=$1`, id, status, output, inputTokens, outputTokens, errMsg)
	return err
}

// RetryRun requeues a failed run with backoff.
func (s *Store) RetryRun(ctx context.Context, id int, after time.Duration, errMsg string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_run SET status='queued',next_attempt_at=now()+($2||' seconds')::interval,claimed_by=NULL,
		lease_expires_at=NULL,last_error=$3 WHERE id=$1`, id, int(after.Seconds()), errMsg)
	return err
}

// CancelRun marks a queued or running run canceled.
func (s *Store) CancelRun(ctx context.Context, id int, userID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_run SET status='canceled',finished_at=now(),lease_expires_at=NULL WHERE id=$1
		AND status IN ('queued','running')`, id)
	return err
}

// ReclaimStaleRuns requeues runs whose lease expired.
func (s *Store) ReclaimStaleRuns(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_run SET status='queued',claimed_by=NULL,lease_expires_at=NULL,
		last_error='runner lease expired' WHERE status='running' AND lease_expires_at<now()`)
	return err
}

// AppendRunTrace stores or updates the trace snapshot.
func (s *Store) AppendRunTrace(ctx context.Context, runID, attempt int, events map[string]any, nextOffset int, truncated bool) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO agent_run_trace(run_id,attempt,events,next_offset,truncated)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT (run_id,attempt) DO UPDATE SET events=EXCLUDED.events,next_offset=EXCLUDED.next_offset,truncated=EXCLUDED.truncated`,
		runID, attempt, JSON(events), nextOffset, truncated)
	return err
}

// RunTrace loads a trace snapshot.
func (s *Store) RunTrace(ctx context.Context, runID, attempt int) (map[string]any, error) {
	var events []byte
	err := s.Pool.QueryRow(ctx, `SELECT events FROM agent_run_trace WHERE run_id=$1 AND attempt=$2`, runID, attempt).Scan(&events)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	DecodeJSON(events, &out)
	return out, nil
}

// ---------------- schedules ----------------

// Schedules lists schedules for a project or agent.
func (s *Store) Schedules(ctx context.Context, projectID, agentID int) ([]AgentSchedule, error) {
	q := `SELECT sc.id,sc.agent_id,sc.project_id,sc.name,sc.prompt,sc.type,sc.cron,sc.timezone,sc.status,
		sc.next_run_at,sc.column_id,sc.delay_sec,sc.options,sc.last_run_at,sc.created_at,sc.updated_at,
		u.name,u.image,a.kind,a.runner_scope,a.owner_user_id,
		(SELECT CASE WHEN r.status IN ('queued','running') THEN 'pending'
				WHEN r.status IN ('completed','succeeded','success') THEN 'success'
				WHEN r.status IN ('canceled','cancelled') THEN 'canceled' ELSE r.status END
			FROM agent_run r WHERE r.schedule_id=sc.id ORDER BY r.id DESC LIMIT 1),
		(SELECT count(*) FROM agent_run r WHERE r.schedule_id=sc.id AND r.status='queued')
		FROM agent_schedule sc
		JOIN ai_agent a ON a.id=sc.agent_id
		JOIN "user" u ON u.id=a.user_id
		WHERE 1=1`
	args := []any{}
	if projectID > 0 {
		args = append(args, projectID)
		q += ` AND sc.project_id=$` + itoa(len(args))
	}
	if agentID > 0 {
		args = append(args, agentID)
		q += ` AND sc.agent_id=$` + itoa(len(args))
	}
	q += ` ORDER BY sc.id DESC`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentSchedule{}
	for rows.Next() {
		var sc AgentSchedule
		var options []byte
		if err := rows.Scan(&sc.ID, &sc.AgentID, &sc.ProjectID, &sc.Name, &sc.Prompt, &sc.Type, &sc.Cron, &sc.Timezone,
			&sc.Status, &sc.NextRunAt, &sc.ColumnID, &sc.DelaySec, &options, &sc.LastRunAt, &sc.CreatedAt, &sc.UpdatedAt,
			&sc.AgentName, &sc.AgentImage, &sc.AgentKind, &sc.AgentRunnerScope, &sc.AgentOwnerUserID,
			&sc.LastRunStatus, &sc.PendingRuns); err != nil {
			return nil, err
		}
		sc.Options = map[string]any{}
		DecodeJSON(options, &sc.Options)
		out = append(out, sc)
	}
	return out, rows.Err()
}

// CreateSchedule inserts a schedule.
func (s *Store) CreateSchedule(ctx context.Context, sc *AgentSchedule) error {
	if sc.Options == nil {
		sc.Options = map[string]any{}
	}
	return s.Pool.QueryRow(ctx, `INSERT INTO agent_schedule(agent_id,project_id,name,prompt,type,cron,timezone,status,
		next_run_at,column_id,delay_sec,options,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,now(),now()) RETURNING id,created_at`,
		sc.AgentID, sc.ProjectID, sc.Name, sc.Prompt, sc.Type, sc.Cron, sc.Timezone, sc.Status, sc.NextRunAt,
		sc.ColumnID, sc.DelaySec, JSON(sc.Options)).Scan(&sc.ID, &sc.CreatedAt)
}

// UpdateSchedule saves a schedule.
func (s *Store) UpdateSchedule(ctx context.Context, sc *AgentSchedule) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_schedule SET name=$2,prompt=$3,type=$4,cron=$5,timezone=$6,status=$7,
		next_run_at=$8,column_id=$9,delay_sec=$10,options=$11,updated_at=now() WHERE id=$1`,
		sc.ID, sc.Name, sc.Prompt, sc.Type, sc.Cron, sc.Timezone, sc.Status, sc.NextRunAt, sc.ColumnID, sc.DelaySec, JSON(sc.Options))
	return err
}

// DeleteSchedule removes a schedule.
func (s *Store) DeleteSchedule(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM agent_schedule WHERE id=$1`, id)
	return err
}

// DueSchedules returns active schedules whose next run is due.
func (s *Store) DueSchedules(ctx context.Context, limit int) ([]AgentSchedule, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,agent_id,project_id,name,prompt,type,cron,timezone,status,next_run_at,column_id,
		delay_sec,options,last_run_at,created_at FROM agent_schedule
		WHERE status='active' AND (type='column' OR next_run_at IS NULL OR next_run_at<=now()) ORDER BY next_run_at NULLS FIRST LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AgentSchedule
	for rows.Next() {
		var sc AgentSchedule
		var options []byte
		if err := rows.Scan(&sc.ID, &sc.AgentID, &sc.ProjectID, &sc.Name, &sc.Prompt, &sc.Type, &sc.Cron, &sc.Timezone,
			&sc.Status, &sc.NextRunAt, &sc.ColumnID, &sc.DelaySec, &options, &sc.LastRunAt, &sc.CreatedAt); err != nil {
			return nil, err
		}
		sc.Options = map[string]any{}
		DecodeJSON(options, &sc.Options)
		out = append(out, sc)
	}
	return out, rows.Err()
}

// MarkScheduleRun advances a schedule.
func (s *Store) MarkScheduleRun(ctx context.Context, id int, next *time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_schedule SET last_run_at=now(), next_run_at=$2, updated_at=now() WHERE id=$1`, id, next)
	return err
}

// ---------------- chat ----------------

// ChatThreads lists an agent's threads for a user.
func (s *Store) ChatThreads(ctx context.Context, agentID int, userID string) ([]ChatThread, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,agent_id,user_id,title,created_at,updated_at FROM agent_chat_thread
		WHERE agent_id=$1 AND user_id=$2 ORDER BY updated_at DESC`, agentID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChatThread{}
	for rows.Next() {
		var t ChatThread
		if err := rows.Scan(&t.ID, &t.AgentID, &t.UserID, &t.Title, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateChatThread inserts a thread.
func (s *Store) CreateChatThread(ctx context.Context, t *ChatThread) error {
	return s.Pool.QueryRow(ctx, `INSERT INTO agent_chat_thread(id,agent_id,user_id,title,created_at,updated_at)
		VALUES($1,$2,$3,$4,now(),now()) RETURNING created_at,updated_at`, t.ID, t.AgentID, t.UserID, t.Title).
		Scan(&t.CreatedAt, &t.UpdatedAt)
}

// ChatMessages lists messages in a thread.
func (s *Store) ChatMessages(ctx context.Context, threadID string) ([]ChatMessage, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,thread_id,agent_id,role,content,status,created_at FROM agent_chat_message
		WHERE thread_id=$1 ORDER BY id`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChatMessage{}
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(&m.ID, &m.ThreadID, &m.AgentID, &m.Role, &m.Content, &m.Status, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AddChatMessage inserts a message.
func (s *Store) AddChatMessage(ctx context.Context, m *ChatMessage) error {
	return s.Pool.QueryRow(ctx, `INSERT INTO agent_chat_message(thread_id,agent_id,role,content,status,created_at)
		VALUES($1,$2,$3,$4,$5,now()) RETURNING id,created_at`, m.ThreadID, m.AgentID, m.Role, m.Content, m.Status).
		Scan(&m.ID, &m.CreatedAt)
}

// SetChatMessageStatus updates delivery state.
func (s *Store) SetChatMessageStatus(ctx context.Context, id int, status, content string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_chat_message SET status=$2,content=$3,
		finished_at=CASE WHEN $2 IN ('sent','failed') THEN now() ELSE finished_at END WHERE id=$1`, id, status, content)
	return err
}

// AgentProjects lists the project ids an agent is a member of.
func (s *Store) AgentProjects(ctx context.Context, agentID int) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT pm.project_id FROM project_member pm
		JOIN ai_agent a ON a.user_id=pm.user_id WHERE a.id=$1 ORDER BY pm.project_id`, agentID)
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

// SetAgentProjects replaces an agent's project memberships.
func (s *Store) SetAgentProjects(ctx context.Context, agentID int, projectIDs []int) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		var userID string
		if err := tx.QueryRow(ctx, `SELECT user_id FROM ai_agent WHERE id=$1`, agentID).Scan(&userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM project_member WHERE user_id=$1 AND source='agent'`, userID); err != nil {
			return err
		}
		for _, pid := range projectIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO project_member(project_id,user_id,role,source)
				VALUES($1,$2,'member','agent') ON CONFLICT DO NOTHING`, pid, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetAgentRunnerToken rotates the runner token hash.
func (s *Store) SetAgentRunnerToken(ctx context.Context, agentID int, hash string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE ai_agent SET runner_token=$2 WHERE id=$1`, agentID, hash)
	return err
}

// AgentInvocationSecret reads the invocation URL and encrypted secret.
func (s *Store) AgentInvocationSecret(ctx context.Context, agentID int) (string, string, error) {
	var url *string
	var secret *string
	err := s.Pool.QueryRow(ctx, `SELECT invocation_url,invocation_secret FROM ai_agent WHERE id=$1`, agentID).Scan(&url, &secret)
	if err != nil {
		return "", "", err
	}
	outURL, outSecret := "", ""
	if url != nil {
		outURL = *url
	}
	if secret != nil {
		outSecret = *secret
	}
	return outURL, outSecret, nil
}

// SetAgentInvocation stores the invocation URL and secret.
func (s *Store) SetAgentInvocation(ctx context.Context, agentID int, url, secret string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE ai_agent SET invocation_url=NULLIF($2,''),invocation_secret=NULLIF($3,'') WHERE id=$1`,
		agentID, url, secret)
	return err
}

// ChatThreadByID loads a thread.
func (s *Store) ChatThreadByID(ctx context.Context, id string) (*ChatThread, error) {
	var t ChatThread
	err := s.Pool.QueryRow(ctx, `SELECT id,agent_id,user_id,title,created_at,updated_at FROM agent_chat_thread WHERE id=$1`, id).
		Scan(&t.ID, &t.AgentID, &t.UserID, &t.Title, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// RenameChatThread updates a thread title.
func (s *Store) RenameChatThread(ctx context.Context, id, title string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_chat_thread SET title=$2,updated_at=now() WHERE id=$1`, id, title)
	return err
}

// DeleteChatThread removes a thread and its messages.
func (s *Store) DeleteChatThread(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM agent_chat_thread WHERE id=$1`, id)
	return err
}

// FinishChatMessage writes the answer to the newest pending assistant message.
func (s *Store) FinishChatMessage(ctx context.Context, threadID, content string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_chat_message SET content=$2,status='sent',finished_at=now()
		WHERE id=(SELECT id FROM agent_chat_message WHERE thread_id=$1 AND role='assistant' AND status='queued'
		ORDER BY id DESC LIMIT 1)`, threadID, content)
	return err
}

// AgentRunStats returns aggregate run counts for a team.
func (s *Store) AgentRunStats(ctx context.Context, teamID int) (map[string]any, error) {
	out := map[string]any{"total": 0, "succeeded": 0, "failed": 0, "running": 0, "queued": 0, "tokens": 0}
	rows, err := s.Pool.Query(ctx, `SELECT r.status,count(*),COALESCE(sum(COALESCE(r.input_tokens,0)+COALESCE(r.output_tokens,0)),0)
		FROM agent_run r JOIN ai_agent a ON a.id=r.agent_id WHERE a.team_id=$1 GROUP BY r.status`, teamID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	total := 0
	tokens := 0
	for rows.Next() {
		var status string
		var n, tk int
		if err := rows.Scan(&status, &n, &tk); err != nil {
			return out, err
		}
		total += n
		tokens += tk
		out[status] = n
	}
	out["total"] = total
	out["tokens"] = tokens
	return out, nil
}

// AgentUsageRow is one per-day, per-agent, per-project aggregate of agent runs.
type AgentUsageRow struct {
	TeamID       int
	ProjectID    int
	AgentID      int
	Day          string
	Runs         int
	Errors       int
	InputTokens  int
	OutputTokens int
}

// AgentUsage aggregates agent runs for the given teams in [since, until).
func (s *Store) AgentUsage(ctx context.Context, teamIDs []int, since, until time.Time) ([]AgentUsageRow, error) {
	out := []AgentUsageRow{}
	if len(teamIDs) == 0 {
		return out, nil
	}
	marks := make([]string, len(teamIDs))
	args := make([]any, 0, len(teamIDs)+2)
	for i, id := range teamIDs {
		marks[i] = "$" + itoa(i+1)
		args = append(args, id)
	}
	args = append(args, since, until)
	rows, err := s.Pool.Query(ctx, `SELECT a.team_id,r.project_id,r.agent_id,
		to_char(COALESCE(r.finished_at,r.started_at,r.created_at)::date,'YYYY-MM-DD'),
		count(*),sum(CASE WHEN r.status='failed' THEN 1 ELSE 0 END),
		sum(COALESCE(r.input_tokens,0)),sum(COALESCE(r.output_tokens,0))
		FROM agent_run r JOIN ai_agent a ON a.id=r.agent_id
		WHERE a.team_id IN (`+strings.Join(marks, ",")+`)
		  AND COALESCE(r.finished_at,r.started_at,r.created_at) >= $`+itoa(len(teamIDs)+1)+`
		  AND COALESCE(r.finished_at,r.started_at,r.created_at) < $`+itoa(len(teamIDs)+2)+`
		GROUP BY 1,2,3,4 ORDER BY 4`, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var row AgentUsageRow
		if err := rows.Scan(&row.TeamID, &row.ProjectID, &row.AgentID, &row.Day, &row.Runs, &row.Errors, &row.InputTokens, &row.OutputTokens); err != nil {
			return out, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// AgentRunsForTeam lists recent runs across a team.
func (s *Store) AgentRunsForTeam(ctx context.Context, teamID, limit int) ([]AgentRun, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, runSelect+` WHERE a.team_id=$1 ORDER BY r.id DESC LIMIT $2`, teamID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentRun{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// RunsForProjects lists every run of the given projects, newest first.
func (s *Store) RunsForProjects(ctx context.Context, projectIDs []int) ([]AgentRun, error) {
	out := []AgentRun{}
	if len(projectIDs) == 0 {
		return out, nil
	}
	marks := make([]string, len(projectIDs))
	args := make([]any, len(projectIDs))
	for i, id := range projectIDs {
		args[i] = id
		marks[i] = "$" + itoa(i+1)
	}
	rows, err := s.Pool.Query(ctx, runSelect+` WHERE r.project_id IN (`+strings.Join(marks, ",")+`) ORDER BY r.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// AccessibleProjects lists projects the user can see across workspaces.
func (s *Store) AccessibleProjects(ctx context.Context, userID string, all bool) ([]Project, error) {
	q := `SELECT ` + projectCols + ` FROM project p JOIN team t ON t.id=p.team_id WHERE p.archived_at IS NULL`
	args := []any{}
	if !all {
		args = append(args, userID)
		q += ` AND (EXISTS (SELECT 1 FROM workspace_manager wm WHERE wm.workspace_id=t.workspace_id AND wm.user_id=$1)
			OR EXISTS (SELECT 1 FROM team_member tm WHERE tm.team_id=t.id AND tm.user_id=$1)
			OR EXISTS (SELECT 1 FROM project_member pm WHERE pm.project_id=p.id AND pm.user_id=$1))`
	}
	q += ` ORDER BY p.name, p.id`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// AgentRunQueue lists queued and running runs.
func (s *Store) AgentRunQueue(ctx context.Context, projectID int, limit int) ([]AgentRun, error) {
	if limit <= 0 {
		limit = 100
	}
	q := runSelect + ` WHERE r.status IN ('queued','running')`
	args := []any{}
	if projectID > 0 {
		q += ` AND r.project_id=$1`
		args = append(args, projectID)
	}
	q += ` ORDER BY r.id LIMIT $` + itoa(len(args)+1)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentRun{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// SetAgentSecret stores the invocation secret verbatim (caller encrypts).
func (s *Store) SetAgentSecret(ctx context.Context, agentID int, secret string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE ai_agent SET invocation_secret=$2 WHERE id=$1`, agentID, secret)
	return err
}

// ClaimRunForTeam atomically reserves a run belonging to a team (or one agent).
func (s *Store) ClaimRunForTeam(ctx context.Context, worker string, lease time.Duration, teamID, agentID int) (*AgentRun, error) {
	var id int
	q := `WITH candidate AS (
		SELECT r.id FROM agent_run r JOIN ai_agent a ON a.id=r.agent_id
		WHERE r.status='queued' AND r.next_attempt_at<=now()
		  AND (r.lease_expires_at IS NULL OR r.lease_expires_at<now())`
	args := []any{worker, int(lease.Seconds())}
	if teamID > 0 {
		args = append(args, teamID)
		q += ` AND a.team_id=$` + itoa(len(args))
	}
	if agentID > 0 {
		args = append(args, agentID)
		q += ` AND r.agent_id=$` + itoa(len(args))
	}
	q += ` ORDER BY r.id LIMIT 1 FOR UPDATE OF r SKIP LOCKED
	)
	UPDATE agent_run r SET status='running', claimed_by=$1, claimed_at=now(),
		lease_expires_at=now()+($2||' seconds')::interval, attempts=attempts+1,
		started_at=COALESCE(r.started_at,now()), execution_started_at=now()
	FROM candidate WHERE r.id=candidate.id RETURNING r.id`
	err := s.Pool.QueryRow(ctx, q, args...).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.RunByID(ctx, id)
}

// HeartbeatRun extends a run lease.
func (s *Store) HeartbeatRun(ctx context.Context, id int, lease time.Duration) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_run SET lease_expires_at=now()+($2||' seconds')::interval WHERE id=$1 AND status='running'`,
		id, int(lease.Seconds()))
	return err
}

// ToggleChatFavorite flips a chat thread favorite.
func (s *Store) ToggleChatFavorite(ctx context.Context, threadID, userID string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM agent_chat_thread_favorite WHERE thread_id=$1 AND user_id=$2`, threadID, userID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() > 0 {
		return false, nil
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO agent_chat_thread_favorite(thread_id,user_id) VALUES($1,$2)`, threadID, userID)
	return true, err
}

// ChatFavoriteIDs lists starred threads.
func (s *Store) ChatFavoriteIDs(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT thread_id FROM agent_chat_thread_favorite WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// DeleteModelPrice removes a workspace price override.
func (s *Store) DeleteModelPrice(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM model_price WHERE id=$1`, id)
	return err
}

// IntegrationCredentials lists a workspace's provider credentials.
func (s *Store) IntegrationCredentials(ctx context.Context, workspaceID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,provider,name,config,created_at FROM integration_credential
		WHERE workspace_id=$1 ORDER BY id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var provider, name string
		var config []byte
		var created time.Time
		if err := rows.Scan(&id, &provider, &name, &config, &created); err != nil {
			return nil, err
		}
		cfg := map[string]any{}
		DecodeJSON(config, &cfg)
		out = append(out, map[string]any{"id": id, "provider": provider, "name": name, "config": cfg, "createdAt": created})
	}
	return out, rows.Err()
}

// CreateIntegrationCredential stores an encrypted provider secret.
func (s *Store) CreateIntegrationCredential(ctx context.Context, workspaceID int, provider, name, secret string, config any) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO integration_credential(workspace_id,provider,name,secret_ciphertext,config,created_at)
		VALUES($1,$2,$3,$4,$5,now()) RETURNING id`, workspaceID, provider, name, secret, JSON(config)).Scan(&id)
	return id, err
}

// UpdateIntegrationCredential changes a credential.
func (s *Store) UpdateIntegrationCredential(ctx context.Context, id int, name, secret string, config any) error {
	_, err := s.Pool.Exec(ctx, `UPDATE integration_credential SET name=COALESCE(NULLIF($2,''),name),
		secret_ciphertext=COALESCE(NULLIF($3,''),secret_ciphertext),config=COALESCE($4,config) WHERE id=$1`, id, name, secret, config)
	return err
}

// DeleteIntegrationCredential removes a credential.
func (s *Store) DeleteIntegrationCredential(ctx context.Context, id, workspaceID int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM integration_credential WHERE id=$1 AND workspace_id=$2`, id, workspaceID)
	return err
}

// IntegrationCredentialWorkspace returns the workspace that owns a credential.
func (s *Store) IntegrationCredentialWorkspace(ctx context.Context, id int) (int, error) {
	var ws int
	err := s.Pool.QueryRow(ctx, `SELECT workspace_id FROM integration_credential WHERE id=$1`, id).Scan(&ws)
	return ws, err
}

// IntegrationSecret reads and decrypts a credential secret (stored encrypted).
func (s *Store) IntegrationSecret(ctx context.Context, id int) (string, error) {
	var sec string
	err := s.Pool.QueryRow(ctx, `SELECT secret_ciphertext FROM integration_credential WHERE id=$1`, id).Scan(&sec)
	return sec, err
}

// SkillsOptions returns every skill for a team.
func (s *Store) SkillsOptions(ctx context.Context, teamID int) ([]map[string]any, error) {
	return s.Skills(ctx, teamID)
}

// SkillByID loads a skill row.
func (s *Store) SkillByID(ctx context.Context, id int) (map[string]any, error) {
	var teamID int
	var name, desc, source string
	var url *string
	var files []byte
	var created time.Time
	err := s.Pool.QueryRow(ctx, `SELECT team_id,name,description,source,source_url,files,created_at FROM agent_skill WHERE id=$1`, id).
		Scan(&teamID, &name, &desc, &source, &url, &files, &created)
	if err != nil {
		return nil, err
	}
	var f any
	_ = DecodeJSON(files, &f)
	return map[string]any{"id": id, "teamId": teamID, "name": name, "description": desc, "source": source,
		"sourceUrl": url, "files": f, "createdAt": created}, nil
}

// UpdateSkill updates a skill.
func (s *Store) UpdateSkill(ctx context.Context, id int, name, desc, source, sourceURL string, files any) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_skill SET name=COALESCE(NULLIF($2,''),name),
		description=COALESCE(NULLIF($3,''),description),source=COALESCE(NULLIF($4,''),source),
		source_url=COALESCE(NULLIF($5,''),source_url),files=COALESCE($6,files) WHERE id=$1`, id, name, desc, source, sourceURL, files)
	return err
}

// ScheduleRuns lists runs created by a schedule.
func (s *Store) ScheduleRuns(ctx context.Context, scheduleID, limit int) ([]AgentRun, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, runSelect+` WHERE r.schedule_id=$1 ORDER BY r.id DESC LIMIT $2`, scheduleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentRun{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// CancelScheduleRuns cancels pending runs of a schedule.
func (s *Store) CancelScheduleRuns(ctx context.Context, scheduleID int) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE agent_run SET status='canceled',finished_at=now(),lease_expires_at=NULL
		WHERE schedule_id=$1 AND status='queued' AND started_at IS NULL`, scheduleID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// CancelScheduleRun cancels one pending run of a schedule.
func (s *Store) CancelScheduleRun(ctx context.Context, scheduleID, runID int) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE agent_run SET status='canceled',finished_at=now(),lease_expires_at=NULL
		WHERE schedule_id=$1 AND id=$2 AND status='queued' AND started_at IS NULL`, scheduleID, runID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
