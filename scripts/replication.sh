#!/usr/bin/env bash
source "$(dirname "$0")/common.sh"
pg -c 'SELECT application_name,state,sync_state FROM pg_stat_replication;'
dc exec -T postgres-replica psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c 'SELECT pg_is_in_recovery(),pg_last_wal_replay_lsn(); SELECT count(*) FROM app.trips;'
dc exec -T mongo1 mongosh --quiet --eval 'rs.status().members.map(m=>({name:m.name,state:m.stateStr}))'
