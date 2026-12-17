-- Join requests, team cycles and the history the planning reports read.

-- Who answers requests to join a workspace (workspace.join_request_responders
-- landed earlier; the per-manager pick is new).
ALTER TABLE workspace_manager ADD COLUMN IF NOT EXISTS answers_join_requests boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS workspace_join_request (
    id                   bigserial PRIMARY KEY,
    workspace_id         integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    user_id              text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    status               text NOT NULL DEFAULT 'pending',
    project_id           integer REFERENCES project(id) ON DELETE SET NULL,
    role_id              integer REFERENCES team_role(id) ON DELETE SET NULL,
    responded_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    created_at           timestamptz NOT NULL DEFAULT now(),
    responded_at         timestamptz,
    CONSTRAINT workspace_join_request_status_check CHECK (status IN ('pending', 'accepted', 'declined'))
);
CREATE UNIQUE INDEX IF NOT EXISTS workspace_join_request_uq ON workspace_join_request(workspace_id, user_id);
CREATE INDEX IF NOT EXISTS workspace_join_request_user_idx ON workspace_join_request(user_id);
CREATE INDEX IF NOT EXISTS notification_join_request_idx ON notification(join_request_id) WHERE join_request_id IS NOT NULL;

-- A cycle belongs to one project or one team: team cycles have no project.
ALTER TABLE cycle ALTER COLUMN project_id DROP NOT NULL;
ALTER TABLE cycle ADD COLUMN IF NOT EXISTS team_id integer REFERENCES team(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS cycle_team_start_idx ON cycle(team_id, start_date);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'cycle_owner_check') THEN
        ALTER TABLE cycle ADD CONSTRAINT cycle_owner_check
            CHECK ((project_id IS NULL) <> (team_id IS NULL));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'notification_join_request_id_fk') THEN
        ALTER TABLE notification ADD CONSTRAINT notification_join_request_id_fk
            FOREIGN KEY (join_request_id) REFERENCES workspace_join_request(id) ON DELETE CASCADE;
    END IF;
END $$;
