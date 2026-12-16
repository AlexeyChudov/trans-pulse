#!/usr/bin/env bash
source "$(dirname "$0")/common.sh"
file=${1:?usage: restore.sh results/backups/file.dump}; test -s "$file"
# Restore to a new database, never overwrite production.
name="rgr_restore_$(date +%s)"
dc exec -T postgres createdb -U "$POSTGRES_USER" "$name"
dc exec -T postgres pg_restore -U "$POSTGRES_USER" -d "$name" --exit-on-error < "$file"
dc exec -T postgres psql -U "$POSTGRES_USER" -d "$name" -v ON_ERROR_STOP=1 -c 'SELECT count(*) FROM app.trips; SELECT count(*) FROM app.incidents;'
echo "Restored into $name"
