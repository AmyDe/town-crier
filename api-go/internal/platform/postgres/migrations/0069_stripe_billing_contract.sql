-- +goose Up

SET LOCAL lock_timeout = '5s';

-- users is locked before subscription_events, in the same order as the ledger
-- writer, so the two cannot deadlock.
ALTER TABLE users ALTER COLUMN app_account_token SET DEFAULT gen_random_uuid();
-- version stays as it is: Save never writes the token, so a concurrent save
-- must not conflict.
UPDATE users SET app_account_token = gen_random_uuid() WHERE app_account_token IS NULL;

ALTER TABLE subscription_events DROP CONSTRAINT IF EXISTS subscription_events_outcome_check;
ALTER TABLE subscription_events ADD CONSTRAINT subscription_events_outcome_check
    CHECK (outcome IN ('applied', 'ignored_stale', 'duplicate', 'no_user', 'rejected', 'shadow_mismatch', 'ignored')) NOT VALID;
ALTER TABLE subscription_events VALIDATE CONSTRAINT subscription_events_outcome_check;

-- +goose Down

SET LOCAL lock_timeout = '5s';

ALTER TABLE users ALTER COLUMN app_account_token DROP DEFAULT;

ALTER TABLE subscription_events DROP CONSTRAINT IF EXISTS subscription_events_outcome_check;
-- NOT VALID so that audit rows already recorded as ignored survive.
ALTER TABLE subscription_events ADD CONSTRAINT subscription_events_outcome_check
    CHECK (outcome IN ('applied', 'ignored_stale', 'duplicate', 'no_user', 'rejected', 'shadow_mismatch')) NOT VALID;
