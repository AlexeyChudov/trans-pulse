# План защиты (25 минут)

| Минуты | Действие | Доказательство |
|---|---|---|
| 0–3 | `bash scripts/start.sh`, `bash scripts/fixture.sh` | Compose, health, Swagger; образы предварительно скачаны, время чистой сборки не гарантировано |
| 3–6 | `bash scripts/transaction.sh` | Ограничение уникальности, savepoint, rollback, commit |
| 6–8 | GET `/analytics/route-delays` | SQL-агрегация, PostgreSQL |
| 8–10 | GPS emulator, GET `/analytics/telemetry-daily` | MongoDB `$group` по суткам и автобусам |
| 10–12 | `bash scripts/cache-benchmark.sh` | 20 miss/hit, заголовок, медиана и p95 |
| 12–15 | GET `/routes/{id}/state`, `/vehicles/nearby`, `/incidents` | Hash, GEO, автоматические инциденты; пауза >30 с, возобновление GPS |
| 15–18 | `bash scripts/demo.sh` (либо показать блок отказа отдельно) | Redis stop/start, fallback 200, GEO 503, ACL |
| 18–21 | `LAB8_DEMO=1 bash scripts/benchmark.sh` | 7 EXPLAIN ANALYZE BUFFERS до/после; для больших данных заранее подготовить отдельный стенд |
| 21–23 | `bash scripts/replication.sh`, показать backup/restore | WAL, Mongo majority, распределение владения |
| 23–25 | Диаграмма и каталог событий | Outbox, повторная доставка, идемпотентность — планы |

Swagger: авторизоваться через `/auth/login`, вставить token в Authorize. Пассажирские GET открыты. Для демонстрации полной истории и инцидентов используйте `scripts/demo.sh`; он ждёт истечения порога и возобновляет GPS. Не обещать точное время чистой сборки или нагрузки. Сохранить фактические результаты в `results/current` и `results/benchmark`.
