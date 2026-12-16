# TransPulse — РГР

Учебный стенд мониторинга автобусов: Go REST API, PostgreSQL primary + physical standby, MongoDB Replica Set (3 узла), Redis standalone. Веб-интерфейса нет; Swagger UI используется для HTTP API.

## Запуск

Требуются Docker Engine + Compose v2, Bash, curl, jq, Python 3, доступ к registry и Go proxy при первой сборке. Из корня:

```bash
bash scripts/start.sh
bash scripts/fixture.sh
```

Swagger: http://localhost:8081; API: http://localhost:8080/api/v1; health: http://localhost:8080/health. Учётные данные администратора в `deploy/.env` (создаётся из шаблона). Не публикуйте порты БД; MongoDB без auth на изолированной сети Compose, только для учебного стенда. Пароли в шаблоне демонстрационные; для PostgreSQL роли `course_app`, `course_analyst` фиксированы политиками миграции.

```bash
bash scripts/demo.sh
bash scripts/transaction.sh
bash scripts/cache-benchmark.sh
bash scripts/replication.sh
bash scripts/backup.sh
bash scripts/restore.sh results/backups/<file>.dump
```

GPS: `docker compose --env-file deploy/.env -f deploy/compose.yaml --profile demo run --rm gps-emulator -mode normal -count 6` (режимы normal, delay, silence). Для демонстрации задержки fixture задаёт плановый старт на 10 минут раньше фактического; монитор использует отклонение начала или превышение планового окончания, а не ETA.

Нагрузочный генератор **удаляет данные PostgreSQL**; запускайте только на отдельном чистом учебном стенде с остановленным API. Профили `seed` и `experiments` — 100 тыс. и 3 млн рейсов соответственно. После генерации повторно создайте администратора, запустите API; MongoDB/Redis должны быть чистыми, иначе идентификаторы могут относиться к старому набору. `LAB8_DEMO=1 bash scripts/benchmark.sh` измеряет семь планов до/после индекса.

Документы: [отчёт](docs/report.md), [архитектура](docs/api/architecture.md), [план защиты](docs/demo.md), [требования](docs/requirements.md), [события](docs/events.md), [OpenAPI](docs/api/openapi.yaml).

**Статус проверки:** исходники и конфигурация подготовлены, но Docker и Go 1.26 в среде подготовки недоступны. Сборка, миграции и интеграционные сценарии требуют проверки на целевом компьютере. Исторические результаты в `results/historical` не являются результатами этого стенда.
