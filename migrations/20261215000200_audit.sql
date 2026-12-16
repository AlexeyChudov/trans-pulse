-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS audit_log (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    db_user TEXT NOT NULL DEFAULT session_user,
    app_user TEXT,
    table_name TEXT NOT NULL,
    row_id BIGINT NOT NULL,
    action TEXT NOT NULL,
    old_value TEXT,
    new_value TEXT
);
DO $$ BEGIN IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='course_app') THEN REVOKE ALL ON audit_log FROM course_app, course_analyst; END IF; END $$;  -- права по умолчанию выдали бы их автоматически
-- Запись идёт через функцию владельца (SECURITY DEFINER): приложение само журнал изменить не может
CREATE OR REPLACE FUNCTION audit_critical() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
BEGIN
    IF TG_TABLE_NAME = 'vehicles' AND NEW.status IS DISTINCT FROM OLD.status THEN
        INSERT INTO audit_log (app_user, table_name, row_id, action, old_value, new_value)
        VALUES (current_setting('app.user_id', true), 'vehicles', NEW.id, 'STATUS_CHANGE', OLD.status, NEW.status);
    ELSIF TG_TABLE_NAME = 'trips' AND NEW.status = 'CANCELLED' AND OLD.status IS DISTINCT FROM 'CANCELLED' THEN
        INSERT INTO audit_log (app_user, table_name, row_id, action, old_value, new_value)
        VALUES (current_setting('app.user_id', true), 'trips', NEW.id, 'TRIP_CANCELLED', OLD.status, NEW.status);
    ELSIF TG_TABLE_NAME = 'incidents' AND NEW.status = 'RESOLVED' AND OLD.status = 'OPEN' THEN
        INSERT INTO audit_log (app_user, table_name, row_id, action, old_value, new_value)
        VALUES (current_setting('app.user_id', true), 'incidents', NEW.id, 'INCIDENT_RESOLVED', OLD.status, NEW.status);
    END IF;
    RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS trg_audit_vehicles ON vehicles;
DROP TRIGGER IF EXISTS trg_audit_trips ON trips;
DROP TRIGGER IF EXISTS trg_audit_incidents ON incidents;
CREATE TRIGGER trg_audit_vehicles AFTER UPDATE ON vehicles FOR EACH ROW EXECUTE FUNCTION audit_critical();
CREATE TRIGGER trg_audit_trips AFTER UPDATE ON trips FOR EACH ROW EXECUTE FUNCTION audit_critical();
CREATE TRIGGER trg_audit_incidents AFTER UPDATE ON incidents FOR EACH ROW EXECUTE FUNCTION audit_critical();

-- +goose StatementEnd
-- +goose Down
DROP TRIGGER IF EXISTS trg_audit_vehicles ON vehicles;
DROP TRIGGER IF EXISTS trg_audit_trips ON trips;
DROP TRIGGER IF EXISTS trg_audit_incidents ON incidents;
DROP FUNCTION IF EXISTS audit_critical();
DROP TABLE IF EXISTS audit_log;
