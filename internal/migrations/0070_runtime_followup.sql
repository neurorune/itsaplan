-- Repair migration for databases that recorded 0040_runtime_queue.sql before
-- it was extended in place. The migration runner skips an already-recorded
-- file, so columns/tables/indexes/triggers added to 0040 later never reached
-- upgraded databases (fresh databases get them from 0040 directly).
--
-- This file replays the current 0040 content. Every statement is idempotent:
-- CREATE ... IF NOT EXISTS is a no-op on fresh databases, and ADD COLUMN
-- statements are skipped by the migration runner when the column already
-- exists (SQLite has no ADD COLUMN IF NOT EXISTS). The triggers are dropped
-- and recreated so an older trigger body is replaced as well.

CREATE TABLE IF NOT EXISTS notification_delivery (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id      integer REFERENCES project(id) ON DELETE CASCADE,
    user_id         text REFERENCES "user"(id) ON DELETE CASCADE,
    notification_id integer,
    channel         text NOT NULL,
    recipient       text,
    payload         text NOT NULL DEFAULT '{}',
    status          text NOT NULL DEFAULT 'pending',
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_error      text,
    dedupe_key      text,
    completed_at    timestamp,
    created_at      timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- The table may pre-date the completed_at column above (CREATE TABLE IF NOT
-- EXISTS does not add columns to an existing table).
ALTER TABLE notification_delivery ADD COLUMN completed_at timestamp;

CREATE INDEX IF NOT EXISTS notification_delivery_due_idx
    ON notification_delivery(status, next_attempt_at);
CREATE UNIQUE INDEX IF NOT EXISTS notification_delivery_dedupe_uq
    ON notification_delivery(dedupe_key) WHERE dedupe_key IS NOT NULL;

CREATE TABLE IF NOT EXISTS push_subscription (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id         text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    endpoint        text NOT NULL,
    p256dh          text NOT NULL,
    auth            text NOT NULL,
    vapid_public_key text NOT NULL DEFAULT '',
    created_at      timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS push_subscription_endpoint_uq ON push_subscription(endpoint);
CREATE INDEX IF NOT EXISTS push_subscription_user_idx ON push_subscription(user_id, created_at);

CREATE TABLE IF NOT EXISTS import_job_log (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    import_job_id  integer NOT NULL REFERENCES import_job(id) ON DELETE CASCADE,
    level          text NOT NULL DEFAULT 'info',
    message        text NOT NULL,
    line_key       text NOT NULL,
    count          integer NOT NULL DEFAULT 1,
    created_at     timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_at        timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS import_job_log_job_key_uq
    ON import_job_log(import_job_id, line_key);

CREATE TABLE IF NOT EXISTS issue_reminder_log (
    issue_id integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    user_id  text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    kind     text NOT NULL,
    sent_on  date NOT NULL,
    created_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (issue_id, user_id, kind, sent_on)
);

ALTER TABLE notification ADD COLUMN outbox_at timestamp;
ALTER TABLE notification ADD COLUMN telegram_attempts integer NOT NULL DEFAULT 0;
ALTER TABLE notification ADD COLUMN email_sent_at timestamp;
ALTER TABLE notification ADD COLUMN push_sent_at timestamp;

CREATE INDEX IF NOT EXISTS notification_outbox_idx
    ON notification(outbox_at, created_at);
CREATE INDEX IF NOT EXISTS agent_run_lease_idx
    ON agent_run(status, lease_expires_at);
CREATE INDEX IF NOT EXISTS agent_chat_message_queue_idx
    ON agent_chat_message(status, next_attempt_at);

-- Team/project notification provider config (encrypted ciphertext). Kept
-- separate from team settings JSON so secrets never end up in the wrong blob.
CREATE TABLE IF NOT EXISTS team_notification_setting (
    team_id    integer PRIMARY KEY REFERENCES team(id) ON DELETE CASCADE,
    ciphertext text NOT NULL DEFAULT '',
    iv         text NOT NULL DEFAULT '',
    auth_tag   text NOT NULL DEFAULT '',
    updated_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Worker leases and bookkeeping for the queues above.
ALTER TABLE webhook_delivery ADD COLUMN lease_until timestamp;
ALTER TABLE agent_schedule ADD COLUMN lease_until timestamp;
ALTER TABLE agent_schedule ADD COLUMN last_error text;
ALTER TABLE import_job ADD COLUMN lease_expires_at timestamp;
ALTER TABLE import_job ADD COLUMN claimed_at timestamp;
ALTER TABLE import_job ADD COLUMN claimed_by text;

CREATE INDEX IF NOT EXISTS webhook_delivery_lease_idx
    ON webhook_delivery(status, next_attempt_at, lease_until);
CREATE INDEX IF NOT EXISTS agent_schedule_lease_idx
    ON agent_schedule(status, next_run_at, lease_until);
CREATE INDEX IF NOT EXISTS import_job_queue_idx
    ON import_job(status, next_attempt_at, source);

-- Telegram long-poll offset survives restarts. Only the offset is stored, never
-- the bot token.
CREATE TABLE IF NOT EXISTS telegram_bot_state (
    key        text PRIMARY KEY,
    value      text NOT NULL DEFAULT '{}',
    updated_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Federated identities (OIDC/Google). One provider subject maps to one user.
CREATE TABLE IF NOT EXISTS oidc_identity (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    issuer     text NOT NULL,
    subject    text NOT NULL,
    email      text,
    name       text,
    picture    text,
    created_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (issuer, subject)
);
CREATE INDEX IF NOT EXISTS oidc_identity_user_idx ON oidc_identity(user_id);

-- Short-lived OAuth/OIDC authorization state (state, nonce, PKCE verifier). The
-- row is deleted when the callback consumes it.
CREATE TABLE IF NOT EXISTS oauth_state (
    state      text PRIMARY KEY,
    provider   text NOT NULL,
    nonce      text NOT NULL DEFAULT '',
    verifier   text NOT NULL DEFAULT '',
    redirect_to text NOT NULL DEFAULT '',
    link_user_id text REFERENCES "user"(id) ON DELETE CASCADE,
    created_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS oauth_state_created_idx ON oauth_state(created_at);

-- Status/column triggered schedules: when an issue enters a column that has an
-- active schedule, queue a delayed run and cancel not-yet-started runs from the
-- column it left. Dropped first so an older trigger body is replaced too.
DROP TRIGGER IF EXISTS issue_status_schedule_runs_insert;
CREATE TRIGGER issue_status_schedule_runs_insert
AFTER INSERT ON issue
FOR EACH ROW
BEGIN
    INSERT INTO agent_run(agent_id,project_id,issue_id,schedule_id,"trigger",prompt,thread_id,status,next_attempt_at,created_at)
    SELECT sc.agent_id, NEW.project_id, NEW.id, sc.id, 'status',
           'Work item ' || p.key || '-' || NEW.sequence_number || ': "' || NEW.title ||
             '" entered the "' || pc.name || '" status.' ||
             CASE WHEN sc.prompt <> '' THEN char(10) || char(10) || sc.prompt ELSE '' END,
           'schedule:' || sc.id || ':issue:' || NEW.id, 'queued',
           datetime('now', '+' || max(sc.delay_sec, 0) || ' seconds'), CURRENT_TIMESTAMP
      FROM agent_schedule sc
      JOIN project p ON p.id = sc.project_id
      JOIN project_column pc ON pc.id = sc.column_id
     WHERE sc.project_id = NEW.project_id
       AND sc.column_id = NEW.column_id
       AND sc.status = 'active'
       AND sc.type IN ('status','column');
    UPDATE agent_schedule
       SET last_run_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
     WHERE project_id = NEW.project_id
       AND column_id = NEW.column_id
       AND status = 'active'
       AND type IN ('status','column');
END;

DROP TRIGGER IF EXISTS issue_status_schedule_runs_update;
CREATE TRIGGER issue_status_schedule_runs_update
AFTER UPDATE OF column_id ON issue
FOR EACH ROW
WHEN NEW.column_id IS NOT OLD.column_id
BEGIN
    UPDATE agent_run
       SET status = 'canceled', finished_at = CURRENT_TIMESTAMP
     WHERE issue_id = NEW.id
       AND "trigger" IN ('status','column')
       AND status IN ('queued','pending')
       AND attempts = 0
       AND schedule_id IN (SELECT id FROM agent_schedule WHERE column_id IS NOT NEW.column_id);
    INSERT INTO agent_run(agent_id,project_id,issue_id,schedule_id,"trigger",prompt,thread_id,status,next_attempt_at,created_at)
    SELECT sc.agent_id, NEW.project_id, NEW.id, sc.id, 'status',
           'Work item ' || p.key || '-' || NEW.sequence_number || ': "' || NEW.title ||
             '" entered the "' || pc.name || '" status.' ||
             CASE WHEN sc.prompt <> '' THEN char(10) || char(10) || sc.prompt ELSE '' END,
           'schedule:' || sc.id || ':issue:' || NEW.id, 'queued',
           datetime('now', '+' || max(sc.delay_sec, 0) || ' seconds'), CURRENT_TIMESTAMP
      FROM agent_schedule sc
      JOIN project p ON p.id = sc.project_id
      JOIN project_column pc ON pc.id = sc.column_id
     WHERE sc.project_id = NEW.project_id
       AND sc.column_id = NEW.column_id
       AND sc.status = 'active'
       AND sc.type IN ('status','column');
    UPDATE agent_schedule
       SET last_run_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
     WHERE project_id = NEW.project_id
       AND column_id = NEW.column_id
       AND status = 'active'
       AND type IN ('status','column');
END;
