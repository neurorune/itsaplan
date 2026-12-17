-- Join requests, team cycles and the history the planning reports read.

-- Who answers requests to join a workspace (workspace.join_request_responders
-- landed in 0010; the per-manager pick is new).
ALTER TABLE workspace_manager ADD COLUMN answers_join_requests boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS workspace_join_request (
    id                   INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id         integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    user_id              text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    status               text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined')),
    project_id           integer REFERENCES project(id) ON DELETE SET NULL,
    role_id              integer REFERENCES team_role(id) ON DELETE SET NULL,
    responded_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    created_at           timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    responded_at         timestamp
);
CREATE UNIQUE INDEX IF NOT EXISTS workspace_join_request_uq ON workspace_join_request(workspace_id, user_id);
CREATE INDEX IF NOT EXISTS workspace_join_request_user_idx ON workspace_join_request(user_id);
CREATE INDEX IF NOT EXISTS notification_join_request_idx ON notification(join_request_id) WHERE join_request_id IS NOT NULL;

-- A cycle belongs to one project or one team: team cycles have no project.
-- SQLite cannot relax a NOT NULL, so rebuild the table.
CREATE TABLE cycle_new (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id   integer REFERENCES project(id) ON DELETE CASCADE,
    team_id      integer REFERENCES team(id) ON DELETE CASCADE,
    name         text NOT NULL,
    goal         text NOT NULL DEFAULT '',
    start_date   date NOT NULL,
    end_date     date NOT NULL,
    completed_at timestamp,
    created_at   timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK ((project_id IS NULL) <> (team_id IS NULL))
);
INSERT INTO cycle_new(id, project_id, team_id, name, goal, start_date, end_date, completed_at, created_at, updated_at)
    SELECT id, project_id, NULL, name, goal, start_date, end_date, completed_at, created_at, updated_at FROM cycle;
DROP TABLE cycle;
ALTER TABLE cycle_new RENAME TO cycle;
CREATE INDEX IF NOT EXISTS cycle_project_idx ON cycle(project_id, start_date);
CREATE INDEX IF NOT EXISTS cycle_project_completed_idx ON cycle(project_id, completed_at);
CREATE INDEX IF NOT EXISTS cycle_team_idx ON cycle(team_id, start_date);
