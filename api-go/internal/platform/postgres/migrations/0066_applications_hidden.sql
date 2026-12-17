-- +goose Up
ALTER TABLE applications ADD COLUMN hidden boolean NOT NULL DEFAULT false;
ALTER TABLE application_locations ADD COLUMN hidden boolean NOT NULL DEFAULT false;

CREATE FUNCTION postcode_rule_covers(postcode_key text, number_key text, address text, postcode text) RETURNS boolean
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  SELECT (replace(address_key(coalesce($4, '')), ' ', '') = replace($1, ' ', '')
          OR address_key(coalesce($3, '')) ~ ('(^| )' || split_part($1, ' ', 1) || ' ?' || split_part($1, ' ', 2) || '( |$)'))
     AND address_key(coalesce($3, '')) ~ ('(^| )' || regexp_replace($2, '^([0-9]+)([a-z])$', '\1 ?\2') || '( |$)')
$$;

CREATE FUNCTION application_hidden(authority_code text, address text, postcode text) RETURNS boolean
LANGUAGE sql STABLE AS $$
  SELECT EXISTS (
    SELECT 1 FROM address_hides h
    WHERE (h.postcode_key IS NULL AND h.authority_code = $1 AND h.address_key = address_key($2))
       OR (h.postcode_key IS NOT NULL AND postcode_rule_covers(h.postcode_key, h.number_key, $2, $3)))
$$;

-- ROW SHARE conflicts with the EXCLUSIVE lock a rule change takes, so a row and
-- a rule written at the same time cannot miss each other.
-- +goose StatementBegin
CREATE FUNCTION applications_set_hidden() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    LOCK TABLE address_hides IN ROW SHARE MODE;
    NEW.hidden := application_hidden(NEW.authority_code, NEW.address, NEW.postcode);
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER applications_set_hidden
    BEFORE INSERT OR UPDATE OF authority_code, address, postcode, hidden ON applications
    FOR EACH ROW EXECUTE FUNCTION applications_set_hidden();

-- SET hidden = hidden fires applications_set_hidden, which recomputes the flag.
-- +goose StatementBegin
CREATE FUNCTION reflag_rule_applications(r address_hides) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    IF r.postcode_key IS NULL THEN
        UPDATE applications a SET hidden = a.hidden
        WHERE a.authority_code = r.authority_code
          AND lower(a.address) LIKE '%' || replace(r.address_key, ' ', '%') || '%'
          AND address_key(a.address) = r.address_key;
    ELSE
        UPDATE applications a SET hidden = a.hidden
        WHERE (lower(a.address) LIKE '%' || split_part(r.postcode_key, ' ', 1) || '%' || split_part(r.postcode_key, ' ', 2) || '%'
               OR replace(address_key(coalesce(a.postcode, '')), ' ', '') = replace(r.postcode_key, ' ', ''))
          AND postcode_rule_covers(r.postcode_key, r.number_key, a.address, a.postcode);
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION address_hides_lock() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    LOCK TABLE address_hides IN EXCLUSIVE MODE;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER address_hides_lock BEFORE INSERT OR UPDATE OR DELETE ON address_hides
    FOR EACH STATEMENT EXECUTE FUNCTION address_hides_lock();

-- +goose StatementBegin
CREATE FUNCTION address_hides_reflag() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP <> 'INSERT' THEN PERFORM reflag_rule_applications(OLD); END IF;
    IF TG_OP <> 'DELETE' THEN PERFORM reflag_rule_applications(NEW); END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER address_hides_reflag AFTER INSERT OR UPDATE OR DELETE ON address_hides
    FOR EACH ROW EXECUTE FUNCTION address_hides_reflag();

DROP TRIGGER application_locations_sync_update ON applications;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION application_locations_sync() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    sync_on boolean;
BEGIN
    SELECT thin_sync INTO sync_on FROM read_path_control WHERE id;
    IF NOT COALESCE(sync_on, false) THEN
        IF TG_OP <> 'DELETE' AND NEW.hidden THEN
            UPDATE application_locations SET hidden = true
            WHERE authority_code = NEW.authority_code AND planit_name = NEW.planit_name;
        END IF;
        RETURN NULL;
    END IF;

    -- A failed thin write must never abort the poll upsert that fired this trigger,
    -- except for a hidden application, which must not be left visible.
    BEGIN
        IF TG_OP = 'DELETE'
           OR (TG_OP = 'UPDATE' AND (OLD.authority_code IS DISTINCT FROM NEW.authority_code
                                     OR OLD.planit_name IS DISTINCT FROM NEW.planit_name)) THEN
            DELETE FROM application_locations
            WHERE authority_code = OLD.authority_code AND planit_name = OLD.planit_name;
        END IF;

        IF TG_OP <> 'DELETE' THEN
            IF NEW.location IS NULL THEN
                DELETE FROM application_locations
                WHERE authority_code = NEW.authority_code AND planit_name = NEW.planit_name;
            ELSE
                INSERT INTO application_locations
                    (authority_code, planit_name, uid, area_id, location, app_state, start_date, work_tags, hidden)
                VALUES
                    (NEW.authority_code, NEW.planit_name, NEW.uid, NEW.area_id, NEW.location, NEW.app_state, NEW.start_date, NEW.work_tags, NEW.hidden)
                ON CONFLICT (authority_code, planit_name) DO UPDATE SET
                    uid = EXCLUDED.uid,
                    area_id = EXCLUDED.area_id,
                    location = EXCLUDED.location,
                    app_state = EXCLUDED.app_state,
                    start_date = EXCLUDED.start_date,
                    work_tags = EXCLUDED.work_tags,
                    hidden = EXCLUDED.hidden;
            END IF;
        END IF;
    EXCEPTION WHEN OTHERS THEN
        IF TG_OP <> 'DELETE' AND NEW.hidden THEN
            RAISE;
        END IF;
        RAISE WARNING 'application_locations sync failed: % (%)', SQLERRM, SQLSTATE;
    END;

    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER application_locations_sync_update
    AFTER UPDATE ON applications
    FOR EACH ROW
    WHEN (OLD.authority_code IS DISTINCT FROM NEW.authority_code
          OR OLD.planit_name IS DISTINCT FROM NEW.planit_name
          OR OLD.uid IS DISTINCT FROM NEW.uid
          OR OLD.area_id IS DISTINCT FROM NEW.area_id
          OR OLD.location IS DISTINCT FROM NEW.location
          OR OLD.app_state IS DISTINCT FROM NEW.app_state
          OR OLD.start_date IS DISTINCT FROM NEW.start_date
          OR OLD.work_tags IS DISTINCT FROM NEW.work_tags
          OR OLD.hidden IS DISTINCT FROM NEW.hidden)
    EXECUTE FUNCTION application_locations_sync();

-- +goose Down
DROP TRIGGER IF EXISTS address_hides_reflag ON address_hides;
DROP TRIGGER IF EXISTS address_hides_lock ON address_hides;
DROP TRIGGER IF EXISTS applications_set_hidden ON applications;
DROP TRIGGER IF EXISTS application_locations_sync_update ON applications;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION application_locations_sync() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    sync_on boolean;
BEGIN
    SELECT thin_sync INTO sync_on FROM read_path_control WHERE id;
    IF NOT COALESCE(sync_on, false) THEN
        RETURN NULL;
    END IF;

    -- A failed thin write must never abort the poll upsert that fired this trigger.
    BEGIN
        IF TG_OP = 'DELETE'
           OR (TG_OP = 'UPDATE' AND (OLD.authority_code IS DISTINCT FROM NEW.authority_code
                                     OR OLD.planit_name IS DISTINCT FROM NEW.planit_name)) THEN
            DELETE FROM application_locations
            WHERE authority_code = OLD.authority_code AND planit_name = OLD.planit_name;
        END IF;

        IF TG_OP <> 'DELETE' THEN
            IF NEW.location IS NULL THEN
                DELETE FROM application_locations
                WHERE authority_code = NEW.authority_code AND planit_name = NEW.planit_name;
            ELSE
                INSERT INTO application_locations
                    (authority_code, planit_name, uid, area_id, location, app_state, start_date, work_tags)
                VALUES
                    (NEW.authority_code, NEW.planit_name, NEW.uid, NEW.area_id, NEW.location, NEW.app_state, NEW.start_date, NEW.work_tags)
                ON CONFLICT (authority_code, planit_name) DO UPDATE SET
                    uid = EXCLUDED.uid,
                    area_id = EXCLUDED.area_id,
                    location = EXCLUDED.location,
                    app_state = EXCLUDED.app_state,
                    start_date = EXCLUDED.start_date,
                    work_tags = EXCLUDED.work_tags;
            END IF;
        END IF;
    EXCEPTION WHEN OTHERS THEN
        RAISE WARNING 'application_locations sync failed: % (%)', SQLERRM, SQLSTATE;
    END;

    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER application_locations_sync_update
    AFTER UPDATE ON applications
    FOR EACH ROW
    WHEN (OLD.authority_code IS DISTINCT FROM NEW.authority_code
          OR OLD.planit_name IS DISTINCT FROM NEW.planit_name
          OR OLD.uid IS DISTINCT FROM NEW.uid
          OR OLD.area_id IS DISTINCT FROM NEW.area_id
          OR OLD.location IS DISTINCT FROM NEW.location
          OR OLD.app_state IS DISTINCT FROM NEW.app_state
          OR OLD.start_date IS DISTINCT FROM NEW.start_date
          OR OLD.work_tags IS DISTINCT FROM NEW.work_tags)
    EXECUTE FUNCTION application_locations_sync();

DROP FUNCTION IF EXISTS address_hides_reflag();
DROP FUNCTION IF EXISTS address_hides_lock();
DROP FUNCTION IF EXISTS reflag_rule_applications(address_hides);
DROP FUNCTION IF EXISTS applications_set_hidden();
DROP FUNCTION IF EXISTS application_hidden(text, text, text);
DROP FUNCTION IF EXISTS postcode_rule_covers(text, text, text, text);

ALTER TABLE application_locations DROP COLUMN IF EXISTS hidden;
ALTER TABLE applications DROP COLUMN IF EXISTS hidden;
