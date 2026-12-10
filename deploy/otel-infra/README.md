# OTEL infra sidecar — layered metrics

Collector contrib **0.127+** on the Coolify host (`--user 0:0`, docker.sock). Follows USE (host) + containers + middleware, then OTLP to SigNoz (`COLLECTOR_ENDPOINT`, usually `10.0.28.7:4317`).

`docker_stats.api_version` is pinned to `"1.44"` for Docker Engine 25+/29.

**Do not** enable Integration dashboards for components you do not scrape (e.g. Mongo empty boards).

## Layers

| Layer | Receiver / pipeline | `service.name` label |
|--------|---------------------|----------------------|
| Host USE | `hostmetrics` (+ utilization, process) | `hostmetrics` |
| Containers | `docker_stats` via `/var/run/docker.sock` | `docker-stats` |
| Redis (DTOK) | `redis/biz` → `127.0.0.1:26739` | `redis-dtok` |
| MySQL (DTOK) | `mysql/biz` → `127.0.0.1:13306` | `mysql-dtok` |
| Nginx | stub_status `127.0.0.1:8089` | `nginx-edge` |
| OM (optional) | `redis/om`, `postgresql/om` | `redis-om` / `postgres-om` |

Application RED stays on app SDKs (Java agent / Go / browser / Flutter), not this sidecar.

## Deploy

```bash
mkdir -p /data/otel-infra
# copy this directory to /data/otel-infra/
cat >/data/otel-infra/.env <<'EOF'
REDIS_PASSWORD=...
MYSQL_PASSWORD=...
# optional OpenMontage:
# OM_REDIS_ENDPOINT=drama-redis-…:6379
# OM_POSTGRES_ENDPOINT=drama-db-…:5432
# OM_POSTGRES_USERNAME=omstudio
# OM_POSTGRES_PASSWORD=...
# OM_POSTGRES_DATABASE=omstudio
EOF
chmod 600 /data/otel-infra/.env
chmod +x /data/otel-infra/run.sh
/data/otel-infra/run.sh
```

Uses `--network host` plus read-only `/` and docker.sock.

## Verify in SigNoz

- Metrics: `system.*`, `container.*`, `redis.*`, `mysql.*`, `nginx.*`, `postgresql.*`
- Filter by `service.name` = `redis-dtok` vs `redis-om` to avoid mixing instances
- Browser RUM: `*-rum` services (documentLoad); client API/errors stay on `dtok-web` / `dtok-admin-web` / `ai-panel-web`
