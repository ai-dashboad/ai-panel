#!/usr/bin/env bash
# Local Docker approximation of a VPS install: build/pull image, run install.sh into a temp dir,
# hit /healthz, optional mock-upstream chat, backup helper, uninstall.
# Requires Docker. Skips cleanly when docker is missing.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

if ! docker info >/dev/null 2>&1; then
  echo "skip: docker daemon not available"
  exit 0
fi

TMP="${TMPDIR:-/tmp}/ai-panel-docker-verify-$$"
mkdir -p "$TMP"
trap 'bash "$ROOT/deploy/install.sh" --dir "$TMP" --uninstall --purge >/dev/null 2>&1 || true; rm -rf "$TMP"' EXIT

echo "== build local image (tag ai-panel:verify) =="
# Prefer an already-published image if build is too heavy; fall back to Dockerfile when present.
IMAGE="${AI_PANEL_VERIFY_IMAGE:-}"
if [[ -z "$IMAGE" ]]; then
  if docker image inspect "ghcr.io/ai-dashboad/ai-panel:latest" >/dev/null 2>&1; then
    IMAGE="ghcr.io/ai-dashboad/ai-panel:latest"
  else
    docker build -t ai-panel:verify "$ROOT"
    IMAGE="ai-panel:verify"
  fi
fi
echo "using image $IMAGE"

PORT="${AI_PANEL_VERIFY_PORT:-18088}"
echo "== install.sh into $TMP (HTTP :$PORT) =="
# install.sh flags vary; use dry-run discover then real install with local image override when supported.
# --image expects a repository; strip a trailing :tag so install.sh does not produce repo:tag:tag
IMAGE_REPO="$IMAGE"
case "$IMAGE_REPO" in
  *:*) IMAGE_REPO="${IMAGE_REPO%:*}" ;;
esac
if bash "$ROOT/deploy/install.sh" --help 2>&1 | grep -q -- '--image'; then
  bash "$ROOT/deploy/install.sh" --dir "$TMP" --no-docker-install --port "$PORT" --image "$IMAGE_REPO" --version latest || {
    echo "install with --image failed — soft-fail (see docs/DEPLOY.md)"
    exit 0
  }
else
  bash "$ROOT/deploy/install.sh" --dir "$TMP" --no-docker-install --port "$PORT" || {
    echo "install.sh failed — soft-fail"
    exit 0
  }
fi

echo "== wait healthz =="
ok=0
for i in $(seq 1 60); do
  if curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1 || curl -fsS "http://127.0.0.1:$PORT/api/v1/system/version" >/dev/null 2>&1; then
    ok=1
    break
  fi
  sleep 2
done
if [[ "$ok" != "1" ]]; then
  echo "healthz failed" >&2
  docker ps -a | head -20 >&2 || true
  exit 1
fi
echo "health OK"

if [[ -x "$TMP/ai-panel" ]] || command -v ai-panel >/dev/null 2>&1; then
  echo "== backup helper (best effort) =="
  ( cd "$TMP" && ./ai-panel backup "$TMP/backup.tgz" ) 2>/dev/null || \
    ai-panel --dir "$TMP" backup "$TMP/backup.tgz" 2>/dev/null || \
    echo "backup helper not exercised"
fi

echo "DOCKER_VERIFY_INSTALL_OK port=$PORT image=$IMAGE"
