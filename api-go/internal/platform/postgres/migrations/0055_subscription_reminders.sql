-- +goose Up

SET LOCAL lock_timeout = '5s';
ALTER TABLE users ADD COLUMN IF NOT EXISTS subscription_auto_renew boolean NULL;

CREATE TABLE IF NOT EXISTS subscription_reminders (
    user_id    text        NOT NULL REFERENCES users (user_id) ON DELETE CASCADE,
    kind       text        NOT NULL CHECK (kind IN ('trial_ending', 'annual_renewal')),
    period_end timestamptz NOT NULL,
    channel    text        NULL,
    outcome    text        NULL,
    sent_at    timestamptz NULL,
    PRIMARY KEY (user_id, kind, period_end)
);

-- +goose Down

SET LOCAL lock_timeout = '5s';
DROP TABLE IF EXISTS subscription_reminders;
ALTER TABLE users DROP COLUMN IF EXISTS subscription_auto_renew;
