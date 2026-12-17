-- Align issue_import with the upstream issue-import draft model: a draft points
-- at a chat attachment and carries the agent's column mapping. The table was
-- created earlier with a job-like shape (filename/column_mapping/result); those
-- columns are kept for compatibility, while the draft handlers use public_id,
-- attachment_id and column_mapping.

ALTER TABLE issue_import ADD COLUMN IF NOT EXISTS public_id text;
ALTER TABLE issue_import ADD COLUMN IF NOT EXISTS attachment_id integer REFERENCES chat_attachment(id) ON DELETE CASCADE;

UPDATE issue_import SET public_id = gen_random_uuid()::text WHERE public_id IS NULL;
ALTER TABLE issue_import ALTER COLUMN public_id SET DEFAULT gen_random_uuid()::text;

CREATE UNIQUE INDEX IF NOT EXISTS issue_import_public_id_uq ON issue_import(public_id);
CREATE INDEX IF NOT EXISTS issue_import_attachment_idx ON issue_import(attachment_id);
