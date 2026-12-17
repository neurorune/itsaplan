-- Follow-up for databases that already recorded 0005 before the runtime
-- additions landed. Every statement is idempotent, so fresh databases that
-- ran 0005 in full simply re-apply no-ops here.

-- This file used to be 0008_runtime_followup.sql, which collided with
-- 0008_core_planning.sql. Drop the old tracking row so an upgraded database
-- does not keep a stale entry; re-applying the statements below is a no-op.
DELETE FROM schema_migrations WHERE name = '0008_runtime_followup.sql';

CREATE TABLE IF NOT EXISTS oidc_auth_state (
    state         text PRIMARY KEY,
    nonce         text NOT NULL DEFAULT '',
    code_verifier text,
    redirect_to   text,
    link_user_id  text REFERENCES "user"(id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS oidc_auth_state_expires_idx ON oidc_auth_state(expires_at);

ALTER TABLE notification ADD COLUMN IF NOT EXISTS telegram_sent_at timestamptz;

-- Status-triggered agent schedules: queue a delayed run when an issue enters a
-- column with active status schedules and cancel not-yet-started runs from the
-- column the issue left. Kept in the database so every issue write path is
-- covered without duplicating hooks in the API/store layers.
CREATE OR REPLACE FUNCTION itsaplan_queue_status_schedule_runs() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        UPDATE agent_run r
           SET status='canceled', execution_started_at=NULL, finished_at=now()
         WHERE r.issue_id = NEW.id
           AND r.trigger IN ('status','column')
           AND r.status IN ('queued','pending')
           AND r.attempts = 0
           AND r.schedule_id IN (
               SELECT sc.id FROM agent_schedule sc
                WHERE sc.column_id IS DISTINCT FROM NEW.column_id
           );
    END IF;

    INSERT INTO agent_run(agent_id,project_id,issue_id,schedule_id,trigger,prompt,thread_id,status,next_attempt_at,created_at)
    SELECT sc.agent_id, NEW.project_id, NEW.id, sc.id,
           'status',
           'Work item ' || p.key || '-' || NEW.sequence_number || ': "' || NEW.title ||
             '" entered the "' || pc.name || '" status.' ||
             CASE WHEN sc.prompt <> '' THEN E'\n\n' || sc.prompt ELSE '' END,
           'schedule:' || sc.id || ':issue:' || NEW.id,
           'queued',
           now() + make_interval(secs => GREATEST(sc.delay_sec, 0)::double precision),
           now()
      FROM agent_schedule sc
      JOIN project p ON p.id = sc.project_id
      JOIN project_column pc ON pc.id = sc.column_id
     WHERE sc.project_id = NEW.project_id
       AND sc.column_id = NEW.column_id
       AND sc.status = 'active'
       AND sc.type IN ('status','column')
       AND NOT EXISTS (
           SELECT 1 FROM agent_run r
            WHERE r.schedule_id = sc.id
              AND r.issue_id = NEW.id
              AND r.status IN ('queued','pending')
       );

    IF FOUND THEN
        UPDATE agent_schedule sc
           SET last_run_at = now(), updated_at = now()
         WHERE sc.project_id = NEW.project_id
           AND sc.column_id = NEW.column_id
           AND sc.status = 'active'
           AND sc.type IN ('status','column');
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS issue_status_schedule_runs_insert ON issue;
CREATE TRIGGER issue_status_schedule_runs_insert
AFTER INSERT ON issue
FOR EACH ROW
EXECUTE FUNCTION itsaplan_queue_status_schedule_runs();

DROP TRIGGER IF EXISTS issue_status_schedule_runs_update ON issue;
CREATE TRIGGER issue_status_schedule_runs_update
AFTER UPDATE OF column_id ON issue
FOR EACH ROW
WHEN (NEW.column_id IS DISTINCT FROM OLD.column_id)
EXECUTE FUNCTION itsaplan_queue_status_schedule_runs();
