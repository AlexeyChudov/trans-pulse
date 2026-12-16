-- +goose Up
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='course_app') THEN
-- Выполняется от администратора ПОСЛЕ миграций (таблицы проекта лежат в схеме app).
-- Права на таблицы приложению и аналитику уже выданы шаблоном (ALTER DEFAULT PRIVILEGES в 01-initialize-cluster.sh).


-- 1. Аналитик не видит хэши паролей: вместо права на всю таблицу — права на столбцы
REVOKE SELECT ON users FROM course_analyst;
GRANT SELECT (id, login, role, is_active, created_at) ON users TO course_analyst;

-- 2. Инциденты не удаляются (правило предметной области)
REVOKE DELETE ON incidents FROM course_app;

-- 3. RLS на incidents: диспетчер закрывает инцидент только от своего имени.
--    Приложение перед работой сообщает, кто пользователь:  SET app.user_id = '3';
--    Администратор (суперпользователь) политиками не ограничивается.
ALTER TABLE incidents ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS incidents_read ON incidents;
DROP POLICY IF EXISTS incidents_create ON incidents;
DROP POLICY IF EXISTS incidents_resolve ON incidents;
CREATE POLICY incidents_read ON incidents FOR SELECT TO course_app, course_analyst USING (true);
CREATE POLICY incidents_create ON incidents FOR INSERT TO course_app WITH CHECK (status = 'OPEN');
CREATE POLICY incidents_resolve ON incidents FOR UPDATE TO course_app
    USING (status = 'OPEN')
    WITH CHECK (status = 'RESOLVED'
                AND resolved_by_user_id = nullif(current_setting('app.user_id', true), '')::bigint);


END IF; END $$;
-- +goose StatementEnd
-- +goose Down
DROP POLICY IF EXISTS incidents_read ON incidents;
DROP POLICY IF EXISTS incidents_create ON incidents;
DROP POLICY IF EXISTS incidents_resolve ON incidents;
ALTER TABLE incidents DISABLE ROW LEVEL SECURITY;
