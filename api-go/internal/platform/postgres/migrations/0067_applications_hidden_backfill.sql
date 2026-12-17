-- +goose NO TRANSACTION
-- +goose Up

SELECT count(reflag_rule_applications(h)) FROM address_hides h;
ANALYZE applications (hidden);
ANALYZE application_locations (hidden);

-- +goose Down
SELECT 1;
