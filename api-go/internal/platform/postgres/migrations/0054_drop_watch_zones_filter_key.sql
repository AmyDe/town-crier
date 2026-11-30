-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE watch_zones DROP COLUMN IF EXISTS filter_key;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE watch_zones ADD COLUMN IF NOT EXISTS filter_key text;
