-- +goose NO TRANSACTION
-- +goose Up

-- Serves the admin hide-rule postcode preview and counts. The expression must
-- match applications.PostcodeFlat exactly. CONCURRENTLY avoids blocking polling
-- writes (see 0028). A failed build can leave an INVALID index that IF NOT
-- EXISTS will not replace: DROP INDEX CONCURRENTLY it, then rerun.
CREATE INDEX CONCURRENTLY IF NOT EXISTS applications_postcode_flat
    ON applications ((replace(address_key(coalesce(postcode, '')), ' ', '')));

-- +goose Down

DROP INDEX CONCURRENTLY IF EXISTS applications_postcode_flat;
