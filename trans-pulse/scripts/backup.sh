#!/usr/bin/env bash
source "$(dirname "$0")/common.sh"
mkdir -p results/backups
file="results/backups/$(date -u +%Y%m%dT%H%M%SZ).dump"
dc exec -T postgres pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc > "$file"
test -s "$file"; echo "$file"
