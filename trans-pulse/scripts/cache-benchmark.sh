#!/usr/bin/env bash
source "$(dirname "$0")/common.sh"
mkdir -p results/current
base=http://localhost:8080/api/v1
token=$(curl -fsS -H 'Content-Type: application/json' -d "$(jq -nc --arg l "$ADMIN_LOGIN" --arg p "$ADMIN_PASSWORD" '{login:$l,password:$p}')" "$base/auth/login" | jq -er .token)
echo 'source,seconds' > results/current/cache.csv
for i in $(seq 1 20); do
 redis DEL cache:report:route-delays:v1 >/dev/null
 for source in postgres cache; do
  t=$(curl -fsS -H "Authorization: Bearer $token" -D results/current/cache.headers -o results/current/cache-$source.json -w '%{time_total}' "$base/analytics/route-delays")
  grep -qi "^X-Cache-Source: $source" results/current/cache.headers
  echo "$source,$t" >> results/current/cache.csv
 done
 cmp results/current/cache-postgres.json results/current/cache-cache.json
done
python3 - <<'PY'
import csv,statistics,math
rows=list(csv.DictReader(open('results/current/cache.csv')))
for source in ['postgres','cache']:
 x=sorted(float(r['seconds'])*1000 for r in rows if r['source']==source)
 print(source,'n=',len(x),'median_ms=',statistics.median(x),'p95_ms=',x[math.ceil(.95*len(x))-1])
print('forced hit rate=',sum(r['source']=='cache' for r in rows)/len(rows))
PY
