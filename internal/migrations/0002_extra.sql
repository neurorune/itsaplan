-- Extra tables for features added after the initial schema dump.

CREATE TABLE IF NOT EXISTS initiative_favorite (
    initiative_id integer NOT NULL REFERENCES initiative(id) ON DELETE CASCADE,
    user_id       text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (initiative_id, user_id)
);

CREATE TABLE IF NOT EXISTS initiative_attachment (
    id           serial PRIMARY KEY,
    public_id    uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    initiative_id integer NOT NULL REFERENCES initiative(id) ON DELETE CASCADE,
    storage_key  text NOT NULL,
    filename     text NOT NULL,
    content_type text NOT NULL DEFAULT 'application/octet-stream',
    size_bytes   bigint NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS project_invite (
    id          serial PRIMARY KEY,
    project_id  integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    email       text NOT NULL,
    role        text NOT NULL DEFAULT 'member',
    invited_by  text REFERENCES "user"(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS issue_saved_action (
    id         serial PRIMARY KEY,
    project_id integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name       text NOT NULL,
    icon       text,
    patch      jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS git_repository (
    id            serial PRIMARY KEY,
    project_id    integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    provider      text NOT NULL DEFAULT 'github',
    owner_name    text NOT NULL DEFAULT '',
    repo_name     text NOT NULL DEFAULT '',
    default_branch text NOT NULL DEFAULT 'main',
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS issue_activity_issue_idx ON issue_activity(issue_id, created_at);
CREATE INDEX IF NOT EXISTS notification_user_idx ON notification(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS agent_run_status_idx ON agent_run(status, next_attempt_at);

ALTER TABLE project ADD COLUMN IF NOT EXISTS icon text;
ALTER TABLE project ADD COLUMN IF NOT EXISTS color text NOT NULL DEFAULT '#7c5cff';
ALTER TABLE project ADD COLUMN IF NOT EXISTS external_url text;

CREATE TABLE IF NOT EXISTS document_asset (
    id           serial PRIMARY KEY,
    public_id    uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    document_id  integer NOT NULL REFERENCES project_document(id) ON DELETE CASCADE,
    storage_key  text NOT NULL,
    filename     text NOT NULL,
    content_type text NOT NULL DEFAULT 'application/octet-stream',
    size_bytes   bigint NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS document_asset_doc_idx ON document_asset(document_id);

CREATE TABLE IF NOT EXISTS document_initiative (
    document_id   integer NOT NULL REFERENCES project_document(id) ON DELETE CASCADE,
    initiative_id integer NOT NULL REFERENCES initiative(id) ON DELETE CASCADE,
    PRIMARY KEY (document_id, initiative_id)
);

CREATE TABLE IF NOT EXISTS document_collab_step (
    id          bigserial PRIMARY KEY,
    document_id integer NOT NULL REFERENCES project_document(id) ON DELETE CASCADE,
    client_id   text NOT NULL DEFAULT '',
    version     integer NOT NULL,
    step        jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS document_collab_step_idx ON document_collab_step(document_id, version);

CREATE TABLE IF NOT EXISTS agent_chat_thread_favorite (
    thread_id text NOT NULL REFERENCES agent_chat_thread(id) ON DELETE CASCADE,
    user_id   text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (thread_id, user_id)
);
