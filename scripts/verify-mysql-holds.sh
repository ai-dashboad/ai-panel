#!/usr/bin/env bash
# Run billing hold concurrency tests against MySQL (FOR UPDATE row locks).
# Starts docker compose mysql profile if AI_PANEL_TEST_MYSQL_DSN is unset.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

if [[ -z "${AI_PANEL_TEST_MYSQL_DSN:-}" ]]; then
  if ! docker info >/dev/null 2>&1; then
    echo "docker unavailable and AI_PANEL_TEST_MYSQL_DSN unset — skip" >&2
    exit 0
  fi
  echo "== starting mysql via docker compose (profile mysql) =="
  export MYSQL_PASSWORD="${MYSQL_PASSWORD:-smokepass}"
  docker compose -f "$ROOT/docker-compose.dev.yml" --profile mysql up -d mysql
  for i in $(seq 1 60); do
    if docker exec ai-panel-mysql mysqladmin ping -h localhost -uroot -p"$MYSQL_PASSWORD" --silent 2>/dev/null; then
      break
    fi
    sleep 2
  done
  docker exec ai-panel-mysql mysql -uroot -p"$MYSQL_PASSWORD" -e "CREATE DATABASE IF NOT EXISTS ai_panel_test CHARACTER SET utf8mb4;" 2>/dev/null || true
  export AI_PANEL_TEST_MYSQL_DSN="root:${MYSQL_PASSWORD}@tcp(127.0.0.1:3306)/ai_panel_test?parseTime=true&loc=Local&charset=utf8mb4"
fi

echo "== go test billing holds (includes mysql subtest) =="
( cd "$ROOT/backend" && go test ./app/billing/service/ -run 'Hold|Concurrent|hold' -count=1 -timeout 180s )
echo "VERIFY_MYSQL_HOLDS_OK dsn_set=1"
