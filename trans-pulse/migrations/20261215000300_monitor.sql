-- +goose Up
CREATE TABLE trip_last_gps (trip_id bigint PRIMARY KEY REFERENCES trips(id), measured_at timestamptz NOT NULL);
INSERT INTO users(login,password_hash,role,is_active) VALUES ('system-monitor','disabled','DISPATCHER',false) ON CONFLICT(login) DO NOTHING;
CREATE INDEX IF NOT EXISTS idx_incidents_open_type_created ON incidents(type,created_at DESC) WHERE status='OPEN';
-- +goose Down
DROP TABLE trip_last_gps;
DROP INDEX IF EXISTS idx_incidents_open_type_created;
DELETE FROM users WHERE login='system-monitor' AND NOT EXISTS (SELECT 1 FROM incidents WHERE resolved_by_user_id=users.id);
