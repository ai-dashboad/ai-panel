<p align="center">
  <strong>AI Panel</strong>
</p>

<h1 align="center">Self-hosted AI API gateway</h1>

<p align="center">
  <strong>One OpenAI / Anthropic-compatible endpoint for your team.</strong><br/>
  Issue your own <code>sk-…</code> keys · route many upstream providers · quota, billing rate &amp; delivery ops — in one console.
</p>

<p align="center">
  <a href="https://ai.dtok.io/"><img src="https://img.shields.io/badge/live-ai.dtok.io-22c55e?style=flat-square" alt="Live" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-A78BFA?style=flat-square" alt="License: MIT" /></a>
  <a href="https://github.com/ai-dashboad/ai-panel/releases"><img src="https://img.shields.io/github/v/release/ai-dashboad/ai-panel?style=flat-square&color=EC4899" alt="Release" /></a>
  <img src="https://img.shields.io/badge/Go-Kratos-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/React-Ant%20Design-61DAFB?style=flat-square&logo=react&logoColor=white" alt="React" />
  <img src="https://img.shields.io/badge/API-OpenAI%20%2F%20Anthropic-7C3AED?style=flat-square" alt="API" />
</p>

<p align="center">
  <sub>Docker / Coolify one container · after boot open the app → login · paste <b>upstream</b> keys in Providers · allocate quota · issue employee keys</sub>
</p>

<p align="center">⭐ If this is useful, a star helps others find it.</p>

<p align="center"><b>English</b> · <a href="README_zh-CN.md">简体中文</a></p>

---

## Live

<p align="center">
  <a href="docs/media/ai-panel-promo.mp4"><img src="docs/media/ai-panel-demo.gif" alt="AI Panel promo: unified gateway, BYOK providers, billing rate, Claude/Cursor config" width="880" /></a>
</p>
<p align="center">
  <em>Live English console · Edge Jenny VO · BYOK · Panel Key · billing rate</em>
</p>

<p align="center">
  ▶️ <a href="docs/media/ai-panel-promo.mp4"><b>Watch full promo (1080p · EN UI · Jenny · ~51s)</b></a> ·
  🌐 <a href="https://ai.dtok.io/"><b>Try the live demo</b></a> ·
  🖼 <a href="docs/media/hero.png">Hero</a> ·
  <a href="docs/media/features.png">Features</a> ·
  <a href="docs/media/og.png">OG</a>
</p>

<p align="center">
  <a href="https://ai.dtok.io/pricing"><b>Model pricing</b></a> ·
  <a href="https://ai.dtok.io/docs"><b>Docs</b></a> ·
  <a href="https://ai.dtok.io/login"><b>Console</b></a> ·
  <a href="docs/DELIVERY.md">Delivery status</a>
</p>

<p align="center">
  <sub>
    Self-host with Docker · <b>bring your own upstream LLM keys</b> ·
    employees only need a Panel <code>sk-…</code> ·
    Claude Code / Cursor one-click config ·
    MIT
  </sub>
</p>

---

## What it is

AI Panel is a **self-hosted AI gateway and ops console**. Apps and IDEs talk to **one** base URL; you plug in OpenAI, Anthropic, DeepSeek, OpenRouter, and other upstreams behind the scenes. Staff get Panel-issued keys, group pricing, per-user billing rates, and usage history — without each person holding a vendor key.

- **Bring your own upstream keys.** Real model traffic needs keys in **Providers**. The gateway does not invent free Claude/GPT capacity.
- **One key for clients.** Claude Code, Cursor, Codex and OpenAI SDKs use your Panel `sk-…` plus the Panel base URL. Console can download Claude `settings.json`, an install script, or Cursor snippets.
- **Charge what you show.**  
  `employee_charge = model_cost × group_multiplier × user_billing_rate`  
  Usage and catalog sell prices include the rate; the model pool tracks raw cost.

Hosted demo: **[ai.dtok.io](https://ai.dtok.io/)** · Honest handoff: [`docs/DELIVERY.md`](docs/DELIVERY.md) · Coolify notes: [`deploy/coolify/README.md`](deploy/coolify/README.md)

---

## What you get (shipped)

| Module | What it does |
|:---|:---|
| Unified API | `POST /v1/chat/completions`, `/v1/messages`, embeddings, images / WAND, `GET /v1/models` |
| API Keys | Create / revoke Panel keys; one-click Claude Code & Cursor config download |
| Providers | Upstream channels, key pool, routing / failover |
| Models & groups | Catalog, peak/off-peak & cache prices, group multipliers |
| Users & Quota | Allocate pool balance; set per-user **billing rate** (e.g. 2×) |
| Usage | Balance, spent totals, call history (amounts include rate) |
| Top-up | CNY SKU apply → admin **Delivery** fulfillment (**no** payment gateway) |
| Public site | `/pricing`, `/docs` for catalog and client setup |

---

## Requirements (read before you call it “live”)

| | Included in this repo / image? |
|:---|:---|
| Gateway + React console (single Docker image) | ✅ |
| SQLite by default (MySQL optional) | ✅ |
| Auth, keys, catalog, billing, delivery console | ✅ |
| Upstream OpenAI / Anthropic / DeepSeek / … API keys | ❌ **you provide** in Providers |
| Employee quota (balance) | ❌ **you allocate** from Model Pool |
| Alipay / WeChat / Stripe | ❌ not shipped — top-up is manual Delivery |
| Taobao auto-ship webhooks | ❌ roadmap only |

Compose / image boots the **software**. Paste upstream keys and allocate quota when you want real completions. Until then, chat returns “no upstream key” (demo chat is off unless `AI_PANEL_DEMO_CHAT=1`).

---

## Quick start

### Docker

```bash
cp .env.example .env
docker build -t ai-panel .
docker run --rm -p 8080:8080 --env-file .env ai-panel
# open http://localhost:8080 → login
# health: GET http://localhost:8080/healthz
```

Coolify: point the app at this repo; see [`deploy/coolify/README.md`](deploy/coolify/README.md).

### Local development

```bash
cp .env.example .env
make run-backend                 # :8080
cd ai-panel-web && npm run dev   # Vite proxies /api → :8080
```

Seeded admin: `admin` / `password123` — **change immediately**.

After boot:

1. **Providers** → add at least one upstream API key  
2. **Users & Quota** → allocate balance (and set billing rate if needed)  
3. **API Keys** → create a key → download Claude / Cursor config  
4. Call `https://your-host/v1/chat/completions` with that key  

---

## Layout

```text
ai-panel/
├── backend/          # Go/Kratos gateway (cmd/gateway, cmd/apiserver)
├── ai-panel-web/     # React + Ant Design console + public pages
├── deploy/           # Coolify helpers
├── docs/             # Delivery status, roadmap, migration
└── Dockerfile        # UI + gateway one image
```

Java Spring / Eureka trees are removed — see [`docs/JAVA_REMOVED.md`](docs/JAVA_REMOVED.md).

## Response envelope

```json
{ "code": 200, "message": "Success", "data": {}, "timestamp": 0, "requestId": "" }
```

## Testing

```bash
make -C backend test
cd ai-panel-web && npm run build
# optional: PLAYWRIGHT_BASE_URL=https://ai.dtok.io npm run test:e2e
```

## Tech stack

Go · Kratos · GORM (SQLite / MySQL) · React · Vite · Ant Design · Docker / Coolify

## License

Released under the [MIT License](LICENSE). Copyright (c) 2026 ai-dashboad.
