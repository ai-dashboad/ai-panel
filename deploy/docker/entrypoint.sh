#!/bin/sh
# Container entrypoint: drop root after making sure the data volume is writable.
# Volumes created by older (root) images stay usable; new volumes are already owned by "app".
set -e

DATA_DIR="${AI_PANEL_DATA_DIR:-/data}"

if [ "$(id -u)" = "0" ]; then
  mkdir -p "$DATA_DIR"
  if [ -n "$(find "$DATA_DIR" -maxdepth 2 ! -user app -print -quit 2>/dev/null)" ]; then
    chown -R app:app "$DATA_DIR" 2>/dev/null || echo "warn: could not chown $DATA_DIR" >&2
  fi
  exec su-exec app "$@"
fi
exec "$@"
