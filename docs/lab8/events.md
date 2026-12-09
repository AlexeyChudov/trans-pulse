# Каталог будущих бизнес-событий

Сейчас события не публикуются во внешнюю очередь: это каталог для следующего этапа. В каждом событии понадобятся `event_id`, `occurred_at`, `aggregate_id`, версия схемы и корреляционный идентификатор.

| Событие | Источник | Потребители |
| --- | --- | --- |
| `trip.started` / `trip.completed` / `trip.cancelled` | PostgreSQL, жизненный цикл рейса | инвалидация отчёта задержек, уведомления диспетчеру. |
| `telemetry.recorded` | MongoDB, новая GPS-точка | контроль отсутствия телеметрии, расчёт ETA. |
| `vehicle.position.updated` | Redis, live-координата | websocket-карта, геозоны. |
| `incident.case.created` / `incident.case.closed` | MongoDB + PostgreSQL | аудит и оповещения. |
