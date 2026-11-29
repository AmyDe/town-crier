-- +goose Up

SET LOCAL lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS subscription_grants (
    id               bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          text        NOT NULL,
    source           text        NOT NULL CHECK (source IN ('apple', 'apple_lifetime', 'stripe', 'stripe_lifetime', 'offer_code', 'admin')),
    external_id      text        NOT NULL,
    tier             text        NOT NULL CHECK (tier IN ('Personal', 'Pro')),
    product_id       text        NULL,
    billing_interval text        NULL CHECK (billing_interval IN ('month', 'year', 'lifetime')),
    status           text        NOT NULL CHECK (status IN ('active', 'grace', 'expired', 'revoked')),
    period_end       timestamptz NULL,
    grace_until      timestamptz NULL,
    auto_renew       boolean     NOT NULL DEFAULT false,
    in_trial         boolean     NOT NULL DEFAULT false,
    had_trial        boolean     NOT NULL DEFAULT false,
    purchased_at     timestamptz NULL,
    revoke_reason    text        NULL CHECK (revoke_reason IN ('refund', 'revoke', 'dispute', 'non_uk_card', 'overlap_apple', 'erasure', 'admin')),
    last_event_at    timestamptz NOT NULL,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL,
    UNIQUE (source, external_id),
    CONSTRAINT subscription_grants_recurring_period_end_check
        CHECK (period_end IS NOT NULL OR billing_interval NOT IN ('month', 'year'))
);

CREATE INDEX IF NOT EXISTS subscription_grants_user_id_idx
    ON subscription_grants (user_id);

CREATE INDEX IF NOT EXISTS subscription_grants_stripe_reconcile_idx
    ON subscription_grants (period_end)
    WHERE source = 'stripe' AND status IN ('active', 'grace');

CREATE TABLE IF NOT EXISTS subscription_events (
    id                bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id           text        NULL,
    source            text        NOT NULL CHECK (source IN ('apple', 'stripe', 'offer_code', 'admin', 'reconcile', 'checkout', 'overlap', 'erasure', 'backfill')),
    external_event_id text        NULL,
    event_type        text        NOT NULL,
    grant_external_id text        NULL,
    outcome           text        NOT NULL CHECK (outcome IN ('applied', 'ignored_stale', 'duplicate', 'no_user', 'rejected', 'shadow_mismatch')),
    detail            jsonb       NULL,
    occurred_at       timestamptz NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS subscription_events_source_event_id_idx
    ON subscription_events (source, external_event_id)
    WHERE external_event_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS subscription_events_user_id_idx
    ON subscription_events (user_id, occurred_at);

-- +goose Down

DROP TABLE IF EXISTS subscription_events;
DROP TABLE IF EXISTS subscription_grants;
