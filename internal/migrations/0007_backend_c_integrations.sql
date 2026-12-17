-- Backend C integrations: SCIM provider links and git webhook event state.
-- SCIM bearer tokens stay in app_setting as hashed JSON, matching the SQLite
-- edition, so they need no table here.

-- Per-provider SCIM account links. A NULL workspace_id is the instance-wide
-- provider; a workspace provider keeps its own external id and active flag
-- without changing the person's account for other workspaces.
CREATE TABLE IF NOT EXISTS scim_user (
    id           bigserial PRIMARY KEY,
    workspace_id integer REFERENCES workspace(id) ON DELETE CASCADE,
    user_id      text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    external_id  text,
    active       boolean NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS scim_user_instance_uq ON scim_user(user_id) WHERE workspace_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS scim_user_workspace_uq ON scim_user(workspace_id, user_id) WHERE workspace_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS scim_user_external_idx ON scim_user(lower(external_id)) WHERE external_id IS NOT NULL;

-- Webhook deliveries page by id; the composite index keeps deep pages cheap.
CREATE INDEX IF NOT EXISTS webhook_delivery_webhook_id_idx ON webhook_delivery(webhook_id, id DESC);

-- Last inbound webhook event per repository, shown in project git settings.
CREATE TABLE IF NOT EXISTS git_repository_event (
    project_id    integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    repo          text NOT NULL,
    provider      text NOT NULL DEFAULT 'github',
    last_event_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, repo)
);
