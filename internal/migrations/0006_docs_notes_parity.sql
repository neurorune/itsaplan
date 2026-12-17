-- Backend B parity for PostgreSQL: Docs spaces/visibility/revisions/assets,
-- note board membership, document favorites and enriched notifications.

-- Docs pages can live in project, team or workspace Docs spaces.
ALTER TABLE project_document ADD COLUMN IF NOT EXISTS workspace_id integer;
ALTER TABLE project_document ADD COLUMN IF NOT EXISTS team_id integer;
ALTER TABLE project_document ADD COLUMN IF NOT EXISTS content_json jsonb;
ALTER TABLE project_document ADD COLUMN IF NOT EXISTS cover text;
ALTER TABLE project_document ADD COLUMN IF NOT EXISTS cover_position integer NOT NULL DEFAULT 50;
ALTER TABLE project_document ALTER COLUMN project_id DROP NOT NULL;
UPDATE project_document d
SET workspace_id = t.workspace_id, team_id = p.team_id
FROM project p JOIN team t ON t.id = p.team_id
WHERE p.id = d.project_id AND (d.workspace_id IS NULL OR d.team_id IS NULL);
DROP INDEX IF EXISTS project_document_project_idx;
CREATE INDEX IF NOT EXISTS project_document_project_idx ON project_document(project_id, parent_id, position, id);
CREATE INDEX IF NOT EXISTS project_document_team_idx ON project_document(team_id, parent_id, position, id);
CREATE INDEX IF NOT EXISTS project_document_workspace_idx ON project_document(workspace_id, parent_id, position, id);

-- Revisions carry the full snapshot shape.
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS parent_id integer;
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS content_json jsonb;
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS cover text;
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS cover_position integer NOT NULL DEFAULT 50;
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS full_width boolean NOT NULL DEFAULT false;
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS is_private boolean NOT NULL DEFAULT false;
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS is_locked boolean NOT NULL DEFAULT false;
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS archived_at timestamptz;
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS position double precision NOT NULL DEFAULT 0;
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS owner_user_id text;
ALTER TABLE project_document_revision ADD COLUMN IF NOT EXISTS created_by_user_id text;

ALTER TABLE document_asset ADD COLUMN IF NOT EXISTS uploaded_by_user_id text;

CREATE TABLE IF NOT EXISTS project_document_member (
    document_id integer NOT NULL REFERENCES project_document(id) ON DELETE CASCADE,
    user_id     text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    PRIMARY KEY (document_id, user_id)
);
CREATE INDEX IF NOT EXISTS project_document_member_user_idx ON project_document_member(user_id);

CREATE TABLE IF NOT EXISTS document_favorite (
    document_id integer NOT NULL REFERENCES project_document(id) ON DELETE CASCADE,
    user_id     text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (document_id, user_id)
);

CREATE TABLE IF NOT EXISTS document_space (
    id           serial PRIMARY KEY,
    workspace_id integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    team_id      integer REFERENCES team(id) ON DELETE CASCADE,
    editors      text NOT NULL DEFAULT 'everyone',
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS document_space_team_uq ON document_space(team_id) WHERE team_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS document_space_workspace_uq ON document_space(workspace_id) WHERE team_id IS NULL;

CREATE TABLE IF NOT EXISTS document_space_editor (
    space_id integer NOT NULL REFERENCES document_space(id) ON DELETE CASCADE,
    user_id  text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    PRIMARY KEY (space_id, user_id)
);

CREATE TABLE IF NOT EXISTS note_board_member (
    board_id integer NOT NULL REFERENCES note_board(id) ON DELETE CASCADE,
    user_id  text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    PRIMARY KEY (board_id, user_id)
);
CREATE INDEX IF NOT EXISTS note_board_member_user_idx ON note_board_member(user_id);

ALTER TABLE notification ADD COLUMN IF NOT EXISTS workspace_id integer;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS from_state text;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS to_state text;
ALTER TABLE notification ADD COLUMN IF NOT EXISTS join_request_id integer;
UPDATE notification SET workspace_id = t.workspace_id
FROM project p JOIN team t ON t.id = p.team_id
WHERE p.id = notification.project_id AND notification.workspace_id IS NULL;
UPDATE notification SET type='assigned' WHERE type='issue.assigned';
UPDATE notification SET type='mentioned' WHERE type='issue.mentioned' OR type='mention';
UPDATE notification SET type='commented' WHERE type='issue.commented' OR type='comment';
UPDATE notification SET type='state_changed' WHERE type='issue.state_changed' OR type='issue.status_changed' OR type='status_changed';
UPDATE notification SET type='reacted' WHERE type='issue.reacted' OR type='reaction';
