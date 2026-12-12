---
title: Configuration
description: Environment variables, ports, volumes and database options for the AI Panel gateway.
---

The gateway is configured with environment variables. Provider keys, models, groups, users and payment settings are **not** environment variables — they live in the database and are managed in the console.

## Core

| Variable | Default | Notes |
| --- | --- | --- |
| `JWT_SECRET` | dev placeholder | **Required in production.** Signs console login tokens. Use at least 32 random bytes (`openssl rand -base64 48`). The built-in fallback is public — never run without setting it. |
| `HTTP_ADDR` | `:8080` | Listen address. |
| `WEB_ROOT` | `/app/web` | Directory with the built console UI (already set in the image). |
| `DATABASE_DRIVER` | `sqlite` (image) | `sqlite` or `mysql`. |
| `DATABASE_DSN` | `file:/data/ai_panel.db?cache=shared&_fk=1` (image) | For MySQL: `user:pass@tcp(host:3306)/ai_panel?charset=utf8mb4&parseTime=True&loc=Local`. |

:::caution
If `DATABASE_DSN` is set but `DATABASE_DRIVER` is empty, the gateway assumes **MySQL**. Set both.
:::

## First boot and admin account

| Variable | Notes |
| --- | --- |
| `AI_PANEL_ADMIN_PASSWORD` | Password for the seeded `admin` user. Read **only when the database is empty**. If unset, the gateway seeds the publicly known default password and logs a loud warning — always set it. The installer generates one and removes it from `.env` after the first successful start. |
| `AI_PANEL_NEW_PASSWORD` | Used by `gateway admin-reset-password` (and `ai-panel passwd`) to supply a new password instead of generating one. |

Reset a password on a running container:

```bash
docker exec -u 10001 ai-panel-gateway /app/gateway admin-reset-password --user admin
# prints a random password once; or set AI_PANEL_NEW_PASSWORD to choose one
```

## Demo switches (leave off in production)

| Variable | Default in the image | Notes |
| --- | --- | --- |
| `AI_PANEL_DEMO_SEED` | `0` | `1` fills sample data (promo-ready fixtures). Public demo only. |
| `AI_PANEL_DEMO_CHAT` | `0` | `1` lets chat succeed without any upstream key by returning canned replies. Never enable on a real install. |
| `AI_PANEL_MODE` | unset | `demo` turns the instance into a read-only, auto-resetting showcase and disables console upgrade. Used by the hosted demo. |
| `AI_PANEL_DEMO_RESET_HOURS` | `6` | Demo mode only. Hours between re-seeds; `0` disables the timer. |

## Updates

| Variable | Notes |
| --- | --- |
| `AI_PANEL_UPDATE_CHECK` | `0` / `false` disables GitHub release lookups (and therefore the in-console update notice). |
| `AI_PANEL_UPDATE_REPO` | `owner/repo` to check; default `ai-dashboad/ai-panel`. |
| `WATCHTOWER_HTTP_API_URL`, `WATCHTOWER_HTTP_API_TOKEN` | Enable the console **Upgrade now** button by pointing at Watchtower's HTTP API. Set automatically by the installer. |

See [Upgrading](/docs/upgrading/).

## Payments

Payment providers are configured in the console (admin payment settings), not with environment variables. One optional variable helps when the gateway sits behind proxies:

| Variable | Notes |
| --- | --- |
| `PAYMENT_PUBLIC_BASE_URL` (or `PUBLIC_BASE_URL`) | Externally reachable origin used to build webhook and return URLs, if it can't be derived from request headers. |

See [Top-up & payments](/docs/payments/).

## Observability (optional)

OpenTelemetry export is off unless an endpoint is set.

| Variable | Notes |
| --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | OTLP collector endpoint. |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | e.g. `grpc`. |
| `OTEL_SERVICE_NAME` | Defaults to the service name. |
| `OTEL_TRACES_SAMPLER_ARG` | Trace sampling ratio, e.g. `0.15`. |
| `OTEL_DEPLOYMENT_ENVIRONMENT` | Resource attribute. |

## Installer-managed variables

The installer writes these to `/opt/ai-panel/.env`; they configure the compose stack rather than the gateway itself.

`AI_PANEL_IMAGE`, `AI_PANEL_VERSION`, `AI_PANEL_CHANNEL`, `AI_PANEL_DOMAIN`, `AI_PANEL_ACME_EMAIL`, `AI_PANEL_HTTP_PORT`, `AI_PANEL_WATCHTOWER`, `AI_PANEL_UPDATE_INTERVAL` (seconds, default `21600`).

## Ports, volumes, health

- **Port** `8080` (API + console). 
- **Volume** `/data` — SQLite database. Back it up ([Backup & restore](/docs/backup-restore/)).
- **Health** `GET /healthz` returns `ok`.
- The image runs the gateway as an unprivileged user (uid `10001`).
- **Version**: `docker exec ai-panel-gateway /app/gateway version`.

## MySQL (optional)

```bash
DATABASE_DRIVER=mysql
DATABASE_DSN='ai:secret@tcp(mysql:3306)/ai_panel?charset=utf8mb4&parseTime=True&loc=Local'
```

`docker-compose.prod.yml` in the repository includes an optional `mysql` profile. SQLite is the default and the best-tested path.

:::note
`.env.example` in the repository also lists `OPENAI_API_KEY`, `ANTHROPIC_API_KEY` and similar. The gateway does not read those; add upstream keys in **Providers**.
:::
