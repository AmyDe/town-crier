-- +goose Up
ALTER TABLE applications
    ADD COLUMN work_tags      text[],
    ADD COLUMN dwelling_count smallint,
    ADD COLUMN tag_version    smallint,
    ADD COLUMN tag_attempts   smallint NOT NULL DEFAULT 0,
    ADD COLUMN tagged_at      timestamptz;
ALTER TABLE watch_zones ADD COLUMN work_tags text[];
-- +goose Down
ALTER TABLE watch_zones DROP COLUMN IF EXISTS work_tags;
ALTER TABLE applications
    DROP COLUMN IF EXISTS tagged_at, DROP COLUMN IF EXISTS tag_attempts,
    DROP COLUMN IF EXISTS tag_version, DROP COLUMN IF EXISTS dwelling_count,
    DROP COLUMN IF EXISTS work_tags;
