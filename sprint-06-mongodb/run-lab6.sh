#!/usr/bin/env bash
# Запуск Go-экспериментов ЛР6 внутри сети sprint06_mongodb_network
# по полному seed-list URI Replica Set.
set -euo pipefail

cd "$(dirname "$0")/.."
set -a
. ./sprint-06-mongodb/.env
set +a

APP_URI="mongodb://${MONGO_APP_USERNAME}:${MONGO_APP_PASSWORD}@mongo1:27017,mongo2:27017,mongo3:27017/${MONGO_APP_DATABASE}?replicaSet=${MONGO_REPLICA_SET}&authSource=${MONGO_APP_DATABASE}&retryWrites=true&w=majority"
ADMIN_URI="mongodb://${MONGO_ROOT_USERNAME}:${MONGO_ROOT_PASSWORD}@mongo1:27017,mongo2:27017,mongo3:27017/admin?replicaSet=${MONGO_REPLICA_SET}&authSource=admin"

echo "=== Сборка статического бинарника ./cmd/lab6 ==="
CGO_ENABLED=0 go build -o /tmp/lab6-bin ./cmd/lab6
trap 'rm -f /tmp/lab6-bin' EXIT

echo "=== Генерация тестовых данных (-seed) ==="
docker run --rm \
  --network sprint06_mongodb_network \
  -v /tmp/lab6-bin:/lab6:ro \
  -e MONGO_APP_DATABASE="${MONGO_APP_DATABASE}" \
  -e LAB6_MONGO_URI="${APP_URI}" \
  alpine:latest /lab6 -seed

echo "=== Запуск экспериментов (части 1–6) ==="
docker run --rm \
  --network sprint06_mongodb_network \
  -v /tmp/lab6-bin:/lab6:ro \
  -e MONGO_APP_DATABASE="${MONGO_APP_DATABASE}" \
  -e LAB6_MONGO_URI="${APP_URI}" \
  -e LAB6_ADMIN_URI="${ADMIN_URI}" \
  alpine:latest /lab6 2>&1 | tee sprint-06-mongodb/artifacts/lab6_go_output.txt
