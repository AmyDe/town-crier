-- +goose NO TRANSACTION
-- +goose Up
CREATE INDEX CONCURRENTLY IF NOT EXISTS application_locations_work_tags
    ON application_locations USING gin (work_tags);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS application_locations_work_tags;
