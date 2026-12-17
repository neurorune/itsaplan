-- Schema parity with the SQLite edition (and the upstream Drizzle schema):
-- columns, tables and indexes that the Postgres base schema never gained.
--
-- Every statement is idempotent (IF NOT EXISTS / ADD COLUMN IF NOT EXISTS), so
-- this migration is a no-op on a database that already carries an item from an
-- earlier migration and safe to replay by hand.
--
-- Join requests / team cycles live in 0010_join_team_reports.sql and the
-- issue-import draft columns in 0011_issue_import_drafts.sql, so they are not
-- repeated here.

-- The store reads team_member.role_id (member lists, role usage/reassign).
ALTER TABLE team_member ADD COLUMN IF NOT EXISTS role_id integer REFERENCES team_role(id) ON DELETE SET NULL;

-- Workspace / team metadata used by the web settings and planning UI.
ALTER TABLE workspace ADD COLUMN IF NOT EXISTS previous_slug text;
ALTER TABLE workspace ADD COLUMN IF NOT EXISTS join_request_responders text NOT NULL DEFAULT 'owner';
ALTER TABLE workspace ADD COLUMN IF NOT EXISTS sharing_team_ids text NOT NULL DEFAULT '[]';
ALTER TABLE team ADD COLUMN IF NOT EXISTS team_cycles boolean NOT NULL DEFAULT false;
ALTER TABLE team ADD COLUMN IF NOT EXISTS previous_slug text;

-- User preference fields read by the settings screens.
ALTER TABLE user_preference ADD COLUMN IF NOT EXISTS time_format text NOT NULL DEFAULT '24h';
ALTER TABLE user_preference ADD COLUMN IF NOT EXISTS custom_theme jsonb;
ALTER TABLE user_preference ADD COLUMN IF NOT EXISTS agent_runs_view text NOT NULL DEFAULT 'full';
ALTER TABLE user_preference ADD COLUMN IF NOT EXISTS issue_stats_view text NOT NULL DEFAULT 'compact';
ALTER TABLE user_preference ADD COLUMN IF NOT EXISTS issue_activity_view text NOT NULL DEFAULT 'flat';
ALTER TABLE user_preference ADD COLUMN IF NOT EXISTS document_comments_sort text NOT NULL DEFAULT 'position';
ALTER TABLE user_preference ADD COLUMN IF NOT EXISTS showcase_seen boolean NOT NULL DEFAULT false;
ALTER TABLE user_preference ADD COLUMN IF NOT EXISTS unsent_comment_notice_hidden boolean NOT NULL DEFAULT false;
ALTER TABLE user_preference ADD COLUMN IF NOT EXISTS hotkeys jsonb NOT NULL DEFAULT '{}'::jsonb;

-- Agent runtime parity.
ALTER TABLE ai_agent ADD COLUMN IF NOT EXISTS model_credential_id integer REFERENCES integration_credential(id) ON DELETE SET NULL;
ALTER TABLE agent_run ADD COLUMN IF NOT EXISTS context_tokens integer;
ALTER TABLE agent_chat_thread ADD COLUMN IF NOT EXISTS context_tokens integer;
ALTER TABLE agent_chat_message ADD COLUMN IF NOT EXISTS events jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE agent_chat_message ADD COLUMN IF NOT EXISTS input_tokens integer;
ALTER TABLE agent_chat_message ADD COLUMN IF NOT EXISTS output_tokens integer;
ALTER TABLE agent_chat_message ADD COLUMN IF NOT EXISTS claimed_at timestamptz;
ALTER TABLE agent_chat_message ADD COLUMN IF NOT EXISTS lease_expires_at timestamptz;

CREATE TABLE IF NOT EXISTS agent_chat_event (
    id         bigserial PRIMARY KEY,
    message_id integer NOT NULL REFERENCES agent_chat_message(id) ON DELETE CASCADE,
    payload    jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS agent_chat_event_message_idx ON agent_chat_event(message_id, id);

CREATE TABLE IF NOT EXISTS agent_skill_link (
    agent_id   integer NOT NULL REFERENCES ai_agent(id) ON DELETE CASCADE,
    skill_id   integer NOT NULL REFERENCES agent_skill(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (agent_id, skill_id)
);
CREATE INDEX IF NOT EXISTS agent_skill_link_skill_idx ON agent_skill_link(skill_id);

CREATE TABLE IF NOT EXISTS agent_tool_link (
    agent_id      integer NOT NULL REFERENCES ai_agent(id) ON DELETE CASCADE,
    agent_tool_id integer NOT NULL REFERENCES agent_tool(id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (agent_id, agent_tool_id)
);
CREATE INDEX IF NOT EXISTS agent_tool_link_tool_idx ON agent_tool_link(agent_tool_id);

-- Per-team notification provider secrets. The current Postgres store keeps
-- these in app_setting; the table mirrors the SQLite/upstream schema.
CREATE TABLE IF NOT EXISTS team_notification_setting (
    team_id    integer PRIMARY KEY REFERENCES team(id) ON DELETE CASCADE,
    ciphertext text NOT NULL DEFAULT '',
    iv         text NOT NULL DEFAULT '',
    auth_tag   text NOT NULL DEFAULT '',
    redacted   jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Import credentials: upstream keeps the AES-GCM pieces in separate columns.
ALTER TABLE import_job ADD COLUMN IF NOT EXISTS credential_iv text;
ALTER TABLE import_job ADD COLUMN IF NOT EXISTS credential_auth_tag text;

-- Saved actions / issue templates use explicit fields in the SQLite edition.
ALTER TABLE issue_saved_action ADD COLUMN IF NOT EXISTS "condition" jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE issue_saved_action ADD COLUMN IF NOT EXISTS effect jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE issue_saved_action ADD COLUMN IF NOT EXISTS extensions jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE issue_saved_action ADD COLUMN IF NOT EXISTS position double precision NOT NULL DEFAULT 0;
ALTER TABLE issue_saved_action ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();

ALTER TABLE issue_template ADD COLUMN IF NOT EXISTS description text NOT NULL DEFAULT '';
ALTER TABLE issue_template ADD COLUMN IF NOT EXISTS title_template text NOT NULL DEFAULT '';
ALTER TABLE issue_template ADD COLUMN IF NOT EXISTS description_template text NOT NULL DEFAULT '';
ALTER TABLE issue_template ADD COLUMN IF NOT EXISTS type_id integer REFERENCES issue_type(id) ON DELETE SET NULL;
ALTER TABLE issue_template ADD COLUMN IF NOT EXISTS column_id integer REFERENCES project_column(id) ON DELETE SET NULL;
ALTER TABLE issue_template ADD COLUMN IF NOT EXISTS priority text;
ALTER TABLE issue_template ADD COLUMN IF NOT EXISTS assignee_user_id text REFERENCES "user"(id) ON DELETE SET NULL;
ALTER TABLE issue_template ADD COLUMN IF NOT EXISTS label_ids jsonb NOT NULL DEFAULT '[]'::jsonb;

-- Indexes the store's queries order/filter on (SQLite parity). cycle_team_idx
-- is already used by 0010 for team cycles, hence the project index's name.
CREATE INDEX IF NOT EXISTS project_member_user_idx ON project_member(user_id);
CREATE INDEX IF NOT EXISTS team_member_user_idx ON team_member(user_id);
CREATE INDEX IF NOT EXISTS issue_activity_parent_idx ON issue_activity(reply_to_id);
CREATE INDEX IF NOT EXISTS cycle_project_completed_idx ON cycle(project_id, completed_at);
CREATE INDEX IF NOT EXISTS agent_run_lease_idx ON agent_run(status, lease_expires_at);
CREATE INDEX IF NOT EXISTS agent_chat_message_queue_idx ON agent_chat_message(status, next_attempt_at);
CREATE INDEX IF NOT EXISTS agent_schedule_lease_idx ON agent_schedule(status, next_run_at, lease_until);
CREATE INDEX IF NOT EXISTS import_job_queue_idx ON import_job(status, next_attempt_at, source);
CREATE INDEX IF NOT EXISTS scim_user_workspace_idx ON scim_user(workspace_id);

-- 0005 seeded user_git_account.id with setval(max(id), true), which skips id 1
-- on an empty table. is_called=false makes the next value exactly max(id)+1.
ALTER SEQUENCE user_git_account_id_seq OWNED BY user_git_account.id;
ALTER TABLE user_git_account ALTER COLUMN id SET DEFAULT nextval('user_git_account_id_seq');
SELECT setval('user_git_account_id_seq',
              (SELECT COALESCE(max(id), 0) FROM user_git_account) + 1, false);
