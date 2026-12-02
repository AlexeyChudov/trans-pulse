# Журнал экспериментов MongoDB Replica Set

## Окружение

- **Дата и время:** 2026-12-02 13:12–13:16 +07 (06:12–06:16 UTC)
- **Участники:** AlexeyChudov (студент)
- **Commit проекта:** `b85f215` (ветка `lab6`)
- **Версия Docker:** Docker 29.1.3 (`build 29.1.3-0ubuntu3~24.04.2`)
- **Версия MongoDB:** `8.0.38` (`mongo:8.0.38-noble`; в `compose.yaml` обновлена с `8.0.30-noble`, так как `8.0.30` блокирует запуск на ядре Linux `7.0.0-43-generic` из-за бага `SERVER-121912`)
- **Replica Set name:** `rs0`
- **Драйвер и его версия:** официальный Go-драйвер `go.mongodb.org/mongo-driver/v2 v2.10.0` (запуск внутри сети `sprint06_mongodb_network`)

## Исходное состояние

Проверка выполнена командой `docker compose --profile tools run --rm --no-deps client /scripts/root-client.sh --file /scripts/status.js` (артефакт: `sprint-06-mongodb/artifacts/01_initial_status.txt`):

| Участник | Роль | Health | Priority | Последняя применённая операция |
|---|---|---:|---:|---|
| `mongo1:27017` | `PRIMARY` | `1` | 2 | `2026-12-02T06:12:07.000Z` |
| `mongo2:27017` | `SECONDARY` | `1` | 1 | `2026-12-02T06:12:07.000Z` (`syncSource: mongo1:27017`) |
| `mongo3:27017` | `SECONDARY` | `1` | 1 | `2026-12-02T06:12:07.000Z` (`syncSource: mongo1:27017`) |

Выбор ролей: `mongo1` имеет `priority: 2`, поэтому стал `PRIMARY` (`electionId: 7fffffff0000000000000001`), а `mongo2` и `mongo3` (`priority: 1`) стали `SECONDARY`.

## Контрольная запись

- **Команда:** `docker compose --profile tools run --rm --no-deps client /scripts/app-client.sh --file /scripts/create-probe.js` (`artifacts/02_create_probe.txt`)
- **`writeConcern`:** `{ w: "majority", j: true, wtimeout: 5000 }`
- **Результат:** `acknowledged: true`, `insertedId: ObjectId('6b0fb6bf5c14a8c619e165e8')`, `marker: "probe-2026-12-02T06:12:15.256Z-6b0fb6bf5c14a8c619e165e7"`, `primary: "mongo1:27017"`
- **Чтение с primary:** подтверждено через `integrity-check.js` (`documentCount: 1`, `duplicateMarkers: []`, `artifacts/04_integrity_check.txt`)
- **Чтение с secondary:** выполнено через `read-probes.js` (`readPreference: "secondaryPreferred"`, `readConcern: "majority"`, `returnedDocuments: 1`, `artifacts/03_read_probes.txt`)

## Остановка текущего primary

Параллельно с остановкой `mongo1` был запущен цикл контрольных записей Go-приложения в сети `sprint06_mongodb_network` (раз в секунду в `replication_probe` с `retryWrites=true`, `w: "majority"`, лог в `artifacts/05_failover.txt` и `artifacts/06_go_failover_probe.txt`):

| Время (UTC) | Действие или наблюдение | Доказательство |
|---|---|---|
| `06:14:15` | Зафиксирован текущий primary `mongo1:27017` (`electionId: ...01`) | `status.js` (`05_failover.txt`) |
| `06:14:24` | Запущена остановка `mongo1` (`docker compose stop mongo1`) | `05_failover.txt`; запись #03 Go прошла на `mongo1:27017` за `10ms` |
| `06:14:24–06:14:25` | `mongo1` снял с себя роль (`stepDown`), начались выборы | Переключение драйвера на `mongo2:27017` (`06_go_failover_probe.txt`) |
| `06:14:25` | Выбран новый primary `mongo2:27017` (`electionId: ...02`) | Запись #04 Go прошла на `mongo2:27017` за `112ms` (`06_go_failover_probe.txt`) |
| `06:14:52–06:14:57` | Приложение и `create-probe.js` стабильно пишут на новый primary | `create-probe.js`: `acknowledged: true`, `primary: "mongo2:27017"` (`05_failover.txt`) |

- **Продолжительность отсутствия primary:** ~1 с при плановой остановке `docker compose stop` (graceful stepDown); запись #04 завершилась за `112 ms`.
- **Новый primary:** `mongo2:27017` (`electionId: 7fffffff0000000000000002`), `mongo3:27017` остался `SECONDARY` (`syncSource: mongo2:27017`).
- **Ошибка приложения во время выборов:** `0` ошибок для вызывающего кода (ни одна запись из 29 в цикле Go не упала).
- **Поведение retryable writes:** при включённом `retryWrites=true` официальный Go-драйвер автоматически обнаружил смену топологии и повторил операцию вставки на новом `PRIMARY` (`mongo2:27017`), увеличив задержку единичного запроса до `112 ms` без потери данных.

## Возврат остановленного участника

- **Команда запуска:** `docker compose start mongo1` (`06:14:58 UTC`)
- **Роль после возврата:** в `06:15:04` (сразу после старта) `mongo1:27017` присоединился как `SECONDARY` (`syncSource: mongo2:27017`); к `06:15:19` из-за более высокого `priority: 2` `mongo1` инициировал повторные выборы (`electionId: 7fffffff0000000000000003`) и вернул себе роль `PRIMARY` (ожидаемое поведение).
- **Состояние синхронизации:** `mongo1` догнал oplog (`lastApplied: 2026-12-02T06:14:57.000Z`, а после возврата в `PRIMARY` на `06:15:13.000Z` все три узла имели одинаковый `lastApplied`).
- **Результат проверки контрольной записи:** все записи, сделанные на `mongo2` во время отсутствия `mongo1`, сохранились и реплицировались на `mongo1`.

## Потеря большинства

Артефакт: `sprint-06-mongodb/artifacts/07_loss_of_majority.txt`.

- **Какие два участника остановлены:** оба secondary относительно текущего primary — `mongo2` и `mongo3` (`docker compose stop mongo2 mongo3`).
- **Результат записи:** `create-probe.js` завершился ошибкой `MongoServerSelectionError` (доступного primary для записи нет).
- **Почему primary отсутствует:** при остановке 2 из 3 голосующих участников остаётся только 1 голос из требуемых 2 (нет кворума/большинства). Оставшийся `mongo1` принудительно сложил полномочия: прямой запрос `db.hello()` к `mongo1` показал `isWritablePrimary: false, secondary: true, primary: undefined`.
- **Как восстановлено большинство:** после `docker compose start mongo2 mongo3` кворум восстановился, `mongo1` снова стал `PRIMARY` (`electionId: 7fffffff0000000000000004`), `mongo2` и `mongo3` — `SECONDARY`; `integrity-check.js` подтвердил `documentCount: 31` и `duplicateMarkers: []`.

## Read/write concerns

Подробная матрица решений зафиксирована в [CONCERNS-DECISION-TEMPLATE.md](CONCERNS-DECISION-TEMPLATE.md).

- **Выбранный `readPreference`:** `primary` для транзакций и чтения сразу после записи; `secondaryPreferred` для некритичной аналитики.
- **Выбранный `readConcern`:** `snapshot` для многошаговых транзакций, `majority` для чтения после записи и аналитики, `local` для потокового приёма телеметрии.
- **Выбранный `writeConcern`:** `{ w: "majority", j: true, wtimeout: 5000 }` для критичных записей, `{ w: "majority" }` для транзакций, `{ w: 1 }` для высокочастотной GPS-телеметрии.
- **Влияние на согласованность:** `snapshot` + `majority` исключают грязные чтения и гарантируют, что подтверждённые операции не пропадут при смене primary.
- **Влияние на доступность и задержку:** `majority` требует живого кворума (минимум 2 из 3 узлов) и добавляет задержку репликации/журналирования, тогда как `w: 1` для телеметрии минимизирует задержку, а `secondaryPreferred` сохраняет чтение аналитики даже без primary.

## Итоги и ограничения

- Обязательная часть и дополнительные эксперименты выполнены на стенде `sprint-06-mongodb` с помощью Go-приложения (`cmd/lab6`) внутри сети `sprint06_mongodb_network` по полному seed-list URI (`artifacts/lab6_go_output.txt`):
  - оптимизация двух запросов: ускорение клиентской медианы **19.1x** (`incident_cases`: `77.08 → 4.04 мс`, `25000 → 44` docsExamined) и **8.5x** (`telemetry_buckets`: `59.97 → 7.02 мс`, `30000 → 48` docsExamined);
  - `BulkWrite` с `InsertOneModel` + `UpdateOneModel` (`ordered=false`), обработкой дубликата (`код 11000`), а также сравнение `ordered` vs `unordered` (ошибка на 49-й операции: `49` vs `99`; смешанный батч: **36.3x** быстрее при `unordered`);
  - многошаговая транзакция по `incident_cases` + `trip_journals`: коммит, откат при падении на шаге 2 и автоматический повтор при реальном `WriteConflict` (`TransientTransactionError=true`);
  - оценка влияния 4 вторичных индексов: замедление вставки в **1.78x** (`+78%`), рост размера индексов в **5.3x** (с `540 КБ` до `2876 КБ`, `64.6%` места на диске).
- **Ограничение окружения:** в `sprint-06-mongodb/compose.yaml` тег образа изменён с `mongo:8.0.30-noble` на `mongo:8.0.38-noble`, так как `8.0.30` содержит жёсткую блокировку запуска на Linux kernel `>= 6.19` (`SERVER-121912`), а на стенде используется ядро `7.0.0-43-generic`.
