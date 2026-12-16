#!/usr/bin/env bash
# Verify Redis-backed shared rate limits / keypool (local redis-server required).
# Runs the Go integration tests that exercise two logical clients against one Redis.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
if ! redis-cli ping >/dev/null 2>&1; then
  echo "redis-cli ping failed — start redis-server first" >&2
  exit 1
fi

export AI_PANEL_REDIS_URL="${AI_PANEL_REDIS_URL:-redis://127.0.0.1:6379/15}"
export AI_PANEL_REDIS_PREFIX="${AI_PANEL_REDIS_PREFIX:-aipanel-verify:}"

echo "== pkg/ratelimit + pkg/keypool Redis tests =="
( cd "$ROOT/backend" && go test ./pkg/ratelimit/ ./pkg/keypool/ -count=1 -timeout 120s )

echo "== dispatch cluster Redis tests =="
( cd "$ROOT/backend" && go test ./app/dispatch/service/ -run 'Redis|Cluster' -count=1 -timeout 180s )

echo "VERIFY_REDIS_CLUSTER_OK url=$AI_PANEL_REDIS_URL prefix=$AI_PANEL_REDIS_PREFIX"
echo "See docs/CLUSTER_STATE.md for AI_PANEL_REDIS_* env vars."
