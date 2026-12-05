-- +goose Up
CREATE FUNCTION address_key(text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE
AS $$ SELECT btrim(regexp_replace(lower($1), '[^a-z0-9]+', ' ', 'g')) $$;

CREATE TABLE address_hides (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    authority_code text        NOT NULL,
    address        text        NOT NULL,
    address_key    text        NOT NULL,
    note           text        NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (authority_code, address_key)
);

-- +goose Down
DROP TABLE IF EXISTS address_hides;
DROP FUNCTION IF EXISTS address_key(text);
