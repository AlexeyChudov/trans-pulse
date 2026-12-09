# Лабораторная работа 8: Redis, кэш и последние координаты

## Быстрый запуск

```bash
cd lab8
cp .env.example .env
docker compose up -d --build
docker compose --profile seed run --rm seed
docker compose --profile bootstrap run --rm create-admin
```

После `seed` создайте администратора разовой командой выше: логин и пароль берутся из `ADMIN_LOGIN` и `ADMIN_PASSWORD` в `lab8/.env`. API доступен на `http://localhost:8080`, проверка — `GET /health`. Инфраструктура запускается без сидирования: это полезно для проверки миграций на чистой базе. Генератор — отдельный, воспроизводимый шаг с фиксированным `--seed 42`.

Для ресурсоёмкого опыта (3 млн рейсов) используется отдельный профиль, который не запускается обычной командой:

```bash
docker compose --profile experiments run --rm load-seed
```

Пароли хранятся только в `lab8/.env`, который игнорируется Git. Не используйте в значениях паролей символы `@`, `:`, `/`, `?`, `#`, пока не закодируете их для DSN/URI.

## Шесть бизнес-endpoints

| Endpoint | Хранилище и назначение |
| --- | --- |
| `POST /api/v1/trips/{id}/start` | PostgreSQL: изменение статуса рейса; инвалидирует отчёт. |
| `POST /api/v1/incidents/{id}/case` | PostgreSQL + MongoDB: проверяет инцидент и создаёт его карточку. |
| `GET /api/v1/analytics/route-delays` | PostgreSQL + Redis: аналитический отчёт cache-aside. |
| `GET /api/v1/vehicles/{id}/telemetry` | MongoDB: аналитика истории координат за период. |
| `POST /api/v1/vehicles/{id}/position` | Redis: сохраняет последнюю координату. |
| `GET /api/v1/vehicles/nearby` | Redis: геопоиск ближайших транспортных средств. |

JWT нужен всем шести endpoint; роли `DISPATCHER` и `ADMIN` могут читать/писать позиции и отчёт. Формат ошибок единый: `{"error":{"code":"invalid_input","message":"..."}}`.

Полная схема данных — [data-ownership.md](data-ownership.md), будущие события — [events.md](events.md), отказные сценарии и демонстрация — [demo.md](demo.md). Контракт HTTP находится в [OpenAPI](../api/openapi.yaml).
