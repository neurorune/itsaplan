-- Backend C parity: AI agent links, chat events, platform account linking,
-- SCIM provisioning groups, git connections/repositories/dev links and import
-- tracking. SQLite-safe additions only; tables created here avoid duplicating
-- the worker-owned tables in 0040_runtime_queue.sql.

-- SCIM external identity on accounts.
ALTER TABLE "user" ADD COLUMN external_id text;

-- Account notification preferences blob (push/slack/discord/email events).
ALTER TABLE user_preference ADD COLUMN notifications text NOT NULL DEFAULT '{}';

-- Agent model credential and links.
ALTER TABLE ai_agent ADD COLUMN model_credential_id integer;
CREATE TABLE IF NOT EXISTS agent_skill_link (
    agent_id   integer NOT NULL REFERENCES ai_agent(id) ON DELETE CASCADE,
    skill_id   integer NOT NULL REFERENCES agent_skill(id) ON DELETE CASCADE,
    created_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (agent_id, skill_id)
);
CREATE TABLE IF NOT EXISTS agent_tool_link (
    agent_id     integer NOT NULL REFERENCES ai_agent(id) ON DELETE CASCADE,
    agent_tool_id integer NOT NULL REFERENCES agent_tool(id) ON DELETE CASCADE,
    created_at   timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (agent_id, agent_tool_id)
);

-- Chat event feed and lease/usage columns.
ALTER TABLE agent_chat_message ADD COLUMN events text NOT NULL DEFAULT '[]';
ALTER TABLE agent_chat_message ADD COLUMN input_tokens integer;
ALTER TABLE agent_chat_message ADD COLUMN output_tokens integer;
ALTER TABLE agent_chat_message ADD COLUMN claimed_at timestamp;
ALTER TABLE agent_chat_message ADD COLUMN lease_expires_at timestamp;
ALTER TABLE agent_chat_thread ADD COLUMN context_tokens integer;
ALTER TABLE agent_run ADD COLUMN context_tokens integer;
CREATE TABLE IF NOT EXISTS agent_chat_event (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id integer NOT NULL REFERENCES agent_chat_message(id) ON DELETE CASCADE,
    payload    text NOT NULL DEFAULT '{}',
    created_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS agent_chat_event_message_idx ON agent_chat_event(message_id, id);

-- Slack / Discord workspace and account linking.
CREATE TABLE IF NOT EXISTS slack_link_request (
    state         text PRIMARY KEY,
    user_id       text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    slack_team_id text NOT NULL,
    expires_at    timestamp NOT NULL,
    created_at    timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS user_slack_account (
    slack_team_id text NOT NULL,
    user_id       text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    slack_user_id text NOT NULL DEFAULT '',
    name          text,
    linked_at     timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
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
    updated_at      timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS discord_link_request (
    state      text PRIMARY KEY,
    user_id    text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    expires_at timestamp NOT NULL,
    created_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
ALTER TABLE user_discord_account ADD COLUMN name text;
ALTER TABLE user_discord_account ADD COLUMN linked_at timestamp;
CREATE TABLE IF NOT EXISTS workspace_discord_setting (
    workspace_id       integer PRIMARY KEY REFERENCES workspace(id) ON DELETE CASCADE,
    enabled            boolean NOT NULL DEFAULT false,
    own                boolean NOT NULL DEFAULT false,
    bot_token          text NOT NULL DEFAULT '',
    client_secret      text NOT NULL DEFAULT '',
    application_id     text NOT NULL DEFAULT '',
    application_name   text NOT NULL DEFAULT '',
    updated_at         timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- SCIM provisioned groups (separate from teams until mapped).
CREATE TABLE IF NOT EXISTS scim_group (
    id           text PRIMARY KEY,
    workspace_id integer REFERENCES workspace(id) ON DELETE CASCADE,
    external_id  text,
    display_name text NOT NULL,
    created_at   timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS scim_group_workspace_idx ON scim_group(workspace_id);
CREATE TABLE IF NOT EXISTS scim_group_member (
    group_id text NOT NULL REFERENCES scim_group(id) ON DELETE CASCADE,
    user_id  text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, user_id)
);
CREATE TABLE IF NOT EXISTS scim_group_mapping (
    group_id   text PRIMARY KEY REFERENCES scim_group(id) ON DELETE CASCADE,
    mapping    text NOT NULL DEFAULT '{}',
    updated_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Git provider connections and managed repositories.
ALTER TABLE git_provider_connection ADD COLUMN account_login text NOT NULL DEFAULT '';
ALTER TABLE git_provider_connection ADD COLUMN account_name text;
ALTER TABLE git_provider_connection ADD COLUMN account_id text;
ALTER TABLE git_provider_connection ADD COLUMN updated_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP;
ALTER TABLE git_repository ADD COLUMN connection_id integer;
ALTER TABLE git_repository ADD COLUMN full_name text NOT NULL DEFAULT '';
ALTER TABLE git_repository ADD COLUMN external_id text;
ALTER TABLE git_repository ADD COLUMN web_url text NOT NULL DEFAULT '';
ALTER TABLE git_repository ADD COLUMN status text NOT NULL DEFAULT 'connected';
ALTER TABLE git_repository ADD COLUMN last_error text;
ALTER TABLE git_repository ADD COLUMN issue_sync text NOT NULL DEFAULT 'off';
ALTER TABLE git_repository ADD COLUMN issue_column_id integer;
ALTER TABLE git_repository ADD COLUMN issue_comments boolean NOT NULL DEFAULT false;
ALTER TABLE git_repository ADD COLUMN issue_comments_push boolean NOT NULL DEFAULT false;
ALTER TABLE git_repository ADD COLUMN label_mappings text NOT NULL DEFAULT '[]';
ALTER TABLE git_repository ADD COLUMN updated_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP;
UPDATE git_repository
   SET full_name = CASE
       WHEN owner_name <> '' AND repo_name <> '' THEN owner_name || '/' || repo_name
       WHEN repo_name <> '' THEN repo_name
       ELSE full_name END
 WHERE full_name = '';
CREATE UNIQUE INDEX IF NOT EXISTS git_repository_project_fullname_uq
    ON git_repository(project_id, full_name) WHERE full_name <> '';

-- Development links (pull requests / branches) reuse git_issue_link with richer fields.
ALTER TABLE git_issue_link ADD COLUMN kind text NOT NULL DEFAULT 'pull_request';
ALTER TABLE git_issue_link ADD COLUMN draft boolean NOT NULL DEFAULT false;
ALTER TABLE git_issue_link ADD COLUMN source_branch text;
ALTER TABLE git_issue_link ADD COLUMN target_branch text NOT NULL DEFAULT '';
ALTER TABLE git_issue_link ADD COLUMN head_sha text;
ALTER TABLE git_issue_link ADD COLUMN pipeline_status text;
ALTER TABLE git_issue_link ADD COLUMN pipeline_url text;
ALTER TABLE git_issue_link ADD COLUMN check_status text;
ALTER TABLE git_issue_link ADD COLUMN checks text NOT NULL DEFAULT '[]';
ALTER TABLE git_issue_link ADD COLUMN external_key text;
ALTER TABLE git_issue_link ADD COLUMN updated_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP;
CREATE INDEX IF NOT EXISTS git_issue_link_issue_idx ON git_issue_link(issue_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS git_webhook_delivery (
    project_id  integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    delivery_id text NOT NULL,
    received_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (project_id, delivery_id)
);

-- Per-user git host accounts support the richer upstream fields.
ALTER TABLE user_git_account ADD COLUMN base_url text NOT NULL DEFAULT 'https://github.com';
ALTER TABLE user_git_account ADD COLUMN account_login text NOT NULL DEFAULT '';
ALTER TABLE user_git_account ADD COLUMN account_name text;
ALTER TABLE user_git_account ADD COLUMN account_id text;
ALTER TABLE user_git_account ADD COLUMN updated_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP;

-- Import jobs: credential storage and source-id mapping records.
ALTER TABLE import_job ADD COLUMN credential_ciphertext text;
ALTER TABLE import_job ADD COLUMN credential_iv text;
ALTER TABLE import_job ADD COLUMN credential_auth_tag text;
CREATE TABLE IF NOT EXISTS import_record (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    import_job_id      integer NOT NULL REFERENCES import_job(id) ON DELETE CASCADE,
    source_entity_type text NOT NULL,
    source_id          text NOT NULL,
    source_display_id  text,
    local_entity_type  text,
    local_id           integer,
    created_at         timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS import_record_job_source_uq
    ON import_record(import_job_id, source_entity_type, source_id);
