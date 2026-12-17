-- Backend B parity: Docs spaces/visibility/revisions/assets, note board membership,
-- document favorites, push subscriptions and enriched notifications.

-- Rebuild project_document so team/workspace Docs can live outside a project and
-- gain the upstream fields (workspace/team ids, contentJson, cover, position).
CREATE TABLE IF NOT EXISTS project_document_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id           integer,
    team_id                integer REFERENCES team(id) ON DELETE CASCADE,
    project_id             integer REFERENCES project(id) ON DELETE CASCADE,
    parent_id              integer,
    title                  text NOT NULL DEFAULT 'Untitled',
    content                text NOT NULL DEFAULT '',
    content_json           text,
    icon                   text,
    cover                  text,
    cover_position         integer NOT NULL DEFAULT 50,
    metadata               text NOT NULL DEFAULT '{}',
    full_width             boolean NOT NULL DEFAULT false,
    is_private             boolean NOT NULL DEFAULT false,
    is_locked              boolean NOT NULL DEFAULT false,
    is_pinned              boolean NOT NULL DEFAULT false,
    pin_position           double precision,
    archived_at            timestamp,
    archived_by_ancestor_id integer,
    position               double precision NOT NULL DEFAULT 0,
    version                integer NOT NULL DEFAULT 1,
    owner_user_id          text REFERENCES "user"(id) ON DELETE SET NULL,
    created_by_user_id     text REFERENCES "user"(id) ON DELETE SET NULL,
    updated_by_user_id     text REFERENCES "user"(id) ON DELETE SET NULL,
    share_token            text,
    share_expires_at       timestamp,
    share_include_children boolean NOT NULL DEFAULT false,
    share_include_issues   boolean NOT NULL DEFAULT false,
    created_at             timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at             timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO project_document_new (
    id, workspace_id, team_id, project_id, parent_id, title, content, content_json,
    icon, cover, cover_position, metadata, full_width, is_private, is_locked,
    is_pinned, pin_position, archived_at, archived_by_ancestor_id, position,
    version, owner_user_id, created_by_user_id, updated_by_user_id, share_token,
    share_expires_at, share_include_children, share_include_issues, created_at, updated_at
)
SELECT d.id,
    COALESCE((SELECT t.workspace_id FROM project p JOIN team t ON t.id=p.team_id WHERE p.id=d.project_id), 0),
    (SELECT p.team_id FROM project p WHERE p.id=d.project_id),
    d.project_id, d.parent_id, d.title, d.content, NULL,
    d.icon, NULL, 50, d.metadata, d.full_width, d.is_private, d.is_locked,
    d.is_pinned, d.pin_position, d.archived_at, d.archived_by_ancestor_id, d.position,
    d.version, d.owner_user_id, d.created_by_user_id, d.updated_by_user_id, d.share_token,
    d.share_expires_at, d.share_include_children, d.share_include_issues, d.created_at, d.updated_at
FROM project_document d;

DROP TABLE project_document;
ALTER TABLE project_document_new RENAME TO project_document;
CREATE INDEX IF NOT EXISTS project_document_project_idx ON project_document(project_id, parent_id, position, id);
CREATE INDEX IF NOT EXISTS project_document_team_idx ON project_document(team_id, parent_id, position, id);
CREATE INDEX IF NOT EXISTS project_document_workspace_idx ON project_document(workspace_id, parent_id, position, id);

ALTER TABLE project_document_revision ADD COLUMN parent_id integer;
ALTER TABLE project_document_revision ADD COLUMN content_json text;
ALTER TABLE project_document_revision ADD COLUMN cover text;
ALTER TABLE project_document_revision ADD COLUMN cover_position integer NOT NULL DEFAULT 50;
ALTER TABLE project_document_revision ADD COLUMN full_width boolean NOT NULL DEFAULT false;
ALTER TABLE project_document_revision ADD COLUMN is_private boolean NOT NULL DEFAULT false;
ALTER TABLE project_document_revision ADD COLUMN is_locked boolean NOT NULL DEFAULT false;
ALTER TABLE project_document_revision ADD COLUMN archived_at timestamp;
ALTER TABLE project_document_revision ADD COLUMN position double precision NOT NULL DEFAULT 0;
ALTER TABLE project_document_revision ADD COLUMN owner_user_id text;

ALTER TABLE document_asset ADD COLUMN uploaded_by_user_id text;

CREATE TABLE IF NOT EXISTS project_document_member (
    document_id integer NOT NULL REFERENCES project_document(id) ON DELETE CASCADE,
    user_id     text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    PRIMARY KEY (document_id, user_id)
);
CREATE INDEX IF NOT EXISTS project_document_member_user_idx ON project_document_member(user_id);

CREATE TABLE IF NOT EXISTS document_favorite (
    document_id integer NOT NULL REFERENCES project_document(id) ON DELETE CASCADE,
    user_id     text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    created_at  timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (document_id, user_id)
);

CREATE TABLE IF NOT EXISTS document_space (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    team_id      integer REFERENCES team(id) ON DELETE CASCADE,
    editors      text NOT NULL DEFAULT 'everyone',
    updated_at   timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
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

ALTER TABLE notification ADD COLUMN workspace_id integer;
ALTER TABLE notification ADD COLUMN from_state text;
ALTER TABLE notification ADD COLUMN to_state text;
ALTER TABLE notification ADD COLUMN join_request_id integer;
UPDATE notification SET workspace_id = (
    SELECT t.workspace_id FROM project p JOIN team t ON t.id=p.team_id WHERE p.id=notification.project_id
) WHERE workspace_id IS NULL AND project_id IS NOT NULL;


UPDATE notification SET type='assigned' WHERE type='issue.assigned';
UPDATE notification SET type='mentioned' WHERE type='issue.mentioned' OR type='mention';
UPDATE notification SET type='commented' WHERE type='issue.commented' OR type='comment';
UPDATE notification SET type='state_changed' WHERE type='issue.state_changed' OR type='issue.status_changed' OR type='status_changed';
UPDATE notification SET type='reacted' WHERE type='issue.reacted' OR type='reaction';
