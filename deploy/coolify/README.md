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
