# Архитектура RGR

```mermaid
flowchart TD
  P[Пассажир] --> API[Go HTTP API]
  D[Диспетчер / администратор / Swagger] --> API
  E[GPS-эмулятор] --> API
  API --> S[Сервисы и репозитории]
  S --> PG[(PostgreSQL primary)]
  PG -->|WAL async| PR[(Physical standby)]
  PG -->|pg_dump| B[Backup]
  S --> M[(MongoDB replica set)]
  M --> M2[(Secondary 1)]
  M --> M3[(Secondary 2)]
  S --> R[(Redis standalone)]
  R --> A[AOF / RDB]
  W[Monitor 5 sec] --> PG
```

PostgreSQL владеет справочниками, рейсами, инцидентами и временем последнего принятого GPS для мониторинга. MongoDB владеет историей измерений, Redis — оперативной проекцией и кэшем. Запись GPS последовательная, не распределённая транзакция. Реплика PostgreSQL асинхронна, автоматического promotion нет. MongoDB выбирает primary при наличии большинства. Redis не реплицируется.
