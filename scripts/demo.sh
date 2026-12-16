#!/usr/bin/env bash
source "$(dirname "$0")/common.sh"
mkdir -p results/current
exec > >(tee results/current/demo.txt) 2>&1
bash scripts/start.sh
bash scripts/fixture.sh
base=http://localhost:8080/api/v1
token=$(curl -fsS -H 'Content-Type: application/json' -d "$(jq -nc --arg l "$ADMIN_LOGIN" --arg p "$ADMIN_PASSWORD" '{login:$l,password:$p}')" "$base/auth/login" | jq -er .token)
api(){ curl -fsS -H "Authorization: Bearer $token" "$@"; }
redis DEL cache:report:route-delays:v1
for expected in postgres cache; do api -D results/current/headers -o results/current/report-$expected.json "$base/analytics/route-delays"; grep -qi "^X-Cache-Source: $expected" results/current/headers; done
cmp results/current/report-postgres.json results/current/report-cache.json
# emulator sends actual GPS to MongoDB and Redis
 dc --profile demo run --rm gps-emulator -count 2
api "$base/analytics/telemetry-daily" | jq .
api "$base/vehicles/nearby?lat=55.0302&lon=82.9202&radius_m=500" | jq -e 'length>0'
route=$(pg -Atc "SELECT id FROM routes WHERE number='RGR-1'")
api "$base/routes/$route/state" | jq .
# wait for monitor to detect missing GPS, then resume
sleep "$((TELEMETRY_SECONDS+6))"
api "$base/incidents?status=OPEN" | jq .
dc --profile demo run --rm gps-emulator -count 1
# Redis failure: restore even if assertion fails
trap 'dc start redis' EXIT
dc stop redis
api -D results/current/fallback.headers "$base/analytics/route-delays" >/dev/null
grep -qi '^X-Cache-Source: postgres' results/current/fallback.headers
code=$(curl -sS -o results/current/redis-error.json -w '%{http_code}' -H "Authorization: Bearer $token" "$base/vehicles/nearby?lat=55&lon=82&radius_m=500")
[[ $code == 503 ]]
dc start redis
for i in $(seq 1 30); do if redis PING | grep -q PONG; then break; fi; sleep 1; done
redis ACL GETUSER app
api "$base/vehicles/nearby?lat=55&lon=82&radius_m=500" >/dev/null
trap - EXIT
pg -c 'SELECT application_name,state,sync_state FROM pg_stat_replication;'
dc exec -T mongo1 mongosh --quiet --eval 'rs.status().members.map(m=>({name:m.name,state:m.stateStr}))'
echo 'Demo checks passed'
