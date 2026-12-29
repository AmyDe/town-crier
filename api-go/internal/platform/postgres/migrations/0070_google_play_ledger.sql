-- +goose Up

SET LOCAL lock_timeout = '5s';

-- subscription_grants is locked before subscription_events, in the same order
-- as the ledger writer, so the two cannot deadlock.
ALTER TABLE subscription_grants DROP CONSTRAINT IF EXISTS subscription_grants_source_check;
ALTER TABLE subscription_grants ADD CONSTRAINT subscription_grants_source_check
    CHECK (source IN ('apple', 'apple_lifetime', 'stripe', 'stripe_lifetime', 'offer_code', 'admin', 'google', 'google_lifetime')) NOT VALID;
ALTER TABLE subscription_grants VALIDATE CONSTRAINT subscription_grants_source_check;

ALTER TABLE subscription_grants DROP CONSTRAINT IF EXISTS subscription_grants_revoke_reason_check;
ALTER TABLE subscription_grants ADD CONSTRAINT subscription_grants_revoke_reason_check
    CHECK (revoke_reason IN ('refund', 'revoke', 'dispute', 'non_uk_card', 'overlap_apple', 'erasure', 'admin', 'overlap_google')) NOT VALID;
ALTER TABLE subscription_grants VALIDATE CONSTRAINT subscription_grants_revoke_reason_check;

CREATE INDEX IF NOT EXISTS subscription_grants_google_reconcile_idx
    ON subscription_grants (period_end)
    WHERE source = 'google' AND (status IN ('active', 'grace') OR auto_renew);

ALTER TABLE subscription_events DROP CONSTRAINT IF EXISTS subscription_events_source_check;
ALTER TABLE subscription_events ADD CONSTRAINT subscription_events_source_check
    CHECK (source IN ('apple', 'stripe', 'offer_code', 'admin', 'reconcile', 'checkout', 'overlap', 'erasure', 'backfill', 'google')) NOT VALID;
ALTER TABLE subscription_events VALIDATE CONSTRAINT subscription_events_source_check;

-- +goose Down

SET LOCAL lock_timeout = '5s';

DROP INDEX IF EXISTS subscription_grants_google_reconcile_idx;

-- The narrow checks are NOT VALID so that Google rows already stored survive.
ALTER TABLE subscription_grants DROP CONSTRAINT IF EXISTS subscription_grants_source_check;
ALTER TABLE subscription_grants ADD CONSTRAINT subscription_grants_source_check
    CHECK (source IN ('apple', 'apple_lifetime', 'stripe', 'stripe_lifetime', 'offer_code', 'admin')) NOT VALID;

ALTER TABLE subscription_grants DROP CONSTRAINT IF EXISTS subscription_grants_revoke_reason_check;
ALTER TABLE subscription_grants ADD CONSTRAINT subscription_grants_revoke_reason_check
    CHECK (revoke_reason IN ('refund', 'revoke', 'dispute', 'non_uk_card', 'overlap_apple', 'erasure', 'admin')) NOT VALID;

ALTER TABLE subscription_events DROP CONSTRAINT IF EXISTS subscription_events_source_check;
ALTER TABLE subscription_events ADD CONSTRAINT subscription_events_source_check
    CHECK (source IN ('apple', 'stripe', 'offer_code', 'admin', 'reconcile', 'checkout', 'overlap', 'erasure', 'backfill')) NOT VALID;
