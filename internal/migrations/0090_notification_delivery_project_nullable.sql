-- Older databases created notification_delivery with project_id NOT NULL,
-- even though the current definition (0040) allows NULL: join-request
-- notifications carry no project. SQLite cannot relax a NOT NULL in place, so
-- rebuild the table, keeping every row and both indexes. The rebuild is
-- unconditional, which keeps it safe on fresh databases where the table
-- already has the current definition.
--
-- completed_at may pre-date 0070 on an old database; the migration runner
-- skips this ADD COLUMN when the column is already there.
ALTER TABLE notification_delivery ADD COLUMN completed_at timestamp;

CREATE TABLE notification_delivery_new (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id      integer REFERENCES project(id) ON DELETE CASCADE,
    user_id         text REFERENCES "user"(id) ON DELETE CASCADE,
    notification_id integer,
    channel         text NOT NULL,
    recipient       text,
    payload         text NOT NULL DEFAULT '{}',
    status          text NOT NULL DEFAULT 'pending',
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_error      text,
    dedupe_key      text,
    completed_at    timestamp,
    created_at      timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO notification_delivery_new
    (id, project_id, user_id, notification_id, channel, recipient, payload,
     status, attempts, next_attempt_at, last_error, dedupe_key, completed_at,
     created_at)
SELECT id, project_id, user_id, notification_id, channel, recipient, payload,
       status, attempts, next_attempt_at, last_error, dedupe_key, completed_at,
       created_at
  FROM notification_delivery;

DROP TABLE notification_delivery;
ALTER TABLE notification_delivery_new RENAME TO notification_delivery;

CREATE INDEX IF NOT EXISTS notification_delivery_due_idx
    ON notification_delivery(status, next_attempt_at);
CREATE UNIQUE INDEX IF NOT EXISTS notification_delivery_dedupe_uq
    ON notification_delivery(dedupe_key) WHERE dedupe_key IS NOT NULL;
