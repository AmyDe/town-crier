-- +goose Up
ALTER TABLE watch_zones ADD COLUMN work_tag_groups text[];
-- +goose Down
ALTER TABLE watch_zones DROP COLUMN IF EXISTS work_tag_groups;
