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

# Shared GlitchTip (public: https://errors.dtok.io) — error monitoring for console + gateway
# Create an org/project in GlitchTip → copy DSN. Browser still uses same-origin tunnel.
SENTRY_DSN=https://<key>@errors.dtok.io/<project_id>
SENTRY_DSN_PUBLIC=https://<key>@errors.dtok.io/<project_id>
GLITCHTIP_UPSTREAM=http://web-<uuid>:8000
GLITCHTIP_HOST_HEADER=errors.dtok.io
SENTRY_ENVIRONMENT=production
```

**Shared public GlitchTip** lives at `https://errors.dtok.io` (Coolify service `glitchtip-tpdyyb5cx72ljrzedtfacm5q`). Orgs/projects are already provisioned for DTOK / OpenMontage / AI Panel — paste each app’s HTTPS DSN into its Sentry SDK. AI Panel browser events still go to `https://ai.dtok.io/api/v1/public/sentry-tunnel` (same-origin); the gateway forwards to GlitchTip on the Coolify Docker network (`web-<uuid>:8000`).

| Org | Project | DSN |
| --- | --- | --- |
| AI Panel | `ai-panel` (JS console) | `https://2baaa7b6ccad498cb242e70703c73832@errors.dtok.io/1` |
| AI Panel | `ai-panel-gateway` (Go) | `https://a38712e815e84eeea9361d2c5e86e459@errors.dtok.io/17` |
| DTOK | `dtok-web` | `https://b933c027bea54fb5988d8bbe12342cc7@errors.dtok.io/2` |
| DTOK | `dtok-admin` | `https://13426fbdf8a746e0b767203da8cdc6f4@errors.dtok.io/3` |
| DTOK | `dtok-admin-backend` | `https://cb7c91342c58431ead9aeebab9ffaece@errors.dtok.io/4` |
| DTOK | `dtok-gateway` | `https://0047e256094b49a993dbac257d454937@errors.dtok.io/5` |
| DTOK | `dtok-user` | `https://385debae6f2340b2ae2c3a8e3109e38a@errors.dtok.io/6` |
| DTOK | `dtok-shop` | `https://63dc411f6c2248b2aba0ef2e5130b79d@errors.dtok.io/7` |
| DTOK | `dtok-live` | `https://29f9a15b53ee4e6d86d3b94147302659@errors.dtok.io/8` |
| DTOK | `dtok-content` | `https://8d354b5298cf492fb34849dfc74f18df@errors.dtok.io/9` |
| DTOK | `dtok-video` | `https://263e5f1b4d314aa4a7981aee763d5fa6@errors.dtok.io/10` |
| DTOK | `dtok-comment` | `https://7933f7f2a58c46cd81fd9dde2da29c1f@errors.dtok.io/11` |
| DTOK | `dtok-message` | `https://e090a8826a78448bb754ee4ff556988c@errors.dtok.io/12` |
| DTOK | `dtok-file` | `https://376e1f495c614f9d949277ffc230a382@errors.dtok.io/13` |
| DTOK | `dtok-interaction` | `https://f9a9c9c067604ff0a55085b1ec4de9b5@errors.dtok.io/14` |
| DTOK | `dtok-eureka` | `https://a0c7f37d9a4d40edbd8835c88de2670a@errors.dtok.io/15` |
| OpenMontage | `openmontage` | `https://985af6a3fac74289a3ab5dbf7949c2eb@errors.dtok.io/16` |

Recommended AI Panel Coolify env split: `SENTRY_DSN` → gateway project `/17`, `SENTRY_DSN_PUBLIC` → console project `/1`. Set `SENTRY_TRACES_SAMPLE_RATE=0.1`–`0.15` for Performance metrics. Optional: `SENTRY_RELEASE=<git-sha|version>`, `SENTRY_HEARTBEAT_URL=<GlitchTip heartbeat endpoint>`.

**Capabilities in use**
- Issues + Performance traces (`enableLogs` / `tracesSampleRate` in SDKs)
- Uptime Ping: `web.dtok.io`, `admin.dtok.io`, `ai.dtok.io`, `openmontage.dtok.io`, `api.dtok.io`, `live.dtok.io`, `minio.dtok.io`, `cicd.dtok.io`, `errors.dtok.io`
- Heartbeat monitors: ai-panel-gateway / dtok-gateway / dtok-eureka / openmontage (POST the `heartbeatEndpoint` URL)
- Project alerts: production error + uptime email → `aipanel@dtok.io` on all projects
- Status pages (API): `dtok-status`, `ai-panel-status`, `openmontage-status` (attach monitors in GlitchTip UI if needed)
- MCP: set `GLITCHTIP_ENABLE_MCP=True` on the GlitchTip service → `https://errors.dtok.io/mcp`
- Logs: `GLITCHTIP_ENABLE_LOGS=True` (default); JS SDKs use `enableLogs: true`
- Releases: set `SENTRY_RELEASE` / `VITE_SENTRY_RELEASE`; upload sourcemaps with `sentry-cli` pointed at `errors.dtok.io`

**SDK wiring status**
- `ai-panel` / gateway: Sentry SDK + tunnel + traces + logs + heartbeat
- `dtok-web`: `@sentry/browser` (Coolify `SENTRY_DSN` → GlitchTip `/2`)
- `dtok-admin`: `@sentry/vue` + traces/logs (`VITE_SENTRY_DSN` or default `/3`)
- `OpenMontage studio`: `@sentry/react` + traces/logs (default `/16`)
- `greatbear-dtok-*`: `sentry-spring-boot-starter-jakarta` in common (set `SENTRY_DSN` per service, redeploy)
- Flutter Android: GlitchTip DSN `/2`

Host routing: aaPanel nginx terminates TLS for `errors.dtok.io` and proxies to GlitchTip (bypasses Coolify Traefik HTTP→HTTPS redirect on `:8080`). Ingress helper: docker `gt-errors-ingress` → `127.0.0.1:18082`.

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
