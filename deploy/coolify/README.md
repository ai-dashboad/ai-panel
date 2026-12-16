# AI Panel on Coolify

## One-click (recommended)

1. New resource → **Docker Compose** (or Dockerfile) pointing at this repo; compose file `docker-compose.coolify.yml`.
2. Attach a **domain** to the `gateway` service (Coolify sets `SERVICE_URL_GATEWAY` → `AI_PANEL_PUBLIC_URL`).
3. Ensure a **persistent volume** on `/data` (the compose file already declares `gateway_data`).
4. Deploy. On first boot the gateway writes `JWT_SECRET` and `AI_PANEL_SECRET_KEY` under `/data/secrets/` if unset.
5. Sign in as `admin` (default `password123` unless you set `AI_PANEL_ADMIN_PASSWORD` for the empty DB only) and **change the password**.
6. Console → **System settings**: SMTP / OAuth / Turnstile / limits as needed. Upstream keys → **Providers**.

You do **not** need to paste SMTP, OAuth, Turnstile, rate limits, or JWT into Coolify env for a normal install.

## Optional env (only if you must)

| Variable | When |
|---|---|
| `AI_PANEL_ADMIN_PASSWORD` | First boot only; strong seed password (stripped after first start by `install.sh`; on Coolify set once then remove) |
| `AI_PANEL_PUBLIC_URL` | If Coolify domain magic is unavailable; else use System settings |
| `JWT_SECRET` / `AI_PANEL_SECRET_KEY` | Pin secrets instead of `/data/secrets` auto-gen (multi-replica share the same values) |
| `DATABASE_DRIVER` / `DATABASE_DSN` | External MySQL/Postgres instead of SQLite on `/data` |
| `AI_PANEL_REDIS_URL` | Multi-replica shared rate-limit / key-pool state |
| `AI_PANEL_MODE=demo` | Public read-only demo host only |

## Observability (hosted dtok ops only)

Telemetry to **SigNoz** is **not** part of the default Coolify compose. Add these only on the shared infra network:

```bash
OTEL_SERVICE_NAME=ai-panel-gateway
OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector-gmo5nsy5hobwye6qievod44q:4317
OTEL_EXPORTER_OTLP_PROTOCOL=grpc
OTEL_TRACES_EXPORTER=otlp
OTEL_METRICS_EXPORTER=otlp
OTEL_LOGS_EXPORTER=otlp
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.15
OTEL_RESOURCE_ATTRIBUTES=service.namespace=ai-panel,deployment.environment=production
```

Collector must be on the Coolify Docker network. Do **not** point OTLP at Traefik public ports.

Browser OTLP is **off by default**; set Coolify *build* var `VITE_OTEL_ENDPOINT=https://otel.dtok.io` only for the hosted site.

## GlitchTip

`errors.dtok.io` / GlitchTip is decommissioned. Do not set `SENTRY_*` or `GLITCHTIP_*`.
