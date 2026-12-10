#!/usr/bin/env bash
# Layered infra metrics sidecar: host USE + docker + Redis/MySQL/Nginx (+ optional OM).
# Host networking for stub_status / published ports; docker.sock for container stats.
set -euo pipefail

DIR="$(cd "$(dirname "$0")" && pwd)"
NAME=otel-infra
# 0.114 docker client pins API 1.25; host Docker needs >=1.44 for docker_stats.
IMAGE="${OTEL_COLLECTOR_IMAGE:-otel/opentelemetry-collector-contrib:0.127.0}"
NET=gmo5nsy5hobwye6qievod44q

if [[ -f "$DIR/.env" ]]; then
  set -a
  # shellcheck disable=SC1091
  source "$DIR/.env"
  set +a
fi

COLLECTOR_IP="$(docker network inspect "$NET" -f '{{range .Containers}}{{.Name}} {{.IPv4Address}}{{println}}{{end}}' \
  | awk '/otel-collector/{print $2; exit}' | cut -d/ -f1 || true)"
if [[ -z "${COLLECTOR_IP}" ]]; then
  echo "FATAL: cannot resolve otel-collector on $NET" >&2
  exit 1
fi

export COLLECTOR_ENDPOINT="${COLLECTOR_ENDPOINT:-${COLLECTOR_IP}:4317}"
export REDIS_ENDPOINT="${REDIS_ENDPOINT:-127.0.0.1:26739}"
export REDIS_PASSWORD="${REDIS_PASSWORD:?set REDIS_PASSWORD in $DIR/.env}"
export MYSQL_ENDPOINT="${MYSQL_ENDPOINT:-127.0.0.1:13306}"
export MYSQL_USERNAME="${MYSQL_USERNAME:-greatbear-dtok}"
export MYSQL_PASSWORD="${MYSQL_PASSWORD:?set MYSQL_PASSWORD in $DIR/.env}"
export MYSQL_DATABASE="${MYSQL_DATABASE:-greatbear-dtok}"
export NGINX_STUB_STATUS_URL="${NGINX_STUB_STATUS_URL:-http://127.0.0.1:8089/nginx_status}"
export OM_REDIS_ENDPOINT="${OM_REDIS_ENDPOINT:-}"
export OM_POSTGRES_ENDPOINT="${OM_POSTGRES_ENDPOINT:-}"
export OM_POSTGRES_USERNAME="${OM_POSTGRES_USERNAME:-omstudio}"
export OM_POSTGRES_PASSWORD="${OM_POSTGRES_PASSWORD:-}"
export OM_POSTGRES_DATABASE="${OM_POSTGRES_DATABASE:-omstudio}"

resolve_docker_endpoint() {
  local ep="$1"
  local host="${ep%%:*}"
  local port="${ep##*:}"
  if [[ -z "$ep" || "$host" == *.* || "$host" == localhost ]]; then
    echo "$ep"
    return
  fi
  local ip
  ip="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{println}}{{end}}' "$host" 2>/dev/null | awk 'NF{print; exit}')"
  if [[ -n "$ip" ]]; then
    echo "${ip}:${port}"
  else
    echo "$ep"
  fi
}
export OM_REDIS_ENDPOINT="$(resolve_docker_endpoint "$OM_REDIS_ENDPOINT")"
export OM_POSTGRES_ENDPOINT="$(resolve_docker_endpoint "$OM_POSTGRES_ENDPOINT")"

mkdir -p /www/server/panel/vhost/nginx 2>/dev/null || true
cat >/www/server/panel/vhost/nginx/otel-stub-status.conf <<'NGX'
server {
    listen 127.0.0.1:8089;
    server_name localhost;
    location = /nginx_status {
        stub_status;
        allow 127.0.0.1;
        deny all;
    }
}
NGX
nginx -t && nginx -s reload || true

TMP="$DIR/otel-infra.rendered.yaml"
export TPL="$DIR/otel-infra.yaml.tpl"
export TMP
python3 <<'PY'
import os
from pathlib import Path

tpl = Path(os.environ["TPL"]).read_text()
om_recv = ""
om_pipe = ""

if os.environ.get("OM_REDIS_ENDPOINT"):
    om_recv += f'''
  redis/om:
    endpoint: "{os.environ["OM_REDIS_ENDPOINT"]}"
    collection_interval: 30s
'''
    om_pipe += '''
    metrics/redis_om:
      receivers: [redis/om]
      processors: [memory_limiter, resourcedetection, resource/redis_om, batch]
      exporters: [otlp]
'''

if os.environ.get("OM_POSTGRES_ENDPOINT") and os.environ.get("OM_POSTGRES_PASSWORD"):
    om_recv += f'''
  postgresql/om:
    endpoint: "{os.environ["OM_POSTGRES_ENDPOINT"]}"
    username: "{os.environ.get("OM_POSTGRES_USERNAME","omstudio")}"
    password: "{os.environ["OM_POSTGRES_PASSWORD"]}"
    databases:
      - "{os.environ.get("OM_POSTGRES_DATABASE","omstudio")}"
    tls:
      insecure: true
    collection_interval: 30s
'''
    om_pipe += '''
    metrics/pg_om:
      receivers: [postgresql/om]
      processors: [memory_limiter, resourcedetection, resource/pg_om, batch]
      exporters: [otlp]
'''

text = tpl.replace("__OM_RECEIVERS__", om_recv).replace("__OM_PIPELINES__", om_pipe)
for k in [
    "REDIS_ENDPOINT",
    "REDIS_PASSWORD",
    "MYSQL_ENDPOINT",
    "MYSQL_USERNAME",
    "MYSQL_PASSWORD",
    "MYSQL_DATABASE",
    "NGINX_STUB_STATUS_URL",
    "COLLECTOR_ENDPOINT",
]:
    text = text.replace("${%s}" % k, os.environ[k])
Path(os.environ["TMP"]).write_text(text)
print("rendered", os.environ["TMP"], "bytes", len(text))
print("nginx", os.environ["NGINX_STUB_STATUS_URL"], "redis", os.environ["REDIS_ENDPOINT"], "mysql", os.environ["MYSQL_ENDPOINT"])
print("om_redis", os.environ.get("OM_REDIS_ENDPOINT"), "om_pg", os.environ.get("OM_POSTGRES_ENDPOINT"))
PY

docker rm -f "$NAME" >/dev/null 2>&1 || true
docker rm -f hostmetrics-otel >/dev/null 2>&1 || true

SOCK_ARGS=()
if [[ -S /var/run/docker.sock ]]; then
  SOCK_ARGS+=(-v /var/run/docker.sock:/var/run/docker.sock:ro)
fi

# contrib image runs as uid 10001; docker_stats + host process scrapers need root on the sock/hostfs.
DOCKER_GID="$(stat -c '%g' /var/run/docker.sock 2>/dev/null || true)"
GROUP_ARGS=()
if [[ -n "${DOCKER_GID}" ]]; then
  GROUP_ARGS+=(--group-add "$DOCKER_GID")
fi

docker run -d --name "$NAME" --restart unless-stopped \
  --network host \
  --user 0:0 \
  "${GROUP_ARGS[@]}" \
  -e DOCKER_API_VERSION=1.44 \
  -v /:/hostfs:ro \
  "${SOCK_ARGS[@]}" \
  -v "$TMP:/etc/otelcol-contrib/config.yaml:ro" \
  "$IMAGE" \
  --config=/etc/otelcol-contrib/config.yaml

echo "started $NAME (host network) → $COLLECTOR_ENDPOINT"
docker ps --filter name="$NAME" --format '{{.Names}} {{.Status}}'
sleep 4
docker logs "$NAME" 2>&1 | tail -50
