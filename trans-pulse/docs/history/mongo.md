> Исторический отчёт отдельного стенда; старые пути относятся к исходному архиву. Результаты перенесены в results/historical.

# Спринт 6. Анализ запросов MongoDB, Bulk API, транзакции и отказоустойчивость Replica Set

Ветка `lab6`: эксперименты реализованы на Go (`cmd/lab6/`) на базе коллекций проекта `trans-pulse` (`incident_cases`, `telemetry_buckets`, `trip_journals`).
Стенд развёрнут по шаблону преподавателя `sprint-06-mongodb/` (3-узловой Replica Set `rs0`, `mongo:8.0.38-noble`, keyfile-аутентификация, пользователи `course_root`/`course_app`/`course_analyst`).
Клиентское Go-приложение запускается внутри Docker-сети `sprint06_mongodb_network` по полному seed-list URI через `sprint-06-mongodb/run-lab6.sh`; артефакты и заполненные журналы лежат в `sprint-06-mongodb/`.

---

## 1. Заполнение шаблонных отчётов и артефакты

- Журнал экспериментов Replica Set: [`sprint-06-mongodb/EXPERIMENT-LOG-TEMPLATE.md`](../../sprint-06-mongodb/EXPERIMENT-LOG-TEMPLATE.md)
- Матрица решений `readConcern` / `writeConcern` / `readPreference`: [`sprint-06-mongodb/CONCERNS-DECISION-TEMPLATE.md`](../../sprint-06-mongodb/CONCERNS-DECISION-TEMPLATE.md)
- Исходные логи прогонов: `sprint-06-mongodb/artifacts/` (`lab6_go_output.txt`, `01_initial_status.txt` .. `07_loss_of_majority.txt`).

*(Примечание: в `sprint-06-mongodb/compose.yaml` образ обновлён с `mongo:8.0.30-noble` до патч-релиза `mongo:8.0.38-noble`, т.к. `8.0.30` не запускается на ядре Linux `7.0.0-43-generic` из-за бага `SERVER-121912`.)*

---

## 2. Анализ и оптимизация двух затратных запросов (`cmd/lab6/exp_queries.go`)

Тестовый объём: `incident_cases` — 25 000 документов, `telemetry_buckets` — 30 000 документов. Каждый замер выполнялся 7 раз (`explain("executionStats")` + клиентский `Find`); в таблице указаны медианы.

### Запрос 1 — открытые карточки инцидентов автобуса №42 (`{vehicle_id: 42, status: "OPEN"}`)

Создан составной индекс `{vehicle_id: 1, status: 1}` (более селективный `vehicle_id` идёт первым).

| Метрика | До индекса | После индекса |
|---|---:|---:|
| План (`winningPlan`) | `COLLSCAN` | `FETCH -> IXSCAN` (`vehicle_id_1_status_1`) |
| `executionTimeMillis` (медиана из 7), мс | 71 | 0 |
| Время на клиенте (медиана из 7), мс | 77.08 | 4.04 |
| `totalDocsExamined` | 25 000 | 44 |
| `totalKeysExamined` | 0 | 44 |
| `nReturned` | 44 | 44 |

Ускорение по клиентскому времени: **19.1x**.

### Запрос 2 — корзины телеметрии автобуса №10 за 48 часов (`{vehicle_id: 10, hour: {$gte: ..., $lt: ...}}`)

Создан уникальный составной индекс `{vehicle_id: 1, hour: 1}` (правило ESR: equality `vehicle_id` перед range `hour`).

| Метрика | До индекса | После индекса |
|---|---:|---:|
| План (`winningPlan`) | `COLLSCAN` | `FETCH -> IXSCAN` (`vehicle_id_1_hour_1`) |
| `executionTimeMillis` (медиана из 7), мс | 57 | 0 |
| Время на клиенте (медиана из 7), мс | 59.97 | 7.02 |
| `totalDocsExamined` | 30 000 | 48 |
| `totalKeysExamined` | 0 | 48 |
| `nReturned` | 48 | 48 |

Ускорение по клиентскому времени: **8.5x**.

---

## 3. Пакетная обработка и сравнение `ordered` / `unordered` (`cmd/lab6/exp_bulk.go`)

- **Bulk API (`bulkOperations`):** два типа операций (`InsertOneModel` + `UpdateOneModel`) в режиме `unordered` (`SetOrdered(false)`). Намеренный дубликат `_id = 100001` вызывает `mongo.BulkWriteException` (`код 11000`), ошибка логируется из `bwe.WriteErrors`, остальные операции выполняются (`inserted=2, matched=3, modified=3`).
- **Сравнение `ordered` vs `unordered` (`compareBulkModes`):**
  1. Ошибка в середине пакета из 100 операций (дубликат на `#49`): `ordered=true` → `inserted=49, ошибок=1`; `ordered=false` → `inserted=99, ошибок=1`.
  2. Смешанный пакет (400 чередующихся `InsertOne` и `UpdateOne`, медиана по 5 запускам): `ordered=true` = **5571.95 мс**, `ordered=false` = **153.43 мс** (ускорение **36.3x** за счёт группировки команд драйвером).

---

## 4. Многошаговая транзакция по двум коллекциям (`cmd/lab6/exp_transactions.go`)

Сценарий: закрытие инцидента (`incident_cases` + `trip_journals`), `readConcern: snapshot`, `writeConcern: majority`, `readPreference: primary`.
1. **Коммит:** обе коллекции обновлены атомарно (`status=CLOSED`, в журнале `2` события).
2. **Откат:** шаг 1 в `incident_cases` проходит, шаг 2 падает из-за отсутствующего журнала — `session.WithTransaction` откатывает транзакцию (`incident_cases.status` остаётся `OPEN`).
3. **Временная ошибка:** фоновая транзакция создаёт реальный `WriteConflict` (`TransientTransactionError=true`) на 1-й попытке; после коммита фоновой транзакции `WithTransaction` автоматически повторяет операцию, и 2-я попытка успешно фиксируется.

---

## 5. Replica Set: отказ Primary, возврат и потеря большинства

1. **Остановка `mongo1` (priority 2):** за ~1 с выбран новый primary `mongo2:27017` (`electionId: ...02`); цикл записей в Go с `retryWrites=true` переключился на `mongo2` без ошибок (задержка единичной записи при переключении `112 ms`); `create-probe.js` подтвердил запись с `w: "majority", j: true`.
2. **Возврат `mongo1`:** сначала вошёл как `SECONDARY`, догнал oplog, затем переизбрался в `PRIMARY` (`electionId: ...03`) по `priority: 2`.
3. **Потеря большинства (остановка `mongo2` и `mongo3`):** оставшийся `mongo1` сложил полномочия (`isWritablePrimary: false, secondary: true`), `create-probe.js` завершился `MongoServerSelectionError`. После возврата `mongo2` и `mongo3` кворум восстановился (`integrity-check.js`: `31` документ, `0` дубликатов).

---

## 6. Влияние индексов на скорость записи и размер хранения (`cmd/lab6/exp_index_impact.go`)

Пакетная вставка `20 000` документов формата `incident_cases` (медиана по 5 прогонам, перед `$collStats` выполнен `fsync`):

| Метрика | Без доп. индексов (`_id_`) | С 4 вторичными индексами (всего 5) |
|---|---:|---:|
| Время вставки (мс) | 1692.68 | 3009.96 |
| Скорость записи (док/сек) | 11 816 | 6 645 |
| Данные на диске (`storageSize`), КБ | 1576 | 1576 |
| Индексы (`totalIndexSize`), КБ | 540 | 2876 |
| Всего на диске (`totalSize`), КБ | 2116 | 4452 |

4 вторичных индекса (`vehicle_id_1_status_1`, `trip_id_1`, `route_id_1_created_at_-1`, `tags_1`) замедлили вставку в **1.78x** (**+78%**) и увеличили размер индексов в **5.3x** (**64.6%** всего места на диске).
