-- Backend C follow-up parity: issue import drafts and git webhook event
-- tracking. Kept in a separate migration so the earlier backend C migration
-- stays untouched for already-initialised databases.

CREATE TABLE IF NOT EXISTS issue_import (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    public_id     text NOT NULL UNIQUE DEFAULT (lower(hex(randomblob(4))||'-'||hex(randomblob(2))||'-4'||substr(hex(randomblob(2)),2)||'-'||substr('89ab',abs(random())%4+1,1)||substr(hex(randomblob(2)),2)||'-'||hex(randomblob(6)))),
    project_id    integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    attachment_id integer NOT NULL REFERENCES chat_attachment(id) ON DELETE CASCADE,
    status        text NOT NULL DEFAULT 'mapped',
    mapping       text,
    error_text    text,
    created_at    timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS issue_import_project_idx ON issue_import(project_id, created_at);

CREATE TABLE IF NOT EXISTS git_repository_event (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id    integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    repo          text NOT NULL,
    provider      text NOT NULL DEFAULT '',
    last_event_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS git_repository_event_project_repo_uq
    ON git_repository_event(project_id, repo);

CREATE INDEX IF NOT EXISTS webhook_delivery_webhook_id_idx
    ON webhook_delivery(webhook_id, id DESC);

CREATE INDEX IF NOT EXISTS scim_group_member_user_idx ON scim_group_member(user_id);

CREATE TABLE IF NOT EXISTS scim_user (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id integer REFERENCES workspace(id) ON DELETE CASCADE,
    user_id      text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    external_id  text,
    active       boolean NOT NULL DEFAULT true,
    created_at   timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS scim_user_provider_user_uq
    ON scim_user(user_id, COALESCE(workspace_id, 0));
CREATE INDEX IF NOT EXISTS scim_user_workspace_idx ON scim_user(workspace_id);
