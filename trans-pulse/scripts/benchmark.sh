#!/usr/bin/env bash
source "$(dirname "$0")/common.sh"
[[ ${LAB8_DEMO:-} == 1 ]] || { echo 'Set LAB8_DEMO=1 on disposable demo only'; exit 1; }
mkdir -p results/benchmark
# Hold the monitor stopped to keep data fixed; restore index and API on exit.
dc stop api
cleanup(){ pg -c "CREATE INDEX IF NOT EXISTS idx_incidents_open_type_created ON app.incidents(type,created_at DESC) WHERE status='OPEN'" >/dev/null || true; dc start api; }
trap cleanup EXIT
# Use the same query, route and data for both phases.
pg -c 'DROP INDEX IF EXISTS app.idx_incidents_open_type_created; ANALYZE app.incidents;'
for phase in before after; do
 if [[ $phase == after ]]; then pg -c "CREATE INDEX idx_incidents_open_type_created ON app.incidents(type,created_at DESC) WHERE status='OPEN'"; fi
 for i in $(seq 1 7); do { grep '^\\set' scripts/experiments/queries/q2_open_incidents.sql; echo 'EXPLAIN (ANALYZE, BUFFERS)'; grep -v '^\\set' scripts/experiments/queries/q2_open_incidents.sql | grep -v '^--'; } | pg > "results/benchmark/${phase}-${i}.txt"; done
 grep 'Execution Time' results/benchmark/"$phase"-*.txt | awk '{print $(NF-1)}' | sort -n | tee "results/benchmark/${phase}-times.txt" | sed -n '4p'
done
