# Deploy AI Panel Gateway on Coolify (`cicd.dtok.io`)

Standalone **AI API Gateway** (OpenAI-compatible) — not the old Java microservices.

## Coolify settings

| Field | Value |
| --- | --- |
| Type | Dockerfile **or** Docker Compose |
| Base Directory | `/` (repo root) |
| Dockerfile | `Dockerfile` |
| Compose file (optional) | `docker-compose.coolify.yml` |
| Port | `8080` |
| Healthcheck | `GET /healthz` |
| Persistent storage | `/data` |

## Environment

```env
JWT_SECRET=<long-random-secret>
HTTP_ADDR=:8080
DATABASE_DRIVER=sqlite
DATABASE_DSN=file:/data/ai_panel.db?cache=shared&_fk=1
```

For MySQL instead of SQLite:

```env
DATABASE_DRIVER=mysql
DATABASE_DSN=user:pass@tcp(mysql:3306)/ai_panel?charset=utf8mb4&parseTime=True&loc=Local
```

## After deploy

- Health: `https://<your-domain>/healthz`
- Login API: `POST /api/v1/auth/login` — seed user `admin` / `password123` (change immediately)
- OpenAI-compatible: `POST /v1/chat/completions`, `/v1/embeddings`, `/v1/images/generations`, `GET /v1/models`
- Anthropic-compatible: `POST /v1/messages` (+ cache/peak billing when model has peak fields)
- Multimodal: `POST /v1/wand/{path}`
- Console recharge (CNY SKUs → Delivery): `/api/v1/recharge/skus`, `/api/v1/recharge/orders`
- Management: `/api/v1/models`, `/api/v1/keys`, `/api/v1/providers`, …

## Git source

Repo: `git@github.com:ai-dashboad/ai-panel.git` (or GitLab mirror if Coolify uses GitLab SSO).

## Why “push 了但线上没变”

Coolify **不会**仅仅因为 `git push` 就换容器，除非应用开了自动部署：

1. Application → **Source** → 确认 Branch = `main`，Webhook / Auto Deploy = **on**
2. 或在 Coolify UI 点 **Redeploy**（Force rebuild）
3. 部署日志里应看到拉到最新 commit（例如 `be56766`），并重新 `docker build`

`ai.dtok.io` 仍返回旧 API（无 `/api/v1/recharge`）= **跑的还是旧镜像**，不是代码没进 Git。

## Build notes

- Root `Dockerfile` is multi-stage: `npm ci` + `go build`（CGO）— 冷构建通常数分钟
- `.dockerignore` 排除 `node_modules` / promo / docs，避免把无关大目录打进 build context
- 持久卷 `/data` 会保留 SQLite；新版本启动时 `EnsureCatalog` 会 upsert 模型，一般不必清库
