-- +goose Up

ALTER TABLE seo_pages DROP CONSTRAINT seo_pages_kind_check;
ALTER TABLE seo_pages ADD CONSTRAINT seo_pages_kind_check
    CHECK (kind IN ('hub','towns','authority','town','leads','trade'));
ALTER TABLE seo_pages
    ADD COLUMN trade_counts     jsonb NOT NULL DEFAULT '[]',
    ADD COLUMN authority_counts jsonb NOT NULL DEFAULT '[]';

-- +goose Down

DELETE FROM seo_town_applications WHERE path LIKE 'leads/%';
DELETE FROM seo_pages WHERE kind IN ('leads','trade');
ALTER TABLE seo_pages DROP COLUMN authority_counts, DROP COLUMN trade_counts;
ALTER TABLE seo_pages DROP CONSTRAINT seo_pages_kind_check;
ALTER TABLE seo_pages ADD CONSTRAINT seo_pages_kind_check
    CHECK (kind IN ('hub','towns','authority','town'));
