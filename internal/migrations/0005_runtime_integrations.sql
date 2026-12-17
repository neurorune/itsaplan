-- Backend C parity: runtime queues, SCIM, platform accounts, git integration,
-- imports, OIDC identities and webhook leases. PostgreSQL-native types.

-- SCIM external identity on accounts.
ALTER TABLE "user" ADD COLUMN IF NOT EXISTS external_id text;
CREATE INDEX IF NOT EXISTS user_external_id_idx ON "user"(external_id) WHERE external_id IS NOT NULL;

-- Account notification preferences (kept alongside user_preference JSON).
ALTER TABLE user_preference ADD COLUMN IF NOT EXISTS notifications jsonb NOT NULL DEFAULT '{}'::jsonb;

-- Generic OIDC identity linking (issuer + subject -> local user).
CREATE TABLE IF NOT EXISTS oidc_identity (
    id         bigserial PRIMARY KEY,
    user_id    text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    issuer     text NOT NULL,
    subject    text NOT NULL,
    email      text,
    name       text,
    picture    text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject)
);
CREATE INDEX IF NOT EXISTS oidc_identity_user_idx ON oidc_identity(user_id);

-- Short-lived OIDC authorization requests (state, nonce, PKCE verifier and the
-- post-login redirect). Rows are single-use and deleted by the callback.
CREATE TABLE IF NOT EXISTS oidc_auth_state (
    state         text PRIMARY KEY,
    nonce         text NOT NULL DEFAULT '',
    code_verifier text,
    redirect_to   text,
    link_user_id  text REFERENCES "user"(id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS oidc_auth_state_expires_idx ON oidc_auth_state(expires_at);

-- SCIM provisioned groups and mappings.
CREATE TABLE IF NOT EXISTS scim_group (
    id           text PRIMARY KEY,
    workspace_id integer REFERENCES workspace(id) ON DELETE CASCADE,
    external_id  text,
    display_name text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS scim_group_workspace_idx ON scim_group(workspace_id);
CREATE TABLE IF NOT EXISTS scim_group_member (
    group_id text NOT NULL REFERENCES scim_group(id) ON DELETE CASCADE,
    user_id  text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX IF NOT EXISTS scim_group_member_user_idx ON scim_group_member(user_id);
CREATE TABLE IF NOT EXISTS scim_group_mapping (
    group_id   text PRIMARY KEY REFERENCES scim_group(id) ON DELETE CASCADE,
    mapping    jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Slack / Discord account linking and workspace provider settings.
CREATE TABLE IF NOT EXISTS slack_link_request (
    state         text PRIMARY KEY,
    user_id       text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    slack_team_id text NOT NULL,
    expires_at    timestamptz NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS user_slack_account (
    slack_team_id text NOT NULL,
    user_id       text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    slack_user_id text NOT NULL DEFAULT '',
    name          text,
    linked_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (slack_team_id, user_id)
);
CREATE TABLE IF NOT EXISTS workspace_slack_setting (
    workspace_id    integer PRIMARY KEY REFERENCES workspace(id) ON DELETE CASCADE,
    enabled         boolean NOT NULL DEFAULT false,
    own             boolean NOT NULL DEFAULT false,
    bot_token       text NOT NULL DEFAULT '',
    client_id       text NOT NULL DEFAULT '',
    client_secret   text NOT NULL DEFAULT '',
    slack_team_id   text NOT NULL DEFAULT '',
    slack_team_name text NOT NULL DEFAULT '',
    updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS discord_link_request (
    state      text PRIMARY KEY,
    user_id    text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE user_discord_account ADD COLUMN IF NOT EXISTS name text;
ALTER TABLE user_discord_account ADD COLUMN IF NOT EXISTS linked_at timestamptz;
ALTER TABLE user_discord_account ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
CREATE TABLE IF NOT EXISTS workspace_discord_setting (
    workspace_id     integer PRIMARY KEY REFERENCES workspace(id) ON DELETE CASCADE,
    enabled          boolean NOT NULL DEFAULT false,
    own              boolean NOT NULL DEFAULT false,
    bot_token        text NOT NULL DEFAULT '',
    client_secret    text NOT NULL DEFAULT '',
    application_id   text NOT NULL DEFAULT '',
    application_name text NOT NULL DEFAULT '',
    updated_at       timestamptz NOT NULL DEFAULT now()
);

-- Telegram bot state (update offset, command registration metadata).
CREATE TABLE IF NOT EXISTS telegram_bot_state (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Web Push subscriptions.
CREATE TABLE IF NOT EXISTS push_subscription (
    id               bigserial PRIMARY KEY,
    user_id          text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    endpoint         text NOT NULL,
    p256dh           text NOT NULL,
    auth             text NOT NULL,
    vapid_public_key text NOT NULL DEFAULT '',
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS push_subscription_endpoint_uq ON push_subscription(endpoint);
CREATE INDEX IF NOT EXISTS push_subscription_user_idx ON push_subscription(user_id, created_at DESC);

-- Notification delivery outbox.
CREATE TABLE IF NOT EXISTS notification_delivery (
    id              bigserial PRIMARY KEY,
    project_id      integer REFERENCES project(id) ON DELETE CASCADE,
    user_id         text REFERENCES "user"(id) ON DELETE CASCADE,
    notification_id integer REFERENCES notification(id) ON DELETE SET NULL,
    channel         text NOT NULL,
    recipient       text,
    payload         jsonb NOT NULL DEFAULT '{}'::jsonb,
    status          text NOT NULL DEFAULT 'pending',
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text,
    dedupe_key      text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    completed_at    timestamptz
);
CREATE INDEX IF NOT EXISTS notification_delivery_due_idx ON notification_delivery(status, next_attempt_at);
CREATE UNIQUE INDEX IF NOT EXISTS notification_delivery_dedupe_uq ON notification_delivery(dedupe_key) WHERE dedupe_key IS NOT NULL;

-- Notification outbox/state columns used by the worker and inbox.
ALTER TABLE notification ADD COLUMN IF NOT EXISTS outbox_at timestamptz;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS telegram_attempts integer NOT NULL DEFAULT 0;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS telegram_sent_at timestamptz;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS email_sent_at timestamptz;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS push_sent_at timestamptz;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS workspace_id integer;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS from_state text;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS to_state text;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS join_request_id integer;
UPDATE notification SET workspace_id = (
    SELECT t.workspace_id FROM project p JOIN team t ON t.id=p.team_id WHERE p.id=notification.project_id
) WHERE workspace_id IS NULL AND project_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS notification_outbox_idx ON notification(outbox_at, created_at);

-- Imports: logs, source-id mapping and CSV issue imports.
ALTER TABLE import_job ADD COLUMN IF NOT EXISTS credential_ciphertext text;
ALTER TABLE import_job ADD COLUMN IF NOT EXISTS claimed_by text;
ALTER TABLE import_job ADD COLUMN IF NOT EXISTS claimed_at timestamptz;
ALTER TABLE import_job ADD COLUMN IF NOT EXISTS lease_expires_at timestamptz;
CREATE TABLE IF NOT EXISTS import_job_log (
    id            bigserial PRIMARY KEY,
    import_job_id integer NOT NULL REFERENCES import_job(id) ON DELETE CASCADE,
    level         text NOT NULL DEFAULT 'info',
    message       text NOT NULL,
    line_key      text NOT NULL,
    count         integer NOT NULL DEFAULT 1,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS import_job_log_job_key_uq ON import_job_log(import_job_id, line_key);
CREATE TABLE IF NOT EXISTS import_record (
    id                 bigserial PRIMARY KEY,
    import_job_id      integer NOT NULL REFERENCES import_job(id) ON DELETE CASCADE,
    source_entity_type text NOT NULL,
    source_id          text NOT NULL,
    source_display_id  text,
    local_entity_type  text,
    local_id           integer,
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS import_record_job_source_uq ON import_record(import_job_id, source_entity_type, source_id);
CREATE TABLE IF NOT EXISTS issue_import (
    id                 bigserial PRIMARY KEY,
    project_id         integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    created_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    filename           text NOT NULL DEFAULT '',
    column_mapping     jsonb NOT NULL DEFAULT '{}'::jsonb,
    defaults           jsonb NOT NULL DEFAULT '{}'::jsonb,
    status             text NOT NULL DEFAULT 'pending',
    total_rows         integer NOT NULL DEFAULT 0,
    imported_rows      integer NOT NULL DEFAULT 0,
    failed_rows        integer NOT NULL DEFAULT 0,
    last_error         text,
    result             jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS issue_import_project_idx ON issue_import(project_id, id DESC);

-- Daily dedupe for issue reminders.
CREATE TABLE IF NOT EXISTS issue_reminder_log (
    issue_id   integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    user_id    text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    kind       text NOT NULL,
    sent_on    date NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (issue_id, user_id, kind, sent_on)
);

-- Webhook delivery leases and cleanup.
ALTER TABLE webhook ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE webhook_delivery ADD COLUMN IF NOT EXISTS lease_until timestamptz;
ALTER TABLE webhook_delivery ADD COLUMN IF NOT EXISTS delivered_at timestamptz;
CREATE INDEX IF NOT EXISTS webhook_delivery_due_idx ON webhook_delivery(status, next_attempt_at);
CREATE INDEX IF NOT EXISTS webhook_delivery_lease_idx ON webhook_delivery(status, lease_until);

-- Schedule worker bookkeeping columns (route/API parity lives elsewhere).
ALTER TABLE agent_schedule ADD COLUMN IF NOT EXISTS last_error text;
ALTER TABLE agent_schedule ADD COLUMN IF NOT EXISTS lease_until timestamptz;

-- Git provider connections, managed repositories, dev links and webhook dedupe.
ALTER TABLE git_provider_connection ADD COLUMN IF NOT EXISTS account_login text NOT NULL DEFAULT '';
ALTER TABLE git_provider_connection ADD COLUMN IF NOT EXISTS account_name text;
ALTER TABLE git_provider_connection ADD COLUMN IF NOT EXISTS account_id text;
ALTER TABLE git_provider_connection ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS connection_id integer REFERENCES git_provider_connection(id) ON DELETE SET NULL;
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS full_name text NOT NULL DEFAULT '';
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS external_id text;
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS web_url text NOT NULL DEFAULT '';
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'connected';
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS last_error text;
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS issue_sync text NOT NULL DEFAULT 'off';
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS issue_column_id integer REFERENCES project_column(id) ON DELETE SET NULL;
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS issue_comments boolean NOT NULL DEFAULT false;
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS issue_comments_push boolean NOT NULL DEFAULT false;
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS label_mappings jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE git_repository ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
UPDATE git_repository
   SET full_name = CASE
       WHEN owner_name <> '' AND repo_name <> '' THEN owner_name || '/' || repo_name
       WHEN repo_name <> '' THEN repo_name
       ELSE full_name END
 WHERE full_name = '';
CREATE UNIQUE INDEX IF NOT EXISTS git_repository_project_fullname_uq
    ON git_repository(project_id, lower(full_name)) WHERE full_name <> '';

ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'pull_request';
ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS draft boolean NOT NULL DEFAULT false;
ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS source_branch text;
ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS target_branch text NOT NULL DEFAULT '';
ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS head_sha text;
ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS pipeline_status text;
ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS pipeline_url text;
ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS check_status text;
ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS checks jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS external_key text;
ALTER TABLE git_issue_link ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
CREATE INDEX IF NOT EXISTS git_issue_link_issue_idx ON git_issue_link(issue_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS git_webhook_delivery (
    project_id  integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    delivery_id text NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, delivery_id)
);

-- Per-user git host accounts gain richer fields. SQLite uses rowid; Postgres
-- keeps user_id as the key and exposes id for route compatibility.
ALTER TABLE user_git_account ADD COLUMN IF NOT EXISTS id bigint;
CREATE SEQUENCE IF NOT EXISTS user_git_account_id_seq;
UPDATE user_git_account SET id = nextval('user_git_account_id_seq') WHERE id IS NULL;
SELECT setval('user_git_account_id_seq', COALESCE((SELECT max(id) FROM user_git_account), 1), true);
ALTER TABLE user_git_account ALTER COLUMN id SET DEFAULT nextval('user_git_account_id_seq');
CREATE UNIQUE INDEX IF NOT EXISTS user_git_account_id_uq ON user_git_account(id) WHERE id IS NOT NULL;
ALTER TABLE user_git_account ADD COLUMN IF NOT EXISTS base_url text NOT NULL DEFAULT 'https://github.com';
ALTER TABLE user_git_account ADD COLUMN IF NOT EXISTS account_login text NOT NULL DEFAULT '';
ALTER TABLE user_git_account ADD COLUMN IF NOT EXISTS account_name text;
ALTER TABLE user_git_account ADD COLUMN IF NOT EXISTS account_id text;
ALTER TABLE user_git_account ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();

-- Status-triggered agent schedules: when an issue enters a column with active
-- status schedules, queue a delayed run (and cancel pending runs from the
-- column the issue left). Kept in the database so every issue write path is
-- covered without duplicating hooks in the API/store layers.
CREATE OR REPLACE FUNCTION itsaplan_queue_status_schedule_runs() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        UPDATE agent_run r
           SET status='canceled', execution_started_at=NULL, finished_at=now()
         WHERE r.issue_id = NEW.id
           AND r.trigger IN ('status','column')
           AND r.status IN ('queued','pending')
           AND r.attempts = 0
           AND r.schedule_id IN (
               SELECT sc.id FROM agent_schedule sc
                WHERE sc.column_id IS DISTINCT FROM NEW.column_id
           );
    END IF;

    INSERT INTO agent_run(agent_id,project_id,issue_id,schedule_id,trigger,prompt,thread_id,status,next_attempt_at,created_at)
    SELECT sc.agent_id, NEW.project_id, NEW.id, sc.id,
           'status',
           'Work item ' || p.key || '-' || NEW.sequence_number || ': "' || NEW.title ||
             '" entered the "' || pc.name || '" status.' ||
             CASE WHEN sc.prompt <> '' THEN E'\n\n' || sc.prompt ELSE '' END,
           'schedule:' || sc.id || ':issue:' || NEW.id,
           'queued',
           now() + make_interval(secs => GREATEST(sc.delay_sec, 0)::double precision),
           now()
      FROM agent_schedule sc
      JOIN project p ON p.id = sc.project_id
      JOIN project_column pc ON pc.id = sc.column_id
     WHERE sc.project_id = NEW.project_id
       AND sc.column_id = NEW.column_id
       AND sc.status = 'active'
       AND sc.type IN ('status','column')
       AND NOT EXISTS (
           SELECT 1 FROM agent_run r
            WHERE r.schedule_id = sc.id
              AND r.issue_id = NEW.id
              AND r.status IN ('queued','pending')
       );

    IF FOUND THEN
        UPDATE agent_schedule sc
           SET last_run_at = now(), updated_at = now()
         WHERE sc.project_id = NEW.project_id
           AND sc.column_id = NEW.column_id
           AND sc.status = 'active'
           AND sc.type IN ('status','column');
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS issue_status_schedule_runs_insert ON issue;
CREATE TRIGGER issue_status_schedule_runs_insert
AFTER INSERT ON issue
FOR EACH ROW
EXECUTE FUNCTION itsaplan_queue_status_schedule_runs();

DROP TRIGGER IF EXISTS issue_status_schedule_runs_update ON issue;
CREATE TRIGGER issue_status_schedule_runs_update
AFTER UPDATE OF column_id ON issue
FOR EACH ROW
WHEN (NEW.column_id IS DISTINCT FROM OLD.column_id)
EXECUTE FUNCTION itsaplan_queue_status_schedule_runs();
