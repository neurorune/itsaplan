package store

// Runtime queues used by the background worker: notification delivery outbox,
// issue reminders, webhook delivery leases, scheduled agent runs, import jobs,
// Telegram bot state and federated identities. SQLite-only SQL: ? placeholders
// and datetime('now') expressions.

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrStateConflict signals a state transition that is not allowed from the
// resource's current state (for example resuming a completed import job).
var ErrStateConflict = errors.New("state conflict")

// sqlTimestamp renders a time in the canonical SQLite text format so it
// compares correctly with CURRENT_TIMESTAMP / datetime('now').
func sqlTimestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05")
}

func secondsModifier(d time.Duration) string {
	secs := int(d.Seconds())
	if secs < 0 {
		secs = 0
	}
	return fmt.Sprintf("+%d seconds", secs)
}

// ---------------- notification outbox ----------------

// NotificationOutboxSource is one inbox notification awaiting channel fan-out.
type NotificationOutboxSource struct {
	ID          int
	UserID      string
	ProjectID   *int
	IssueID     *int
	Type        string
	ActorName   string
	IssueTitle  string
	IssueKey    string
	ProjectName string
	UserEmail   string
	UserName    string
	FromState   string
	ToState     string
	Emoji       string
	IsAgent     bool
	CreatedAt   time.Time
}

// UnprocessedNotifications returns inbox notifications whose outbox fan-out
// has not run yet.
func (s *Store) UnprocessedNotifications(ctx context.Context, limit int) ([]NotificationOutboxSource, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `SELECT n.id, n.user_id, n.project_id, n.issue_id, n.type,
		COALESCE(n.actor_name,''), COALESCE(i.title,''), COALESCE(p.key||'-'||i.sequence_number,''),
		COALESCE(p.name,''), u.email, u.name, COALESCE(n.from_state,''), COALESCE(n.to_state,''),
		COALESCE(n.reaction_emoji,''), COALESCE(u.is_agent,0), COALESCE(n.created_at,CURRENT_TIMESTAMP)
		FROM notification n JOIN "user" u ON u.id=n.user_id
		LEFT JOIN issue i ON i.id=n.issue_id
		LEFT JOIN project p ON p.id=n.project_id
		WHERE n.outbox_at IS NULL AND n.created_at > datetime('now','-2 days')
		ORDER BY n.id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NotificationOutboxSource{}
	for rows.Next() {
		var n NotificationOutboxSource
		var created any
		if err := rows.Scan(&n.ID, &n.UserID, &n.ProjectID, &n.IssueID, &n.Type, &n.ActorName,
			&n.IssueTitle, &n.IssueKey, &n.ProjectName, &n.UserEmail, &n.UserName, &n.FromState,
			&n.ToState, &n.Emoji, &n.IsAgent, &created); err != nil {
			return nil, err
		}
		if t, ok := created.(time.Time); ok {
			n.CreatedAt = t
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// MarkNotificationOutboxed records that a notification was fanned out.
func (s *Store) MarkNotificationOutboxed(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE notification SET outbox_at=CURRENT_TIMESTAMP WHERE id=?`, id)
	return err
}

// EnqueueNotificationDelivery adds a row to the delivery outbox. Duplicate
// dedupe_key values are ignored so retries and fan-out races never double-send.
func (s *Store) EnqueueNotificationDelivery(ctx context.Context, projectID *int, userID *string, notificationID *int, channel, recipient string, payload map[string]any, dedupeKey string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO notification_delivery(project_id,user_id,notification_id,channel,recipient,payload,status,next_attempt_at,dedupe_key)
		VALUES(?,?,?,?,NULLIF(?,''),?,'pending',CURRENT_TIMESTAMP,NULLIF(?,''))
		ON CONFLICT DO NOTHING`,
		NullInt(projectID), NullStr(userID), NullInt(notificationID), channel, recipient, JSON(payload), dedupeKey)
	return err
}

// NotificationDeliveryRow is one claimed outbox row.
type NotificationDeliveryRow struct {
	ID             int
	ProjectID      *int
	UserID         *string
	NotificationID *int
	Channel        string
	Recipient      string
	Payload        []byte
	Attempts       int
}

// ClaimDueNotificationDeliveries atomically claims due delivery rows by
// pushing their next attempt into the future (the lease).
func (s *Store) ClaimDueNotificationDeliveries(ctx context.Context, limit int, lease time.Duration) ([]NotificationDeliveryRow, error) {
	if limit <= 0 {
		limit = 20
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	rows, err := s.Pool.Query(ctx, `UPDATE notification_delivery
		SET attempts=attempts+1, next_attempt_at=datetime('now', ?)
		WHERE id IN (
			SELECT id FROM notification_delivery
			WHERE status='pending' AND next_attempt_at<=datetime('now')
			ORDER BY next_attempt_at, id LIMIT ?
		)
		RETURNING id,project_id,user_id,notification_id,channel,COALESCE(recipient,''),payload,attempts`,
		secondsModifier(lease), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NotificationDeliveryRow{}
	for rows.Next() {
		var d NotificationDeliveryRow
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.UserID, &d.NotificationID, &d.Channel, &d.Recipient, &d.Payload, &d.Attempts); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// FinishNotificationDelivery records the outcome of one delivery attempt.
func (s *Store) FinishNotificationDelivery(ctx context.Context, id int, ok, final bool, retryAt time.Time, errMsg string) error {
	if ok {
		_, err := s.Pool.Exec(ctx, `UPDATE notification_delivery SET status='delivered',
			completed_at=CURRENT_TIMESTAMP, last_error=NULL WHERE id=?`, id)
		return err
	}
	if final {
		_, err := s.Pool.Exec(ctx, `UPDATE notification_delivery SET status='failed',
			completed_at=CURRENT_TIMESTAMP, last_error=NULLIF(?,'') WHERE id=?`, errMsg, id)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE notification_delivery SET status='pending',
		next_attempt_at=?, last_error=NULLIF(?,'') WHERE id=?`, sqlTimestamp(retryAt), errMsg, id)
	return err
}

// MarkNotificationChannelSent stamps the per-channel timestamp on the inbox
// notification so legacy readers know the channel was delivered.
func (s *Store) MarkNotificationChannelSent(ctx context.Context, notificationID int, channel string) error {
	var q string
	switch channel {
	case "email":
		q = `UPDATE notification SET email_sent_at=CURRENT_TIMESTAMP WHERE id=?`
	case "push":
		q = `UPDATE notification SET push_sent_at=CURRENT_TIMESTAMP WHERE id=?`
	case "telegram":
		q = `UPDATE notification SET telegram_sent_at=CURRENT_TIMESTAMP WHERE id=?`
	default:
		return nil
	}
	_, err := s.Pool.Exec(ctx, q, notificationID)
	return err
}

// DeleteOldNotificationDeliveries prunes delivered/failed outbox rows.
func (s *Store) DeleteOldNotificationDeliveries(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		retentionDays = 30
	}
	res, err := s.Pool.Exec(ctx, `DELETE FROM notification_delivery
		WHERE status IN ('delivered','failed') AND created_at < datetime('now', ?)`,
		fmt.Sprintf("-%d days", retentionDays))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}

// ---------------- issue reminders ----------------

// IssueReminderCandidate is an overdue assigned issue.
type IssueReminderCandidate struct {
	IssueID    int
	ProjectID  int
	UserID     string
	IssueKey   string
	IssueTitle string
	DueDate    *time.Time
}

// IssueReminderCandidates lists overdue issues that are still open.
func (s *Store) IssueReminderCandidates(ctx context.Context, limit int) ([]IssueReminderCandidate, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, `SELECT i.id, i.project_id, i.assignee_user_id, p.key||'-'||i.sequence_number,
		i.title, i.due_date
		FROM issue i JOIN project p ON p.id=i.project_id JOIN project_column c ON c.id=i.column_id
		WHERE i.assignee_user_id IS NOT NULL AND i.archived_at IS NULL AND i.due_date IS NOT NULL
		  AND date(i.due_date) <= date('now') AND c.state_type NOT IN ('completed','canceled')
		ORDER BY i.due_date, i.id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IssueReminderCandidate{}
	for rows.Next() {
		var c IssueReminderCandidate
		if err := rows.Scan(&c.IssueID, &c.ProjectID, &c.UserID, &c.IssueKey, &c.IssueTitle, &c.DueDate); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ClaimIssueReminder records that a reminder was sent today. It returns false
// when the log already holds the row (daily dedupe).
func (s *Store) ClaimIssueReminder(ctx context.Context, issueID int, userID, kind string) (bool, error) {
	res, err := s.Pool.Exec(ctx, `INSERT INTO issue_reminder_log(issue_id,user_id,kind,sent_on)
		VALUES(?,?,?,date('now')) ON CONFLICT DO NOTHING`, issueID, userID, kind)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() > 0, nil
}

// CreateSystemNotification inserts a notification authored by "System".
func (s *Store) CreateSystemNotification(ctx context.Context, userID string, projectID, issueID *int, typ, title string) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO notification(user_id,project_id,workspace_id,issue_id,type,actor_name)
		VALUES(?,?,(SELECT t.workspace_id FROM project p JOIN team t ON t.id=p.team_id WHERE p.id=?),?,?,'System')
		RETURNING id`, userID, NullInt(projectID), NullInt(projectID), NullInt(issueID), typ).Scan(&id)
	return id, err
}

// ---------------- webhook deliveries ----------------

// ClaimedWebhookDelivery is one claimed webhook delivery.
type ClaimedWebhookDelivery struct {
	ID        int
	WebhookID int
	EventID   string
	EventType string
	Payload   []byte
	Attempts  int
}

// ClaimDueWebhookDeliveries atomically claims pending deliveries with a lease.
func (s *Store) ClaimDueWebhookDeliveries(ctx context.Context, limit int, lease time.Duration) ([]ClaimedWebhookDelivery, error) {
	if limit <= 0 {
		limit = 20
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	rows, err := s.Pool.Query(ctx, `UPDATE webhook_delivery
		SET attempts=attempts+1,
			next_attempt_at=datetime('now', ?),
			lease_until=datetime('now', ?)
		WHERE id IN (
			SELECT id FROM webhook_delivery
			WHERE status='pending' AND next_attempt_at<=datetime('now')
			  AND (lease_until IS NULL OR lease_until<datetime('now'))
			ORDER BY next_attempt_at, id LIMIT ?
		)
		RETURNING id,webhook_id,COALESCE(event_id,''),event_type,payload,attempts`,
		secondsModifier(lease), secondsModifier(lease), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClaimedWebhookDelivery{}
	for rows.Next() {
		var d ClaimedWebhookDelivery
		if err := rows.Scan(&d.ID, &d.WebhookID, &d.EventID, &d.EventType, &d.Payload, &d.Attempts); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// MarkWebhookDeliverySkipped fails a delivery whose webhook was disabled.
func (s *Store) MarkWebhookDeliverySkipped(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE webhook_delivery SET status='failed', last_error='webhook disabled',
		lease_until=NULL, response_body=NULL WHERE id=?`, id)
	return err
}

// FinishWebhookDelivery records a delivery outcome and updates the webhook's
// consecutive failure counter / auto-disable state.
func (s *Store) FinishWebhookDelivery(ctx context.Context, id, webhookID int, ok bool, httpStatus int, body, errMsg string, retryAt time.Time, final bool, disableThreshold int) error {
	if disableThreshold <= 0 {
		disableThreshold = 20
	}
	return s.Tx(ctx, func(tx dbTx) error {
		if ok {
			if _, err := tx.Exec(ctx, `UPDATE webhook_delivery SET status='success', last_error=NULL,
				response_status=NULLIF(?,0), response_body=NULLIF(?,''), lease_until=NULL
				WHERE id=?`, httpStatus, body, id); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE webhook SET consecutive_failures=0 WHERE id=?`, webhookID)
			return err
		}
		status := "pending"
		if final {
			status = "failed"
		}
		if _, err := tx.Exec(ctx, `UPDATE webhook_delivery SET status=?, next_attempt_at=?,
			last_error=NULLIF(?,''), response_status=NULLIF(?,0), response_body=NULLIF(?,''),
			lease_until=NULL WHERE id=?`, status, sqlTimestamp(retryAt), errMsg, httpStatus, body, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE webhook SET consecutive_failures=consecutive_failures+1,
			is_active=CASE WHEN consecutive_failures+1 >= ? THEN 0 ELSE is_active END
			WHERE id=?`, disableThreshold, webhookID)
		return err
	})
}

// CleanupWebhookDeliveries removes old finished deliveries.
func (s *Store) CleanupWebhookDeliveries(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		retentionDays = 30
	}
	res, err := s.Pool.Exec(ctx, `DELETE FROM webhook_delivery
		WHERE status IN ('success','delivered','failed') AND created_at < datetime('now', ?)`,
		fmt.Sprintf("-%d days", retentionDays))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}

// ---------------- agent schedules (worker leases) ----------------

// ClaimDueCronSchedules atomically leases due cron schedules.
func (s *Store) ClaimDueCronSchedules(ctx context.Context, limit int, lease time.Duration) ([]AgentSchedule, error) {
	if limit <= 0 {
		limit = 20
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	rows, err := s.Pool.Query(ctx, `UPDATE agent_schedule
		SET lease_until=datetime('now', ?)
		WHERE id IN (
			SELECT sc.id FROM agent_schedule sc JOIN project p ON p.id=sc.project_id
			WHERE sc.type='cron' AND sc.status='active' AND sc.next_run_at IS NOT NULL
			  AND sc.next_run_at<=datetime('now') AND p.archived_at IS NULL
			  AND (sc.lease_until IS NULL OR sc.lease_until<datetime('now'))
			ORDER BY sc.next_run_at, sc.id LIMIT ?
		)
		RETURNING id`, secondsModifier(lease), limit)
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
	out := []AgentSchedule{}
	for _, id := range ids {
		sc, err := s.scheduleByID(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *sc)
	}
	return out, nil
}

// scheduleByID loads the worker-facing columns of one schedule.
func (s *Store) scheduleByID(ctx context.Context, id int) (*AgentSchedule, error) {
	var sc AgentSchedule
	var options []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,agent_id,project_id,name,prompt,type,cron,timezone,status,next_run_at,
		column_id,delay_sec,options,last_run_at,created_at FROM agent_schedule WHERE id=?`, id).
		Scan(&sc.ID, &sc.AgentID, &sc.ProjectID, &sc.Name, &sc.Prompt, &sc.Type, &sc.Cron, &sc.Timezone,
			&sc.Status, &sc.NextRunAt, &sc.ColumnID, &sc.DelaySec, &options, &sc.LastRunAt, &sc.CreatedAt)
	if err != nil {
		return nil, err
	}
	sc.Options = map[string]any{}
	_ = DecodeJSON(options, &sc.Options)
	return &sc, nil
}

// EnqueueCronScheduleRun queues one scheduled run (deduped by schedule and
// scheduled_for) and advances the schedule atomically.
func (s *Store) EnqueueCronScheduleRun(ctx context.Context, sc *AgentSchedule, next, scheduledFor time.Time) error {
	return s.Tx(ctx, func(tx dbTx) error {
		delay := sc.DelaySec
		if delay < 0 {
			delay = 0
		}
		thread := fmt.Sprintf("schedule:%d", sc.ID)
		scheduled := sqlTimestamp(scheduledFor)
		_, err := tx.Exec(ctx, `INSERT INTO agent_run(agent_id,project_id,schedule_id,"trigger",prompt,thread_id,status,scheduled_for,next_attempt_at,created_at)
			SELECT ?,?,?,'schedule',?,?,'queued',?,datetime('now', ?),datetime('now')
			WHERE NOT EXISTS (SELECT 1 FROM agent_run WHERE schedule_id=? AND scheduled_for=?)`,
			sc.AgentID, sc.ProjectID, sc.ID, sc.Prompt, thread, scheduled, secondsModifier(time.Duration(delay)*time.Second), sc.ID, scheduled)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE agent_schedule SET next_run_at=?, last_run_at=?,
			lease_until=NULL, last_error=NULL, updated_at=datetime('now') WHERE id=?`,
			sqlTimestamp(next), scheduled, sc.ID)
		return err
	})
}

// PauseInvalidSchedule stops an active schedule whose cron cannot be parsed.
func (s *Store) PauseInvalidSchedule(ctx context.Context, id int, errMsg string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_schedule SET status='paused', next_run_at=NULL,
		last_error=NULLIF(?,''), lease_until=NULL, updated_at=datetime('now') WHERE id=?`, errMsg, id)
	return err
}

// FinishOnceSchedule marks a non-cron schedule completed and clears its lease.
func (s *Store) FinishOnceSchedule(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_schedule SET status='completed', next_run_at=NULL,
		last_run_at=datetime('now'), lease_until=NULL, updated_at=datetime('now') WHERE id=?`, id)
	return err
}

// ReleaseScheduleLease clears a lease after a crash-free processing pass.
func (s *Store) ReleaseScheduleLease(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_schedule SET lease_until=NULL WHERE id=?`, id)
	return err
}

// ReclaimStaleScheduleLeases releases leases left behind by a crashed worker.
func (s *Store) ReclaimStaleScheduleLeases(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_schedule SET lease_until=NULL
		WHERE lease_until IS NOT NULL AND lease_until<datetime('now')`)
	return err
}

// ---------------- import jobs (worker) ----------------

// ImportJobClaim is one leased import job.
type ImportJobClaim struct {
	ID               int
	ProjectID        int
	Source           string
	Phase            string
	Status           string
	Config           []byte
	Cursor           []byte
	Attempts         int
	CredentialCipher string
	CreatedByUserID  *string
}

// ClaimDueImportJobs atomically leases pending import jobs for the given
// sources. Stale leases are reclaimed by the same statement.
func (s *Store) ClaimDueImportJobs(ctx context.Context, limit int, lease time.Duration, sources []string) ([]ImportJobClaim, error) {
	if limit <= 0 {
		limit = 1
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	if len(sources) == 0 {
		return nil, nil
	}
	// Recover jobs abandoned by a crashed worker: a running job whose lease
	// expired goes back to the pending queue instead of staying stuck.
	if _, err := s.Pool.Exec(ctx, `UPDATE import_job
		SET status='pending', claimed_by=NULL, lease_expires_at=NULL, updated_at=CURRENT_TIMESTAMP
		WHERE status='running' AND (lease_expires_at IS NULL OR lease_expires_at<datetime('now'))`); err != nil {
		return nil, err
	}
	placeholders := ""
	args := []any{secondsModifier(lease), secondsModifier(lease)}
	for i, src := range sources {
		if i > 0 {
			placeholders += ","
		}
		placeholders += "?"
		args = append(args, src)
	}
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, `UPDATE import_job
		SET attempts=attempts+1,
			next_attempt_at=datetime('now', ?),
			lease_expires_at=datetime('now', ?),
			claimed_at=datetime('now'), last_error=NULL, updated_at=datetime('now')
		WHERE id IN (
			SELECT id FROM import_job
			WHERE status='pending' AND next_attempt_at<=datetime('now')
			  AND source IN (`+placeholders+`)
			  AND (lease_expires_at IS NULL OR lease_expires_at<datetime('now'))
			ORDER BY next_attempt_at, id LIMIT ?
		)
		RETURNING id,project_id,source,COALESCE(phase,'pending'),status,
			COALESCE(config,'{}'),COALESCE(cursor,'{}'),attempts,
			COALESCE(credential_ciphertext,''),created_by_user_id`,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ImportJobClaim{}
	for rows.Next() {
		var j ImportJobClaim
		if err := rows.Scan(&j.ID, &j.ProjectID, &j.Source, &j.Phase, &j.Status, &j.Config, &j.Cursor,
			&j.Attempts, &j.CredentialCipher, &j.CreatedByUserID); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// SaveImportJobCursor stores progress and releases the job lease.
func (s *Store) SaveImportJobCursor(ctx context.Context, id int, cursor any, phase string, clearCredential bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET cursor=?,
		phase=CASE WHEN ?<>'' THEN ? ELSE phase END,
		attempts=0, next_attempt_at=CURRENT_TIMESTAMP, last_error=NULL, lease_expires_at=NULL,
		claimed_by=NULL, credential_ciphertext=CASE WHEN ? THEN NULL ELSE credential_ciphertext END,
		updated_at=CURRENT_TIMESTAMP WHERE id=?`, JSON(cursor), phase, phase, clearCredential, id)
	return err
}

// SaveImportJobSourceProject records the source project name/url.
func (s *Store) SaveImportJobSourceProject(ctx context.Context, id int, name, url string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET source_project_name=NULLIF(?,''),
		source_project_url=NULLIF(?,''), updated_at=CURRENT_TIMESTAMP WHERE id=?`, name, url, id)
	return err
}

// AdvanceImportJobPhase moves a job to a new phase and releases its lease.
func (s *Store) AdvanceImportJobPhase(ctx context.Context, id int, phase string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET phase=?, attempts=0, next_attempt_at=CURRENT_TIMESTAMP,
		last_error=NULL, lease_expires_at=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?`, phase, id)
	return err
}

// CompleteImportJob marks a job done and wipes its credential.
func (s *Store) CompleteImportJob(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET status='completed', phase='done',
		next_attempt_at=CURRENT_TIMESTAMP, last_error=NULL, credential_ciphertext=NULL,
		lease_expires_at=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?`, id)
	return err
}

// FailImportJob marks a job failed and wipes its credential.
func (s *Store) FailImportJob(ctx context.Context, id int, errMsg string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET status='failed', last_error=NULLIF(?,''),
		credential_ciphertext=NULL, lease_expires_at=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?`, errMsg, id)
	return err
}

// RetryImportJobLater requeues a job with a backoff.
func (s *Store) RetryImportJobLater(ctx context.Context, id int, after time.Duration, errMsg string) error {
	if after < time.Second {
		after = time.Second
	}
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET next_attempt_at=datetime('now', ?),
		last_error=NULLIF(?,''), lease_expires_at=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		secondsModifier(after), errMsg, id)
	return err
}

// PauseImportJob pauses a pending or running job.
func (s *Store) PauseImportJob(ctx context.Context, id int) error {
	res, err := s.Pool.Exec(ctx, `UPDATE import_job SET status='paused', updated_at=CURRENT_TIMESTAMP
		WHERE id=? AND status IN ('pending','running')`, id)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrStateConflict
	}
	return nil
}

// ResumeImportJob requeues a paused job.
func (s *Store) ResumeImportJob(ctx context.Context, id int) error {
	res, err := s.Pool.Exec(ctx, `UPDATE import_job SET status='pending', attempts=0,
		next_attempt_at=CURRENT_TIMESTAMP, last_error=NULL, lease_expires_at=NULL,
		claimed_by=NULL, updated_at=CURRENT_TIMESTAMP
		WHERE id=? AND status NOT IN ('completed','canceled')`, id)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrStateConflict
	}
	return nil
}

// CancelImportJob cancels a job in any non-terminal state and drops its
// stored credential so a canceled job can never be resumed by a lease.
func (s *Store) CancelImportJob(ctx context.Context, id int) error {
	res, err := s.Pool.Exec(ctx, `UPDATE import_job SET status='canceled', last_error=NULL,
		credential_ciphertext=NULL, credential_iv=NULL, credential_auth_tag=NULL,
		lease_expires_at=NULL, claimed_by=NULL, updated_at=CURRENT_TIMESTAMP
		WHERE id=? AND status NOT IN ('completed','canceled')`, id)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrStateConflict
	}
	return nil
}

// ImportJobStatus returns the current status/phase for pause/cancel checks.
func (s *Store) ImportJobStatus(ctx context.Context, id int) (string, string, error) {
	var status, phase string
	err := s.Pool.QueryRow(ctx, `SELECT status,COALESCE(phase,'pending') FROM import_job WHERE id=?`, id).Scan(&status, &phase)
	return status, phase, err
}

// ReleaseImportLease drops a lease after a paused/canceled job without
// changing its status.
func (s *Store) ReleaseImportLease(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET lease_expires_at=NULL, claimed_by=NULL,
		updated_at=CURRENT_TIMESTAMP WHERE id=?`, id)
	return err
}

// ImportRecordLocalID returns the local entity id already imported for a
// source record, or nil.
func (s *Store) ImportRecordLocalID(ctx context.Context, jobID int, sourceType, sourceID string) (*int, error) {
	var localID *int
	err := s.Pool.QueryRow(ctx, `SELECT local_id FROM import_record
		WHERE import_job_id=? AND source_entity_type=? AND source_id=?`, jobID, sourceType, sourceID).Scan(&localID)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return localID, nil
}

// ---------------- telegram bot state ----------------

// TelegramBotOffset returns the persisted long-poll offset.
func (s *Store) TelegramBotOffset(ctx context.Context) int64 {
	var off int64
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(CAST(json_extract(CAST(value AS text),'$.offset') AS integer),0)
		FROM telegram_bot_state WHERE key='update_offset'`).Scan(&off)
	return off
}

// SetTelegramBotOffset persists the long-poll offset (never the token).
func (s *Store) SetTelegramBotOffset(ctx context.Context, offset int64) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO telegram_bot_state(key,value,updated_at) VALUES('update_offset',?,CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=CURRENT_TIMESTAMP`,
		JSON(map[string]any{"offset": offset}))
	return err
}

// ---------------- federated identities ----------------

// OIDCIdentityUser maps an issuer/subject pair to a local user id.
func (s *Store) OIDCIdentityUser(ctx context.Context, issuer, subject string) (string, error) {
	var userID string
	err := s.Pool.QueryRow(ctx, `SELECT user_id FROM oidc_identity WHERE issuer=? AND subject=?`, issuer, subject).Scan(&userID)
	if err != nil {
		if IsNotFound(err) {
			return "", ErrNotFound
		}
		return "", err
	}
	return userID, nil
}

// UpsertOIDCIdentity links a provider subject to a user.
func (s *Store) UpsertOIDCIdentity(ctx context.Context, userID, issuer, subject, email, name, picture string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO oidc_identity(user_id,issuer,subject,email,name,picture,created_at,updated_at)
		VALUES(?,?,?,NULLIF(?,''),NULLIF(?,''),NULLIF(?,''),CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
		ON CONFLICT(issuer,subject) DO UPDATE SET user_id=excluded.user_id, email=excluded.email,
		name=excluded.name, picture=excluded.picture, updated_at=CURRENT_TIMESTAMP`,
		userID, issuer, subject, email, name, picture)
	return err
}

// OIDCIdentitiesForUser lists a user's linked provider identities.
func (s *Store) OIDCIdentitiesForUser(ctx context.Context, userID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT issuer, subject, email, created_at FROM oidc_identity WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var issuer, subject string
		var email *string
		var created any
		if err := rows.Scan(&issuer, &subject, &email, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"providerId": "oidc", "issuer": issuer, "subject": subject,
			"email": email, "createdAt": created})
	}
	return out, rows.Err()
}

// DeleteOIDCIdentity unlinks one provider identity from a user.
func (s *Store) DeleteOIDCIdentity(ctx context.Context, userID, subject string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM oidc_identity WHERE user_id=? AND subject=?`, userID, subject)
	return err
}

// OAuthState is a pending authorization-code flow.
type OAuthState struct {
	State      string
	Provider   string
	Nonce      string
	Verifier   string
	RedirectTo string
	LinkUserID *string
}

// SaveOAuthState stores a short-lived state row, pruning old ones.
func (s *Store) SaveOAuthState(ctx context.Context, st OAuthState) error {
	if _, err := s.Pool.Exec(ctx, `DELETE FROM oauth_state WHERE created_at < datetime('now','-1 hour')`); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO oauth_state(state,provider,nonce,verifier,redirect_to,link_user_id,created_at)
		VALUES(?,?,?,?,?,?,CURRENT_TIMESTAMP)`, st.State, st.Provider, st.Nonce, st.Verifier,
		st.RedirectTo, NullStr(st.LinkUserID))
	return err
}

// ConsumeOAuthState atomically reads and deletes a state row.
func (s *Store) ConsumeOAuthState(ctx context.Context, state string) (*OAuthState, error) {
	var st OAuthState
	err := s.Pool.QueryRow(ctx, `DELETE FROM oauth_state WHERE state=?
		AND created_at > datetime('now','-30 minutes')
		RETURNING state,provider,nonce,verifier,redirect_to,link_user_id`, state).
		Scan(&st.State, &st.Provider, &st.Nonce, &st.Verifier, &st.RedirectTo, &st.LinkUserID)
	if err != nil {
		if IsNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &st, nil
}

// ---------------- push subscriptions (worker) ----------------

// PushSubscriptionByID loads one browser push subscription for delivery.
func (s *Store) PushSubscriptionByID(ctx context.Context, id int) (map[string]any, error) {
	var endpoint, p256dh, authKey, vapid string
	err := s.Pool.QueryRow(ctx, `SELECT endpoint,p256dh,auth,vapid_public_key FROM push_subscription WHERE id=?`, id).
		Scan(&endpoint, &p256dh, &authKey, &vapid)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "endpoint": endpoint, "p256dh": p256dh,
		"auth": authKey, "vapidPublicKey": vapid}, nil
}

// DeletePushSubscriptionByIDGlobal removes a dead endpoint (HTTP 404/410).
func (s *Store) DeletePushSubscriptionByIDGlobal(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM push_subscription WHERE id=?`, id)
	return err
}
