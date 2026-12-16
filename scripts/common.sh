#!/usr/bin/env bash
set -euo pipefail
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"
[[ -f deploy/.env ]] || cp deploy/.env.example deploy/.env
set -a; source deploy/.env; set +a
dc(){ docker compose --env-file deploy/.env -f deploy/compose.yaml "$@"; }
pg(){ dc exec -T postgres psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" "$@"; }
redis(){ dc exec -T redis redis-cli --no-auth-warning -a "$REDIS_ADMIN_PASSWORD" "$@"; }
