-- +goose Up
ALTER TABLE application_locations ADD COLUMN work_tags text[];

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

DROP TRIGGER application_locations_sync_update ON applications;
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

UPDATE application_locations l
SET work_tags = a.work_tags
FROM applications a
WHERE a.authority_code = l.authority_code
  AND a.planit_name = l.planit_name
  AND a.work_tags IS NOT NULL;

-- +goose Down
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
                    (authority_code, planit_name, uid, area_id, location, app_state, start_date)
                VALUES
                    (NEW.authority_code, NEW.planit_name, NEW.uid, NEW.area_id, NEW.location, NEW.app_state, NEW.start_date)
                ON CONFLICT (authority_code, planit_name) DO UPDATE SET
                    uid = EXCLUDED.uid,
                    area_id = EXCLUDED.area_id,
                    location = EXCLUDED.location,
                    app_state = EXCLUDED.app_state,
                    start_date = EXCLUDED.start_date;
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
          OR OLD.start_date IS DISTINCT FROM NEW.start_date)
    EXECUTE FUNCTION application_locations_sync();

ALTER TABLE application_locations DROP COLUMN IF EXISTS work_tags;
