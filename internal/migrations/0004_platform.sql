-- Platform integration state used by the worker and bot services.

ALTER TABLE user_telegram_account ADD COLUMN link_code text;
ALTER TABLE user_telegram_account ADD COLUMN link_code_expires_at timestamp;
ALTER TABLE user_telegram_account ADD COLUMN first_name text;

CREATE INDEX IF NOT EXISTS user_telegram_link_code_idx
    ON user_telegram_account(link_code) WHERE link_code IS NOT NULL;

ALTER TABLE notification ADD COLUMN telegram_sent_at timestamp;

CREATE TABLE IF NOT EXISTS user_discord_account (
    user_id    text PRIMARY KEY REFERENCES "user"(id) ON DELETE CASCADE,
    discord_id text NOT NULL,
    username   text,
    created_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
);
