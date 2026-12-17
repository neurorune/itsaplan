package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrStateConflict signals a state transition that is not allowed from the
// resource's current state (for example resuming a completed import job).
var ErrStateConflict = errors.New("state conflict")

// ---------------- notification outbox ----------------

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
	CreatedAt   time.Time
}

// UnprocessedNotifications returns inbox notifications whose outbox fan-out has
// not run yet.
func (s *Store) UnprocessedNotifications(ctx context.Context, limit int) ([]NotificationOutboxSource, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `SELECT n.id, n.user_id, n.project_id, n.issue_id, n.type,
		COALESCE(n.actor_name,''), COALESCE(i.title,''), COALESCE(p.key||'-'||i.sequence_number,''),
		COALESCE(p.name,''), u.email, u.name, n.created_at
		FROM notification n JOIN "user" u ON u.id=n.user_id
		LEFT JOIN issue i ON i.id=n.issue_id
		LEFT JOIN project p ON p.id=n.project_id
		WHERE n.outbox_at IS NULL AND n.created_at > now() - interval '2 days'
		ORDER BY n.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NotificationOutboxSource{}
	for rows.Next() {
		var n NotificationOutboxSource
		if err := rows.Scan(&n.ID, &n.UserID, &n.ProjectID, &n.IssueID, &n.Type, &n.ActorName,
			&n.IssueTitle, &n.IssueKey, &n.ProjectName, &n.UserEmail, &n.UserName, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) MarkNotificationOutboxed(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE notification SET outbox_at=now() WHERE id=$1`, id)
	return err
}

// EnqueueNotificationDelivery adds a row to the delivery outbox. Duplicate
// dedupe_key values are ignored so retries/fan-out races never double-send.
func (s *Store) EnqueueNotificationDelivery(ctx context.Context, projectID *int, userID *string, notificationID *int, channel, recipient string, payload map[string]any, dedupeKey string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO notification_delivery(project_id,user_id,notification_id,channel,recipient,payload,status,next_attempt_at,dedupe_key)
		VALUES($1,$2,$3,$4,NULLIF($5,''),$6,'pending',now(),NULLIF($7,''))
		ON CONFLICT DO NOTHING`, NullInt(projectID), NullStr(userID), NullInt(notificationID), channel, recipient, JSON(payload), dedupeKey)
	return err
}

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

func (s *Store) ClaimDueNotificationDeliveries(ctx context.Context, limit int, lease time.Duration) ([]NotificationDeliveryRow, error) {
	if limit <= 0 {
		limit = 20
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	rows, err := s.Pool.Query(ctx, `WITH due AS (
		SELECT id FROM notification_delivery
		WHERE status='pending' AND next_attempt_at<=now()
		ORDER BY next_attempt_at, id
		FOR UPDATE SKIP LOCKED
		LIMIT $1
	)
	UPDATE notification_delivery d
	SET attempts=d.attempts+1,
		next_attempt_at=now()+make_interval(secs => $2::double precision)
	FROM due WHERE d.id=due.id
	RETURNING d.id,d.project_id,d.user_id,d.notification_id,d.channel,COALESCE(d.recipient,''),d.payload,d.attempts`,
		limit, int(lease.Seconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NotificationDeliveryRow{}
	for rows.Next() {
		var id int64
		var r NotificationDeliveryRow
		if err := rows.Scan(&id, &r.ProjectID, &r.UserID, &r.NotificationID, &r.Channel, &r.Recipient, &r.Payload, &r.Attempts); err != nil {
			return nil, err
		}
		r.ID = int(id)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) FinishNotificationDelivery(ctx context.Context, id int, ok, final bool, retryAt time.Time, errMsg string) error {
	if ok {
		_, err := s.Pool.Exec(ctx, `UPDATE notification_delivery SET status='delivered', completed_at=now(),
			last_error=NULL WHERE id=$1`, id)
		return err
	}
	if final {
		_, err := s.Pool.Exec(ctx, `UPDATE notification_delivery SET status='failed', completed_at=now(),
			last_error=NULLIF($2,'') WHERE id=$1`, id, errMsg)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE notification_delivery SET status='pending', next_attempt_at=$2,
		last_error=NULLIF($3,'') WHERE id=$1`, id, retryAt, errMsg)
	return err
}

// ---------------- issue reminders ----------------

type IssueReminderCandidate struct {
	IssueID    int
	ProjectID  int
	UserID     string
	IssueKey   string
	IssueTitle string
	DueDate    *time.Time
}

func (s *Store) IssueReminderCandidates(ctx context.Context, limit int) ([]IssueReminderCandidate, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, `SELECT i.id, i.project_id, i.assignee_user_id, p.key||'-'||i.sequence_number,
		i.title, i.due_date
		FROM issue i JOIN project p ON p.id=i.project_id JOIN project_column c ON c.id=i.column_id
		WHERE i.assignee_user_id IS NOT NULL AND i.archived_at IS NULL AND i.due_date IS NOT NULL
		  AND i.due_date <= CURRENT_DATE AND c.state_type NOT IN ('completed','canceled')
		ORDER BY i.due_date, i.id LIMIT $1`, limit)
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

// ClaimIssueReminder records that reminder kind was sent to user today. It
// returns false when the log already holds the row.
func (s *Store) ClaimIssueReminder(ctx context.Context, issueID int, userID, kind string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `INSERT INTO issue_reminder_log(issue_id,user_id,kind,sent_on)
		VALUES($1,$2,$3,CURRENT_DATE) ON CONFLICT DO NOTHING`, issueID, userID, kind)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) CreateSystemNotification(ctx context.Context, userID string, projectID, issueID *int, typ, title string) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO notification(user_id,project_id,issue_id,type,actor_name)
		VALUES($1,$2,$3,$4,'System') RETURNING id`, userID, NullInt(projectID), NullInt(issueID), typ).Scan(&id)
	return id, err
}

// ---------------- webhook deliveries ----------------

type ClaimedWebhookDelivery struct {
	ID        int
	WebhookID int
	EventID   string
	EventType string
	Payload   []byte
	Attempts  int
	URL       string
	Secret    string
	IsActive  bool
}

func (s *Store) ClaimDueWebhookDeliveries(ctx context.Context, limit int, lease time.Duration) ([]ClaimedWebhookDelivery, error) {
	if limit <= 0 {
		limit = 20
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	rows, err := s.Pool.Query(ctx, `WITH due AS (
		SELECT id FROM webhook_delivery
		WHERE status='pending' AND next_attempt_at<=now()
		  AND (lease_until IS NULL OR lease_until<now())
		ORDER BY next_attempt_at, id
		FOR UPDATE SKIP LOCKED
		LIMIT $1
	)
	UPDATE webhook_delivery d
	SET attempts=d.attempts+1,
		next_attempt_at=now()+make_interval(secs => $2::double precision),
		lease_until=now()+make_interval(secs => $2::double precision)
	FROM due WHERE d.id=due.id
	RETURNING d.id, d.webhook_id, d.event_id::text, d.event_type, d.payload, d.attempts,
		(SELECT url FROM webhook w WHERE w.id=d.webhook_id),
		(SELECT secret FROM webhook w WHERE w.id=d.webhook_id),
		(SELECT is_active FROM webhook w WHERE w.id=d.webhook_id)`,
		limit, int(lease.Seconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClaimedWebhookDelivery{}
	for rows.Next() {
		var d ClaimedWebhookDelivery
		var id int64
		var url, secret *string
		var active *bool
		if err := rows.Scan(&id, &d.WebhookID, &d.EventID, &d.EventType, &d.Payload, &d.Attempts,
			&url, &secret, &active); err != nil {
			return nil, err
		}
		d.ID = int(id)
		if url != nil {
			d.URL = *url
		}
		if secret != nil {
			d.Secret = *secret
		}
		if active != nil {
			d.IsActive = *active
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) MarkWebhookDeliverySkipped(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE webhook_delivery SET status='failed', last_error='webhook disabled',
		lease_until=NULL, delivered_at=now() WHERE id=$1`, id)
	return err
}

// FinishWebhookDelivery records a delivery outcome and updates the webhook's
// consecutive failure counter / auto-disable state.
func (s *Store) FinishWebhookDelivery(ctx context.Context, id, webhookID int, ok bool, httpStatus int, body, errMsg string, retryAt time.Time, final bool, disableThreshold int) error {
	if disableThreshold <= 0 {
		disableThreshold = 20
	}
	return s.Tx(ctx, func(tx pgxTx) error {
		if ok {
			if _, err := tx.Exec(ctx, `UPDATE webhook_delivery SET status='success', last_error=NULL,
				response_status=NULLIF($2,0), response_body=NULLIF($3,''), delivered_at=now(), lease_until=NULL
				WHERE id=$1`, id, httpStatus, body); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE webhook SET consecutive_failures=0, updated_at=now() WHERE id=$1`, webhookID)
			return err
		}
		status := "pending"
		if final {
			status = "failed"
		}
		if _, err := tx.Exec(ctx, `UPDATE webhook_delivery SET status=$2, next_attempt_at=$3,
			last_error=NULLIF($4,''), response_status=NULLIF($5,0), response_body=NULLIF($6,''),
			delivered_at=CASE WHEN $7 THEN now() ELSE delivered_at END, lease_until=NULL WHERE id=$1`,
			id, status, retryAt, errMsg, httpStatus, body, final); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE webhook SET consecutive_failures=consecutive_failures+1,
			is_active=CASE WHEN consecutive_failures+1 >= $2 THEN false ELSE is_active END,
			updated_at=now() WHERE id=$1`, webhookID, disableThreshold)
		return err
	})
}

func (s *Store) CleanupWebhookDeliveries(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		retentionDays = 30
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM webhook_delivery
		WHERE status IN ('success','delivered','failed')
		  AND COALESCE(delivered_at, created_at) < now() - make_interval(days => $1)`, retentionDays)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// CleanupNotificationDeliveries drops finished outbox rows after the retention
// window so the table does not grow without bound.
func (s *Store) CleanupNotificationDeliveries(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		retentionDays = 30
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM notification_delivery
		WHERE status IN ('delivered','failed')
		  AND COALESCE(completed_at, created_at) < now() - make_interval(days => $1)`, retentionDays)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ReapStaleImportJobs fails jobs whose lease expired after exhausting their
// attempts, so a worker that keeps crashing cannot leave a job stuck forever.
func (s *Store) ReapStaleImportJobs(ctx context.Context, maxAttempts int) (int64, error) {
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	tag, err := s.Pool.Exec(ctx, `UPDATE import_job
		SET status='failed', last_error='import worker stopped responding', lease_expires_at=NULL, updated_at=now()
		WHERE status='pending' AND attempts >= $1
		  AND lease_expires_at IS NOT NULL AND lease_expires_at < now()`, maxAttempts)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ---------------- agent schedules (worker leases) ----------------

func (s *Store) ClaimDueCronSchedules(ctx context.Context, limit int, lease time.Duration) ([]AgentSchedule, error) {
	if limit <= 0 {
		limit = 20
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	rows, err := s.Pool.Query(ctx, `WITH due AS (
		SELECT s.id FROM agent_schedule s JOIN project p ON p.id=s.project_id
		WHERE s.type='cron' AND s.status='active' AND s.next_run_at IS NOT NULL AND s.next_run_at<=now()
		  AND p.archived_at IS NULL AND (s.lease_until IS NULL OR s.lease_until<now())
		ORDER BY s.next_run_at, s.id
		FOR UPDATE OF s SKIP LOCKED
		LIMIT $1
	)
	UPDATE agent_schedule s SET lease_until=now()+make_interval(secs => $2::double precision)
	FROM due WHERE s.id=due.id
	RETURNING s.id,s.agent_id,s.project_id,s.name,s.prompt,s.type,s.cron,s.timezone,s.status,
		s.next_run_at,s.column_id,s.delay_sec,s.options,s.last_run_at,s.created_at`,
		limit, int(lease.Seconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentSchedule{}
	for rows.Next() {
		var sc AgentSchedule
		var options []byte
		if err := rows.Scan(&sc.ID, &sc.AgentID, &sc.ProjectID, &sc.Name, &sc.Prompt, &sc.Type, &sc.Cron,
			&sc.Timezone, &sc.Status, &sc.NextRunAt, &sc.ColumnID, &sc.DelaySec, &options, &sc.LastRunAt, &sc.CreatedAt); err != nil {
			return nil, err
		}
		sc.Options = map[string]any{}
		_ = DecodeJSON(options, &sc.Options)
		out = append(out, sc)
	}
	return out, rows.Err()
}

// EnqueueCronScheduleRun queues one scheduled run (deduped by schedule and
// scheduled_for) and advances the schedule atomically.
func (s *Store) EnqueueCronScheduleRun(ctx context.Context, sc *AgentSchedule, next time.Time, scheduledFor time.Time) error {
	return s.Tx(ctx, func(tx pgxTx) error {
		delay := sc.DelaySec
		if delay < 0 {
			delay = 0
		}
		_, err := tx.Exec(ctx, `INSERT INTO agent_run(agent_id,project_id,schedule_id,trigger,prompt,thread_id,status,scheduled_for,next_attempt_at,created_at)
			SELECT $1,$2,$3,'schedule',$4,'schedule:'||$3,'queued',$5,now()+make_interval(secs => $6::double precision),now()
			WHERE NOT EXISTS (SELECT 1 FROM agent_run WHERE schedule_id=$3 AND scheduled_for=$5)`,
			sc.AgentID, sc.ProjectID, sc.ID, sc.Prompt, scheduledFor, delay)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE agent_schedule SET next_run_at=$2, last_run_at=$3,
			lease_until=NULL, last_error=NULL, updated_at=now() WHERE id=$1`, sc.ID, next, scheduledFor)
		return err
	})
}

func (s *Store) PauseInvalidSchedule(ctx context.Context, id int, errMsg string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_schedule SET status='paused', next_run_at=NULL,
		last_error=NULLIF($2,''), lease_until=NULL, updated_at=now() WHERE id=$1`, id, errMsg)
	return err
}

// FinishOnceSchedule marks a non-cron schedule completed and clears its lease.
func (s *Store) FinishOnceSchedule(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_schedule SET status='completed', next_run_at=NULL,
		last_run_at=now(), lease_until=NULL, updated_at=now() WHERE id=$1`, id)
	return err
}

// ReleaseScheduleLease clears a lease after a crash-free processing pass.
func (s *Store) ReleaseScheduleLease(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_schedule SET lease_until=NULL WHERE id=$1`, id)
	return err
}

// EnqueueRunDelayed inserts a run with an explicit delay without touching
// schedule rows (used for delayed runs).
func (s *Store) EnqueueRunDelayed(ctx context.Context, r *AgentRun, delay time.Duration) error {
	if delay < 0 {
		delay = 0
	}
	if r.ThreadID == "" {
		r.ThreadID = "run-" + time.Now().Format("20060102150405")
	}
	return s.Pool.QueryRow(ctx, `INSERT INTO agent_run(agent_id,project_id,issue_id,schedule_id,trigger,prompt,thread_id,
		status,requested_by_user_id,parent_run_id,root_run_id,document_id,next_attempt_at,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,'queued',$8,$9,$10,$11,now()+make_interval(secs => $12::double precision),now())
		RETURNING id,created_at`,
		r.AgentID, r.ProjectID, r.IssueID, r.ScheduleID, r.Trigger, r.Prompt, r.ThreadID, r.RequestedBy,
		r.ParentRunID, r.RootRunID, r.DocumentID, int(delay.Seconds())).Scan(&r.ID, &r.CreatedAt)
}

// ---------------- import jobs (worker) ----------------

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
	rows, err := s.Pool.Query(ctx, `WITH due AS (
		SELECT id FROM import_job
		WHERE status='pending' AND next_attempt_at<=now() AND source = ANY($3::text[])
		  AND (lease_expires_at IS NULL OR lease_expires_at<now())
		ORDER BY next_attempt_at, id
		FOR UPDATE SKIP LOCKED
		LIMIT $1
	)
	UPDATE import_job j
	SET attempts=j.attempts+1,
		next_attempt_at=now()+make_interval(secs => $2::double precision),
		lease_expires_at=now()+make_interval(secs => $2::double precision),
		claimed_at=now(), last_error=NULL, updated_at=now()
	FROM due WHERE j.id=due.id
	RETURNING j.id,j.project_id,j.source,COALESCE(j.phase,'discover'),j.status,
		COALESCE(j.config,'{}'::jsonb),COALESCE(j.cursor,'{}'::jsonb),j.attempts,COALESCE(j.credential_ciphertext,''),
		j.created_by_user_id`,
		limit, int(lease.Seconds()), sources)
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

func (s *Store) SaveImportJobCursor(ctx context.Context, id int, cursor any, phase string, clearCredential bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET cursor=$2,
		phase=CASE WHEN $3<>'' THEN $3 ELSE phase END,
		attempts=0, next_attempt_at=now(), last_error=NULL, lease_expires_at=NULL, claimed_by=NULL,
		credential_ciphertext=CASE WHEN $4 THEN NULL ELSE credential_ciphertext END, updated_at=now()
		WHERE id=$1`, id, JSON(cursor), phase, clearCredential)
	return err
}

func (s *Store) SaveImportJobSourceProject(ctx context.Context, id int, name, url string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET source_project_name=NULLIF($2,''),
		source_project_url=NULLIF($3,''), updated_at=now() WHERE id=$1`, id, name, url)
	return err
}

func (s *Store) AdvanceImportJobPhase(ctx context.Context, id int, phase string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET phase=$2, attempts=0, next_attempt_at=now(),
		last_error=NULL, lease_expires_at=NULL, updated_at=now() WHERE id=$1`, id, phase)
	return err
}

func (s *Store) CompleteImportJob(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET status='completed', phase='done',
		next_attempt_at=now(), last_error=NULL, credential_ciphertext=NULL, lease_expires_at=NULL, updated_at=now() WHERE id=$1`, id)
	return err
}

func (s *Store) FailImportJob(ctx context.Context, id int, errMsg string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET status='failed', last_error=NULLIF($2,''),
		credential_ciphertext=NULL, lease_expires_at=NULL, updated_at=now() WHERE id=$1`, id, errMsg)
	return err
}

func (s *Store) RetryImportJobLater(ctx context.Context, id int, after time.Duration, errMsg string) error {
	if after < time.Second {
		after = time.Second
	}
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET next_attempt_at=now()+make_interval(secs => $2::double precision),
		last_error=NULLIF($3,''), lease_expires_at=NULL, updated_at=now() WHERE id=$1`,
		id, int(after.Seconds()), errMsg)
	return err
}

func (s *Store) PauseImportJob(ctx context.Context, id int) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE import_job SET status='paused', updated_at=now()
		WHERE id=$1 AND status IN ('pending','running')`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStateConflict
	}
	return nil
}

func (s *Store) ResumeImportJob(ctx context.Context, id int) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE import_job SET status='pending', attempts=0,
		next_attempt_at=CASE WHEN last_error IS NOT NULL AND next_attempt_at > now() THEN next_attempt_at ELSE now() END,
		updated_at=now() WHERE id=$1 AND status='paused'`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStateConflict
	}
	return nil
}

func (s *Store) CancelImportJob(ctx context.Context, id int) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE import_job SET status='failed', last_error='Canceled',
		credential_ciphertext=NULL, updated_at=now() WHERE id=$1 AND status IN ('pending','running','paused')`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStateConflict
	}
	return nil
}

func (s *Store) UpdateImportJobStateSimple(ctx context.Context, id int, phase, status string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET phase=CASE WHEN $2<>'' THEN $2 ELSE phase END,
		status=$3, updated_at=now() WHERE id=$1`, id, phase, status)
	return err
}

// ---------------- telegram bot state ----------------

func (s *Store) TelegramBotOffset(ctx context.Context) int64 {
	var off int64
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE((value->>'offset')::bigint,0) FROM telegram_bot_state WHERE key='update_offset'`).Scan(&off)
	return off
}

func (s *Store) SetTelegramBotOffset(ctx context.Context, offset int64) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO telegram_bot_state(key,value,updated_at) VALUES('update_offset',$1,now())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`, JSON(map[string]any{"offset": offset}))
	return err
}

// ---------------- OIDC identities ----------------

func (s *Store) OIDCIdentityUser(ctx context.Context, issuer, subject string) (string, error) {
	var userID string
	err := s.Pool.QueryRow(ctx, `SELECT user_id FROM oidc_identity WHERE issuer=$1 AND subject=$2`, issuer, subject).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return userID, err
}

func (s *Store) UpsertOIDCIdentity(ctx context.Context, userID, issuer, subject, email, name, picture string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO oidc_identity(user_id,issuer,subject,email,name,picture,created_at,updated_at)
		VALUES($1,$2,$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,''),now(),now())
		ON CONFLICT (issuer,subject) DO UPDATE SET user_id=EXCLUDED.user_id, email=EXCLUDED.email,
		name=EXCLUDED.name, picture=EXCLUDED.picture, updated_at=now()`,
		userID, issuer, subject, email, name, picture)
	return err
}

func (s *Store) OIDCIdentitiesForUser(ctx context.Context, userID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT issuer, subject, email, created_at FROM oidc_identity WHERE user_id=$1 ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var issuer, subject string
		var email *string
		var created time.Time
		if err := rows.Scan(&issuer, &subject, &email, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"providerId": "oidc", "issuer": issuer, "subject": subject, "email": email, "createdAt": created})
	}
	return out, rows.Err()
}

func (s *Store) DeleteOIDCIdentity(ctx context.Context, userID, subject string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM oidc_identity WHERE user_id=$1 AND subject=$2`, userID, subject)
	return err
}
