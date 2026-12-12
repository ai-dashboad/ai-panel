# AI Panel public demo

A read-only, always-populated copy of the console for marketing (`demo.ai.dtok.io`).
It runs the **same Docker image** as production; `AI_PANEL_MODE=demo` is the only switch.

## What demo mode does

| Behaviour | Detail |
| --- | --- |
| Dataset | ~30 days of requests, 6+ providers/models, ~10 employees, API keys, pool, groups, alerts, SKUs + external orders, MCP/skills/prompts/sessions. All timestamps are relative to "now". |
| Read-only | Every `POST/PUT/PATCH/DELETE` is answered with HTTP 403 `Demo is read-only. Deploy your own in 1 minute: <docs url>` (the console shows it as a toast, it does **not** log out). Allowed: login/logout and the sandboxed chat endpoint. |
| Sandboxed chat | `POST /v1/chat/completions` and `/v1/messages` return a canned mock reply (JSON and SSE). **No upstream provider is ever called.** Rate limited to 30 req/min per IP. |
| Secrets | Provider keys are masked fake values; reveal/secret endpoints and payment settings return `{"masked":true}`. |
| Reset | The whole dataset is wiped and re-generated at startup and every `AI_PANEL_DEMO_RESET_HOURS` (default 6). User IDs are stable so open sessions stay valid. |
| Login | `demo` / `demo123` (admin role, so every page is visible). The login page shows an "Enter demo" button. |
| Banner | A sticky banner links to `AI_PANEL_DOCS_URL`. |
| Updates | Version check / one-click upgrade are disabled. |

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `AI_PANEL_MODE` | _(unset = production)_ | Set to `demo` to enable demo mode. |
| `AI_PANEL_DEMO_RESET_HOURS` | `6` | Re-seed interval in hours. `0` disables periodic reset (startup seed only). |
| `AI_PANEL_DOCS_URL` | `https://docs.ai.dtok.io` | Link used in the banner and in the 403 message. |
| `AI_PANEL_GITHUB_URL` | `https://github.com/ai-dashboad/ai-panel` | GitHub link exposed via `GET /api/v1/system/mode`. |
| `JWT_SECRET` | _(random per start)_ | Optional in demo mode. |

`GET /api/v1/system/mode` (public) → `{"mode":"demo","docsUrl":"…","githubUrl":"…","demoUsername":"demo","demoPassword":"demo123"}`.
In production it returns `{"mode":"production",…}` without credentials.

## Deploy on Coolify (second application)

1. In the existing AI Panel project create **a new application → Docker Compose**, source: this repo,
   compose file `deploy/demo/docker-compose.yml` (or paste it).
2. Domain: `demo.ai.dtok.io` → service `gateway`, port `8080`.
3. (Optional) set `AI_PANEL_VERSION` to pin a tag; leave `AI_PANEL_IMAGE` default to use `ghcr.io/ai-dashboad/ai-panel`.
4. Deploy. The first start seeds the dataset; check `https://demo.ai.dtok.io/api/v1/system/mode`.
5. Do **not** attach the production database/volume and do **not** set real provider keys, SMTP or payment secrets on this app.
6. Redeploy (or restart) to force an immediate reset; otherwise it resets itself every 6 hours.

## Local run

```bash
cd backend
AI_PANEL_MODE=demo DATABASE_DRIVER=sqlite DATABASE_DSN=file:/tmp/demo.db \
  HTTP_ADDR=:18080 WEB_ROOT=../ai-panel-web/dist go run ./cmd/gateway
```
