# OTEL infra sidecar (host + Redis + MySQL + Nginx)

Runs `otel/opentelemetry-collector-contrib` on the Coolify host, scrapes infra metrics, and exports OTLP to the SigNoz collector on Docker network `gmo5nsy5hobwye6qievod44q`.

## Targets

| Signal | Endpoint |
|--------|----------|
| hostmetrics | host FS via `/hostfs` |
| Redis (DTOK) | `host.docker.internal:26739` |
| MySQL (DTOK) | `host.docker.internal:13306` / `greatbear-dtok` |
| Nginx | host LAN IP `:8089/nginx_status` (宝塔 stub_status；勿用不可达的 `host.docker.internal`) |
| OpenMontage (optional) | set `OM_REDIS_ENDPOINT` / `OM_POSTGRES_*`（用户 `omstudio`，库 `omstudio`） |

## Deploy (server)

```bash
mkdir -p /data/otel-infra
# copy this directory's files to /data/otel-infra/
cat >/data/otel-infra/.env <<'EOF'
REDIS_PASSWORD=...
MYSQL_PASSWORD=...
# optional OM:
# OM_REDIS_ENDPOINT=drama-redis:6379
# OM_POSTGRES_ENDPOINT=drama-db:5432
# OM_POSTGRES_PASSWORD=...
EOF
chmod 600 /data/otel-infra/.env
chmod +x /data/otel-infra/run.sh
/data/otel-infra/run.sh
```

Verify in SigNoz Metrics Explorer: `system.cpu.utilization`, `redis.*`, `mysql.*`, `nginx.*`.
