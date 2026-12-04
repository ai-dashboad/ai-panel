# AI Panel Backend (Kratos / Go)

Full replacement for the former Java Spring Cloud services.

## Architecture

```
cmd/gateway            Production: API + SPA
cmd/apiserver          API-only (local / compose)
app/
  user/                Auth + users
  key/                 API keys
  model/               Catalog, groups, health metrics
  billing/             Usage + balance
  channel/             Upstream providers (UI Providers page)
  dispatch/            Chat + messages/embeddings/images/wand
  delivery/            Order fulfillment
  recharge/            CNY SKU apply orders
internal/data          GORM models, migrate, seed
pkg/                   R envelope, JWT, middleware
```

Layering follows Kratos conventions: HTTP handlers in `app/*/service` call shared `internal/data` (biz/data split can deepen per service later).

## Quick start

```bash
cd backend
make run
# health
curl localhost:8080/healthz
# login (seeded admin / password123)
curl -s -X POST localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"usernameOrEmail":"admin","password":"password123"}'
```

Default DB is SQLite (`ai_panel.db`). For MySQL:

```bash
export DATABASE_DRIVER=mysql
export DATABASE_DSN='user:pass@tcp(127.0.0.1:3306)/ai_panel?charset=utf8mb4&parseTime=True&loc=Local'
```

## UI proxy

`ai-panel-web` Vite proxies `/api/` → `http://localhost:8080` (this server).

## Java removal

Former Maven modules (`ai-panel-user`, `ai-panel-channel`, …) and `workers/` were deleted from the repo. See `docs/JAVA_REMOVED.md` and `MIGRATION.md`.
