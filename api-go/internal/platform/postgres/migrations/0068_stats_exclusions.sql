-- +goose Up

SET LOCAL lock_timeout = '5s';

ALTER TABLE users ADD COLUMN IF NOT EXISTS exclude_from_stats boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS stats_excluded_domains (
    domain     text        PRIMARY KEY CHECK (domain <> '' AND domain = lower(domain)),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down

SET LOCAL lock_timeout = '5s';

DROP TABLE IF EXISTS stats_excluded_domains;
ALTER TABLE users DROP COLUMN IF EXISTS exclude_from_stats;
