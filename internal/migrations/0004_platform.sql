-- Platform integration state used by the worker and bot services.

ALTER TABLE user_telegram_account
    ADD COLUMN IF NOT EXISTS link_code text,
    ADD COLUMN IF NOT EXISTS link_code_expires_at timestamptz,
    ADD COLUMN IF NOT EXISTS first_name text;

CREATE INDEX IF NOT EXISTS user_telegram_link_code_idx
    ON user_telegram_account(link_code) WHERE link_code IS NOT NULL;

ALTER TABLE notification
    ADD COLUMN IF NOT EXISTS telegram_sent_at timestamptz;

CREATE TABLE IF NOT EXISTS user_discord_account (
    user_id    text PRIMARY KEY REFERENCES "user"(id) ON DELETE CASCADE,
    discord_id text NOT NULL,
    username   text,
    created_at timestamptz NOT NULL DEFAULT now()
);
