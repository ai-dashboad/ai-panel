#!/usr/bin/env bash
# Refresh backend/internal/modelcaps/caps.json from the pinned upstream dataset.
# Usage: bash scripts/sync-model-caps.sh [tag]
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TAG="${1:-v1.113.5}"
OUT="$ROOT/backend/internal/modelcaps/caps.json"
python3 "$ROOT/backend/internal/modelcaps/sync_caps.py" --tag "$TAG" --out "$OUT"
echo "Next: commit caps.json (and note the source_ref in CHANGELOG)."
