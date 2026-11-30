-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE poll_event DROP CONSTRAINT poll_event_kind_check;
ALTER TABLE poll_event ADD CONSTRAINT poll_event_kind_check
    CHECK (kind IN ('window_short','window_violation','window_missed','surge','oracle_done','push_expired'));

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM poll_event WHERE kind = 'push_expired';
ALTER TABLE poll_event DROP CONSTRAINT poll_event_kind_check;
ALTER TABLE poll_event ADD CONSTRAINT poll_event_kind_check
    CHECK (kind IN ('window_short','window_violation','window_missed','surge','oracle_done'));
