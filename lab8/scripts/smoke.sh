#!/usr/bin/env sh
# Проверка после docker compose up -d --build. Нужны curl и jq.
set -eu

base=${BASE_URL:-http://localhost:8080/api/v1}
: "${ADMIN_LOGIN:?задайте ADMIN_LOGIN}"
: "${ADMIN_PASSWORD:?задайте ADMIN_PASSWORD}"

token=$(curl -fsS -X POST "$base/auth/login" -H 'Content-Type: application/json' \
  -d "{\"login\":\"$ADMIN_LOGIN\",\"password\":\"$ADMIN_PASSWORD\"}" | jq -r .token)
auth="Authorization: Bearer $token"

echo '1. PostgreSQL -> Redis cache-aside (первый запрос postgres, второй cache):'
curl -sS -D - -o /dev/null "$base/analytics/route-delays" -H "$auth" | grep -i X-Cache-Source
curl -sS -D - -o /dev/null "$base/analytics/route-delays" -H "$auth" | grep -i X-Cache-Source

: "${VEHICLE_ID:?задайте существующий VEHICLE_ID}"
echo '2. Атомарное сохранение координат и геопоиск Redis:'
curl -fsS -X POST "$base/vehicles/$VEHICLE_ID/position" -H "$auth" -H 'Content-Type: application/json' \
  -d '{"latitude":55.0302,"longitude":82.9204}'
curl -fsS "$base/vehicles/nearby?lat=55.0302&lon=82.9204&radius_m=500" -H "$auth"
