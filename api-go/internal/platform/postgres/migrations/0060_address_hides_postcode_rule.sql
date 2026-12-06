-- +goose Up
ALTER TABLE address_hides
    ADD COLUMN postcode_key text,
    ADD COLUMN number_key   text,
    ALTER COLUMN authority_code DROP NOT NULL,
    ALTER COLUMN address        DROP NOT NULL,
    ALTER COLUMN address_key    DROP NOT NULL,
    ADD CONSTRAINT address_hides_one_kind CHECK (
        (authority_code IS NOT NULL AND address IS NOT NULL AND address_key IS NOT NULL
            AND postcode_key IS NULL AND number_key IS NULL)
        OR
        (authority_code IS NULL AND address IS NULL AND address_key IS NULL
            AND postcode_key IS NOT NULL AND number_key IS NOT NULL)
    ),
    ADD CONSTRAINT address_hides_keys_regex_safe CHECK (
        (postcode_key IS NULL OR postcode_key ~ '^[a-z0-9]+ [a-z0-9]+$')
        AND (number_key IS NULL OR number_key ~ '^[0-9]{1,4}[a-z]?$')
    ),
    ADD CONSTRAINT address_hides_postcode_number_key UNIQUE (postcode_key, number_key);

-- +goose Down
DELETE FROM address_hides WHERE postcode_key IS NOT NULL;
ALTER TABLE address_hides
    DROP CONSTRAINT address_hides_postcode_number_key,
    DROP CONSTRAINT address_hides_keys_regex_safe,
    DROP CONSTRAINT address_hides_one_kind,
    DROP COLUMN postcode_key,
    DROP COLUMN number_key,
    ALTER COLUMN authority_code SET NOT NULL,
    ALTER COLUMN address        SET NOT NULL,
    ALTER COLUMN address_key    SET NOT NULL;
