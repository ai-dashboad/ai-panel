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

# Public demo host (ai.dtok.io) only — seeds Panel keys, masked upstream keys, usage samples.
# Leave unset on real customer deploys.
AI_PANEL_DEMO_SEED=1
# Optional: local fake chat replies when no real upstream keys (demo only).
AI_PANEL_DEMO_CHAT=1

# GlitchTip (Coolify service) — error monitoring for console + gateway
# Create a project in GlitchTip → copy DSN (host is for parsing only; browser uses tunnel).
SENTRY_DSN=http://<key>@glitchtip-<uuid>.<server-ip>.sslip.io/<project_id>
SENTRY_DSN_PUBLIC=http://<key>@glitchtip-<uuid>.<server-ip>.sslip.io/<project_id>
GLITCHTIP_UPSTREAM=http://web-<uuid>:8000
GLITCHTIP_HOST_HEADER=glitchtip-<uuid>.<server-ip>.sslip.io
SENTRY_ENVIRONMENT=production
```

Browser events go to `https://ai.dtok.io/api/v1/public/sentry-tunnel` (same-origin) and the gateway forwards to GlitchTip on the Coolify Docker network (`web-<uuid>:8000`). You do **not** need a working public HTTPS domain on GlitchTip for the console to report.

GlitchTip 7 tip: if the service joins the shared Coolify network, edit Compose so `DATABASE_URL` / `REDIS_URL` use unique hosts (`postgres-<uuid>`, `redis-<uuid>`) instead of bare `postgres` / `redis` — those names collide with other stacks.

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

## Auto deploy (push → Coolify)

Configured two paths (either is enough):

1. **GitHub repo webhook** → Coolify `…/webhooks/source/github/events/manual`  
   - App Advanced → Auto deploy = **Deploy on push (webhooks)**
2. **GitHub Actions** [`.github/workflows/coolify-deploy.yml`](../../.github/workflows/coolify-deploy.yml)  
   - Secrets: `COOLIFY_API_TOKEN` (deploy scope), `COOLIFY_DEPLOY_URL`  
     (`https://cicd.dtok.io/api/v1/deploy?uuid=<app-uuid>&force=true`)  
   - Coolify deploy API is **POST** + `Authorization: Bearer …`

Manual fallback: Coolify UI → **Redeploy**.

## Build notes

- Root `Dockerfile` is multi-stage: `npm ci` + `go build`（CGO）— 冷构建通常数分钟
- `.dockerignore` 排除 `node_modules` / promo / docs，避免把无关大目录打进 build context
- 持久卷 `/data` 会保留 SQLite；新版本启动时 `EnsureCatalog` 会 upsert 模型，一般不必清库
- App uuid: `wr1edq6xfrcateypz1d71epj` · Domain: `https://ai.dtok.io`
