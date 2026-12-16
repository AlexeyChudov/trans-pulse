#!/usr/bin/env bash
source "$(dirname "$0")/common.sh"
dc up -d --build
for i in $(seq 1 90); do if curl -fsS http://localhost:8080/health >/dev/null; then break; fi; sleep 2; done
curl -fsS http://localhost:8080/health
dc --profile bootstrap run --rm create-admin
