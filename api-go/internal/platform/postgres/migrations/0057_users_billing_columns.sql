-- +goose Up

SET LOCAL lock_timeout = '5s';

ALTER TABLE users ADD COLUMN IF NOT EXISTS stripe_customer_id text;
ALTER TABLE users ADD COLUMN IF NOT EXISTS app_account_token uuid;

CREATE UNIQUE INDEX IF NOT EXISTS users_stripe_customer_id_idx
    ON users (stripe_customer_id) WHERE stripe_customer_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS users_app_account_token_idx
    ON users (app_account_token) WHERE app_account_token IS NOT NULL;

-- +goose Down

DROP INDEX IF EXISTS users_app_account_token_idx;
DROP INDEX IF EXISTS users_stripe_customer_id_idx;
ALTER TABLE users DROP COLUMN IF EXISTS app_account_token;
ALTER TABLE users DROP COLUMN IF EXISTS stripe_customer_id;
