-- +goose NO TRANSACTION
-- +goose Up

-- A failed CONCURRENTLY build leaves an INVALID index that IF NOT EXISTS would
-- then skip, so drop it first.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_index i
        JOIN pg_class c ON c.oid = i.indexrelid
        WHERE c.relname = 'application_locations_work_tags' AND NOT i.indisvalid
    ) THEN
        DROP INDEX application_locations_work_tags;
    END IF;
END
$$;
-- +goose StatementEnd

CREATE INDEX CONCURRENTLY IF NOT EXISTS application_locations_work_tags
    ON application_locations USING gin (work_tags);

-- +goose Down

DROP INDEX CONCURRENTLY IF EXISTS application_locations_work_tags;
