#!/usr/bin/env bash
# Deploy / refresh the infra metrics sidecar on the Coolify host.
# Uses host networking so nginx stub_status on 127.0.0.1:8089 is reachable,
# and published Redis/MySQL ports on the host work without docker→host hairpin issues.
set -euo pipefail

DIR="$(cd "$(dirname "$0")" && pwd)"
NAME=otel-infra
IMAGE=otel/opentelemetry-collector-contrib:0.114.0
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

# Resolve docker DNS names to IPs (host network has no Docker embedded DNS)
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

# Ensure local nginx stub_status on loopback (host network scrapes 127.0.0.1)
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
om = ""
names = ""
if os.environ.get("OM_REDIS_ENDPOINT"):
    om += f'''
  redis/om:
    endpoint: "{os.environ["OM_REDIS_ENDPOINT"]}"
    collection_interval: 30s
'''
    names += ", redis/om"
if os.environ.get("OM_POSTGRES_ENDPOINT") and os.environ.get("OM_POSTGRES_PASSWORD"):
    om += f'''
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
    names += ", postgresql/om"
text = tpl.replace("__OM_RECEIVERS__", om).replace("__OM_RECEIVER_NAMES__", names)
for k in ["REDIS_ENDPOINT","REDIS_PASSWORD","MYSQL_ENDPOINT","MYSQL_USERNAME","MYSQL_PASSWORD","MYSQL_DATABASE","NGINX_STUB_STATUS_URL","COLLECTOR_ENDPOINT"]:
    text = text.replace("${%s}" % k, os.environ[k])
Path(os.environ["TMP"]).write_text(text)
print("rendered", os.environ["TMP"], "bytes", len(text), "om_names", names)
print("nginx", os.environ["NGINX_STUB_STATUS_URL"], "redis", os.environ["REDIS_ENDPOINT"], "mysql", os.environ["MYSQL_ENDPOINT"])
print("om_redis", os.environ.get("OM_REDIS_ENDPOINT"), "om_pg", os.environ.get("OM_POSTGRES_ENDPOINT"))
PY

docker rm -f "$NAME" >/dev/null 2>&1 || true
docker rm -f hostmetrics-otel >/dev/null 2>&1 || true

docker run -d --name "$NAME" --restart unless-stopped \
  --network host \
  -v /:/hostfs:ro \
  -v "$TMP:/etc/otelcol-contrib/config.yaml:ro" \
  "$IMAGE" \
  --config=/etc/otelcol-contrib/config.yaml

echo "started $NAME (host network) → $COLLECTOR_ENDPOINT"
docker ps --filter name="$NAME" --format '{{.Names}} {{.Status}}'
sleep 3
docker logs "$NAME" 2>&1 | tail -40
