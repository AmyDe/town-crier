-- +goose NO TRANSACTION
-- +goose Up

-- Runs outside the column-add transaction so it holds only row locks, not the
-- ACCESS EXCLUSIVE lock of 0062, and is a no-op when re-run.
UPDATE application_locations l
SET work_tags = a.work_tags
FROM applications a
WHERE a.authority_code = l.authority_code
  AND a.planit_name = l.planit_name
  AND a.work_tags IS NOT NULL
  AND l.work_tags IS DISTINCT FROM a.work_tags;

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
