-- Additional tables for the remaining feature surface.

CREATE TABLE IF NOT EXISTS team_invite (
    id                 serial PRIMARY KEY,
    token              uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    team_id            integer NOT NULL REFERENCES team(id) ON DELETE CASCADE,
    project_id         integer REFERENCES project(id) ON DELETE CASCADE,
    email              text NOT NULL,
    team_role          text NOT NULL DEFAULT 'member',
    project_role       text,
    role_id            integer REFERENCES team_role(id) ON DELETE SET NULL,
    status             text NOT NULL DEFAULT 'pending',
    invited_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    accepted_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    responded_at       timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS team_invite_team_pending_uq
    ON team_invite(team_id, lower(email)) WHERE status = 'pending' AND project_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS team_invite_project_pending_uq
    ON team_invite(project_id, lower(email)) WHERE status = 'pending' AND project_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS board_favorite (
    board_id integer NOT NULL REFERENCES board(id) ON DELETE CASCADE,
    user_id  text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    PRIMARY KEY (board_id, user_id)
);

ALTER TABLE project_view_preference ADD COLUMN IF NOT EXISTS is_favorite boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS issue_template (
    id         serial PRIMARY KEY,
    project_id integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name       text NOT NULL,
    data       jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS chat_attachment (
    id           serial PRIMARY KEY,
    public_id    uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    project_id   integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    user_id      text REFERENCES "user"(id) ON DELETE SET NULL,
    storage_key  text NOT NULL,
    filename     text NOT NULL,
    content_type text NOT NULL DEFAULT 'application/octet-stream',
    size_bytes   bigint NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL DEFAULT now()
);
