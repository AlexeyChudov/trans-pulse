#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

compose=(docker compose -p trans-pulse-lab7 -f docker-compose.sharded.yml)
uri=mongodb://127.0.0.1:27017/trans_pulse_lab7

if [[ ${1:-} == refresh ]]; then
    "${compose[@]}" exec -T router mongosh --quiet --norc "$uri" --file /lab7/materialize.js
    exit
fi
if [[ $# != 0 ]]; then
    echo "Использование: bash lab7/run.sh [refresh]" >&2
    exit 2
fi

wait_for() {
    local service=$1 expression=$2
    for attempt in {1..45}; do
        if "${compose[@]}" exec -T "$service" mongosh --quiet --norc --eval "$expression" >/dev/null 2>&1; then
            return
        fi
        sleep 1
    done
    echo "MongoDB не готова: $service" >&2
    "${compose[@]}" logs --tail 20 "$service" >&2
    return 1
}

init_rs() {
    local service=$1 rs_name=$2
    wait_for "$service" 'assert.equal(db.adminCommand({ping: 1}).ok, 1)'
    "${compose[@]}" exec -T "$service" mongosh --quiet --norc --eval "
        try {
            assert.equal(rs.initiate({_id: '$rs_name', members: [{_id: 0, host: '$service:27017'}]}).ok, 1);
        } catch (error) {
            if (error.code !== 23) throw error;
        }" >/dev/null
    wait_for "$service" 'assert(db.hello().isWritablePrimary)'
}

"${compose[@]}" up -d config shard-a shard-b
init_rs config cfg
init_rs shard-a shardA
init_rs shard-b shardB
"${compose[@]}" up -d router
wait_for router 'assert.equal(db.adminCommand({listShards: 1}).ok, 1)'

mkdir -p results
"${compose[@]}" exec -T router mongosh --quiet --norc "$uri" --file /lab7/seed.js
{
    "${compose[@]}" exec -T router mongosh --quiet --norc "$uri" --file /lab7/reports.js
    "${compose[@]}" exec -T router mongosh --quiet --norc "$uri" --file /lab7/materialize.js
} | tee results/reports.txt
"${compose[@]}" exec -T router mongosh --quiet --norc "$uri" --file /lab7/routing.js | tee results/routing.txt
