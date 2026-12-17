-- Core planning parity: workspace favorites, initiative lead teams, system roles,
-- invite expiry and typed custom-field values.

CREATE TABLE IF NOT EXISTS favorite_folder (
    id           serial PRIMARY KEY,
    user_id      text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    workspace_id integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    name         text NOT NULL,
    position     integer NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS favorite_folder_user_idx ON favorite_folder(user_id, workspace_id);

CREATE TABLE IF NOT EXISTS favorite (
    id            serial PRIMARY KEY,
    user_id       text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    workspace_id  integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    issue_id      integer REFERENCES issue(id) ON DELETE CASCADE,
    board_id      integer REFERENCES board(id) ON DELETE CASCADE,
    initiative_id integer REFERENCES initiative(id) ON DELETE CASCADE,
    view_id       integer REFERENCES project_view(id) ON DELETE CASCADE,
    document_id   integer REFERENCES project_document(id) ON DELETE CASCADE,
    folder_id     integer REFERENCES favorite_folder(id) ON DELETE SET NULL,
    position      integer NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS favorite_user_idx ON favorite(user_id, workspace_id, position);
CREATE UNIQUE INDEX IF NOT EXISTS favorite_issue_uq ON favorite(user_id, issue_id) WHERE issue_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS favorite_board_uq ON favorite(user_id, board_id) WHERE board_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS favorite_initiative_uq ON favorite(user_id, initiative_id) WHERE initiative_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS favorite_view_uq ON favorite(user_id, view_id) WHERE view_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS favorite_document_uq ON favorite(user_id, document_id) WHERE document_id IS NOT NULL;

ALTER TABLE initiative ADD COLUMN IF NOT EXISTS team_id integer REFERENCES team(id) ON DELETE SET NULL;
ALTER TABLE team_role ADD COLUMN IF NOT EXISTS system boolean NOT NULL DEFAULT false;

ALTER TABLE team_invite ADD COLUMN IF NOT EXISTS expires_at timestamptz;
ALTER TABLE issue_field_value ADD COLUMN IF NOT EXISTS option_ids text NOT NULL DEFAULT '[]';
ALTER TABLE issue_field_value ADD COLUMN IF NOT EXISTS user_ids text NOT NULL DEFAULT '[]';

ALTER TABLE team ADD COLUMN IF NOT EXISTS image text;
ALTER TABLE workspace ADD COLUMN IF NOT EXISTS image text;
