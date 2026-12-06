-- +goose NO TRANSACTION
-- +goose Up

-- Serves the admin hide-rule postcode preview and counts. The expression must
-- match applications.PostcodeFlat exactly. CONCURRENTLY avoids blocking polling
-- writes (see 0028). A failed CONCURRENTLY build leaves an INVALID index that
-- IF NOT EXISTS would skip, so drop it first.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_index i
        JOIN pg_class c ON c.oid = i.indexrelid
        WHERE c.relname = 'applications_postcode_flat' AND NOT i.indisvalid
    ) THEN
        DROP INDEX applications_postcode_flat;
    END IF;
END
$$;
-- +goose StatementEnd

CREATE INDEX CONCURRENTLY IF NOT EXISTS applications_postcode_flat
    ON applications ((replace(address_key(coalesce(postcode, '')), ' ', '')));

-- +goose Down

DROP INDEX CONCURRENTLY IF EXISTS applications_postcode_flat;
