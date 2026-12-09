# Демонстрация и отказные сценарии

Все команды выполняются из `lab8` после запуска и сидирования. Сначала получите JWT администратора и подставьте его в `TOKEN`.

```bash
TOKEN=...                         # JWT из POST /api/v1/auth/login
AUTH="Authorization: Bearer $TOKEN"
curl -i -H "$AUTH" http://localhost:8080/api/v1/analytics/route-delays
curl -i -H "$AUTH" http://localhost:8080/api/v1/analytics/route-delays
```

В первом ответе будет `X-Cache-Source: postgres` (cache miss), во втором — `cache` (hit). Вызов `POST /api/v1/trips/{id}/start`, `complete` или `cancel` удаляет ключ; следующий отчёт снова придёт из PostgreSQL.

```bash
curl -X POST http://localhost:8080/api/v1/vehicles/1/position -H "$AUTH" \
  -H 'Content-Type: application/json' -d '{"latitude":55.0302,"longitude":82.9204}'
curl -H "$AUTH" 'http://localhost:8080/api/v1/vehicles/nearby?lat=55.0302&lon=82.9204&radius_m=500'
```

Проверка ACL и AOF:

```bash
docker compose exec redis redis-cli --no-auth-warning -a "$REDIS_ADMIN_PASSWORD" ACL GETUSER app
docker compose restart redis
# после restart повторите GET nearby: последняя записанная позиция остаётся
```

### Отказы

| Сценарий | Признак | Действия и ожидаемое поведение |
| --- | --- | --- |
| Redis остановлен | `GET /vehicles/nearby` и `POST /position` отвечают `503 unavailable` | нет записи в PostgreSQL/Mongo, данных не теряется; `GET /analytics/route-delays` продолжает работать с `X-Cache-Source: postgres`. Вернуть `docker compose start redis`; ACL сохранится, так как её заново выставляет `redis-init` при чистом запуске. |
| PostgreSQL остановлен | отчёт и операции с рейсами не выполняются | вернуть `docker compose start postgres`; проверить `/health`, затем отчёт. Redis-кэш не считается источником истины. |
| MongoDB остановлен | телеметрия и карточки инцидентов возвращают контролируемую ошибку | вернуть `docker compose start mongo`; затем повторить запрос. |
| Redis перезапущен | краткий разрыв Redis endpoint | AOF с `appendfsync everysec` восстанавливает данные; допустима потеря максимум около секунды последних live-координат. |

Эксперимент с вытеснением выполняется только на отдельном стенде: оставьте в `redis.conf` `maxmemory 64mb` и `allkeys-lru`, создайте много `cache:*` ключей через `redis-cli`, затем проверьте `INFO stats` (`evicted_keys`) и повторите аналитический endpoint. При вытеснении будет cache miss и пересчёт из PostgreSQL.
