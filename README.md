<p align="center">
  <img src="docs/media/mark.svg" alt="AI Panel" width="72"/>
</p>

<h1 align="center">AI Panel</h1>

<p align="center">
  <strong>The open-source, turnkey token relay store: launch your own AI API reselling site.</strong><br/>
  One OpenAI / Anthropic-compatible endpoint → your upstream keys → your sell price → a key, a balance and a bill for every customer.<br/>
  Self-host it with one command, online or offline.
</p>

<p align="center">
  <a href="https://ai.dtok.io/"><img src="https://img.shields.io/badge/live%20demo-ai.dtok.io-22c55e?style=flat-square" alt="Live demo" /></a>
  <a href="https://demo.ai.dtok.io/"><img src="https://img.shields.io/badge/demo-demo.ai.dtok.io-0ea5e9?style=flat-square" alt="Demo" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-A78BFA?style=flat-square" alt="License: MIT" /></a>
  <a href="https://github.com/ai-dashboad/ai-panel/releases"><img src="https://img.shields.io/github/v/release/ai-dashboad/ai-panel?style=flat-square&color=EC4899" alt="Release" /></a>
  <a href="https://github.com/ai-dashboad/ai-panel/stargazers"><img src="https://img.shields.io/github/stars/ai-dashboad/ai-panel?style=flat-square&color=6366F1" alt="GitHub stars" /></a>
  <img src="https://img.shields.io/badge/Go-Kratos-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/React-Ant%20Design-61DAFB?style=flat-square&logo=react&logoColor=white" alt="React" />
  <img src="https://img.shields.io/badge/Docker-one--command%20install-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker" />
</p>

<p align="center">
  <img src="docs/media/hero-en.png" alt="AI Panel: open-source token relay and resale" width="880" />
</p>

<p align="center">⭐ If this is useful, a star helps others find it.</p>

<p align="center"><a href="https://github.com/ai-dashboad/ai-panel/issues">Stuck deploying or integrating? Contact the author and I will help.</a></p>

<p align="center"><b>English</b> · <a href="README_zh-CN.md">简体中文</a></p>

## Demo

<p align="center">
  <a href="docs/media/ai-panel-promo.mp4"><img src="docs/media/ai-panel-demo.gif" alt="AI Panel demo: one endpoint, bring your own upstream keys, set the sell price, customer keys, top-up packs, metering, one-command install" width="880" /></a>
</p>
<p align="center"><em>One endpoint → upstream pool → sell price → customer keys → top-up packs → metering → one-command install (clips from the promo video).</em></p>

<p align="center">
  ▶️ <a href="docs/media/ai-panel-promo.mp4"><b>Watch the full promo (1080p, 1:08)</b></a> ·
  <a href="docs/media/ai-panel-promo-zh.mp4">中文版 (1:03)</a> ·
  🌐 <a href="https://ai.dtok.io/"><b>Try the live demo</b></a> ·
  📖 <a href="https://ai.dtok.io/docs">Docs</a>
</p>
<p align="center"><sub>Self-host with Docker · bring your own upstream keys · sell price = cost × group × customer rate · MIT</sub></p>

<table>
  <tr>
    <td align="center" width="33%"><img src="docs/screenshots/en/01-dashboard.jpg" alt="Dashboard"/><br/><sub>Dashboard: traffic, spend, model mix</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/en/03-providers.jpg" alt="Providers"/><br/><sub>Upstream providers, key pool, failover</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/en/05-users.jpg" alt="Users and quota"/><br/><sub>Customers: balance and per-customer rate</sub></td>
  </tr>
  <tr>
    <td align="center" width="33%"><img src="docs/screenshots/en/04-keys.jpg" alt="API keys"/><br/><sub>A Panel key per customer</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/en/09-skus.jpg" alt="Product SKUs"/><br/><sub>Top-up packs (SKUs)</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/en/10-orders.jpg" alt="Orders"/><br/><sub>Orders and fulfilment</sub></td>
  </tr>
</table>

<p align="center"><sub>Screenshots show the built-in demo data (<code>AI_PANEL_MODE=demo</code>), not real customers.</sub></p>

---

## What it is

AI Panel is a **self-hosted token relay with everything you need to resell access**. Apps, IDEs and SDKs talk to one
base URL; behind it you plug in the upstream providers you already pay for. You decide what each model costs your
customers, hand every customer their own `sk-…` key and balance, sell top-up packs, and read the usage and the margin
in one console.

- **One endpoint.** `POST /v1/chat/completions`, `/v1/messages`, `/v1/responses`, embeddings, images, `GET /v1/models`.
  Streaming, tools and cross-protocol conversion (an OpenAI client can be served by an Anthropic upstream and back).
- **Bring your own upstream keys.** OpenAI, Anthropic, Google, DeepSeek, OpenRouter and any OpenAI-compatible
  vendor. Key pool, cooldown / circuit breaker, health checks, model mapping, failover before the first byte.
  Upstream keys are encrypted at rest. The gateway does **not** ship free model capacity.
- **Your sell price.**  
  `charge = model_cost × group_multiplier × customer_billing_rate`  
  Peak / off-peak and cache prices are supported; the model pool tracks the raw cost, the customer sees the marked-up price.
- **A key, a balance, limits per customer.** Prepaid balance with a hold during in-flight calls, RPM / TPM /
  concurrency limits, revoke any time, one-click Claude Code / Cursor / Codex config download.
- **Sell top-up packs.** SKU catalogue, orders and a fulfilment console work out of the box (manual delivery);
  online payment channels (Stripe, Epay, Alipay, WeChat Native, USDT-TRC20 (beta)) are implemented behind a switch.
- **Run it anywhere.** One-command VPS install (beta) with automatic HTTPS, Coolify, plain Docker, or an **offline / intranet
  bundle** for servers with no internet. Health-gated upgrades with automatic rollback.

Hosted demo: **[ai.dtok.io](https://ai.dtok.io/)** · What is shipped and what is not, honestly: [`docs/DELIVERY.md`](docs/DELIVERY.md)

## How the resale math works

| Step | Example |
|:---|---:|
| Model cost (raw, from the model pool) | `$0.0030` |
| × group multiplier (e.g. a "premium" group) | `× 1.20` |
| × customer billing rate (e.g. a reseller tier) | `× 1.50` |
| **= price your customer is charged** | **`$0.0054`** (+80 %) |

Both multipliers are plain settings in the console. Usage, catalogue prices and the public `/pricing` page show the
customer price; the admin side keeps the raw cost. See [`docs/LIMITS_AND_BILLING.md`](docs/LIMITS_AND_BILLING.md).

## From zero to selling tokens

| # | Step | What happens |
|:-:|:---|:---|
| 1 | **Install** | One command on a VPS (or an offline bundle). The admin password is generated and shown once. |
| 2 | **Upstream** | Paste your provider keys in **Providers**; pool several, set the failover chain. |
| 3 | **Prices** | Pick models, group multipliers and peak / cache prices in **Models**. |
| 4 | **Customers** | Create users, allocate balance from the **Model Pool**, set each customer's billing rate. |
| 5 | **Keys** | Each customer creates (or you issue) a Panel key; they paste the base URL and key into their tool. |
| 6 | **Top-up** | Publish SKUs; customers apply or pay, you fulfil in **Delivery → Orders** (or let a payment channel do it). |
| 7 | **Operate** | Watch usage, spend and alerts; upgrade from the console. |

## Platform modules

| Module | What it does |
|:---|:---|
| Unified API | OpenAI chat / responses, Anthropic messages, embeddings, images; true SSE streaming; protocol conversion |
| Providers & channels | Upstream channels, key pool, health, circuit breaker, model mapping, failover |
| Models & groups | Catalogue, peak / off-peak and cache prices, group multipliers, public `/pricing` and `/docs` |
| Users & quota | Allocate pool balance, per-customer billing rate, reset a customer's password |
| API keys & Connect | Create / revoke keys, per-key limits, Claude Code / Cursor / Codex / Gemini CLI snippets |
| Usage & billing | Exactly-once settlement (stream and non-stream), call history, low-balance alerts |
| Top-up & delivery | SKUs, orders, manual fulfilment, optional online payment channels |
| Sign-in security | Password lock-out, TOTP, passkeys, QR sign-in, OAuth (GitHub / Google / Discord), e-mail reset |
| Customer communication | Live-chat widget, Telegram / e-mail / webhook notifications for top-ups and low balance |
| Operations | Demo mode, one-command install, offline bundles, console upgrade with rollback, English / 简体中文 / 日本語 UI |

<details>
<summary><b>More screenshots</b></summary>

Models & groups
![Models](docs/screenshots/en/02-models.jpg)

Model pool
![Model pool](docs/screenshots/en/06-pool.jpg)

Usage
![Usage](docs/screenshots/en/07-usage.jpg)

Top-up
![Top-up](docs/screenshots/en/08-recharge.jpg)

Connect (Claude Code / Cursor / SDK snippets)
![Connect](docs/screenshots/en/11-connect.jpg)

Public pricing page
![Pricing](docs/screenshots/en/12-pricing.jpg)

</details>

## Architecture

```text
  Claude Code · Cursor · Codex · OpenAI / Anthropic SDKs · curl
                        │  Panel sk-… key
                        ▼
        ┌───────────────────────────────┐
        │  AI Panel gateway  (Go/Kratos)│ ── React console (Ant Design)
        │  auth · limits · pricing ·    │
        │  routing · failover · billing │ ──▶ SQLite (default) / PostgreSQL
        └──────────────┬────────────────┘
                       │  your upstream keys
        OpenAI · Anthropic · Google · DeepSeek · OpenRouter · …
```

| Path | Contents |
|:---|:---|
| `backend/` | Go / Kratos gateway (`cmd/gateway`, `cmd/apiserver`), dispatch, billing, channels, payments |
| `ai-panel-web/` | React + Ant Design console and public pages |
| `deploy/` | `install.sh`, compose files, Caddy, updater, offline bundle tooling |
| `ai-panel-promo/` | Remotion project that renders the promo video and stills |
| `docs/` | Delivery status, deploy, auth, payments, limits and billing, upgrade |

## Requirements (read before you call it "live")

| | Included in this repo / image? |
|:---|:---|
| Gateway + React console (single Docker image) | ✅ |
| SQLite by default (PostgreSQL supported) | ✅ |
| Auth, keys, catalogue, billing, top-up and delivery console | ✅ |
| Upstream OpenAI / Anthropic / DeepSeek / … API keys | ❌ **you provide** them in Providers |
| Customer balance | ❌ **you allocate** it from the Model Pool (or customers pay) |
| Online payments (Stripe, Epay, Alipay, WeChat, USDT) | ⚠️ implemented and unit-tested, **not yet exercised against live accounts**; test with a small real payment first |
| Taobao-style auto-ship webhooks | ❌ roadmap only |

The software boots without any upstream key; until you add one, chat calls answer "no upstream key" (demo chat is off
unless `AI_PANEL_DEMO_CHAT=1`). Be sure the way you resell complies with your upstream providers' terms and local rules.

## Quick start

### One command (Linux VPS)

```bash
# plain HTTP on :80, evaluate first
curl -fsSL https://docs.ai.dtok.io/install.sh | sudo bash

# production: automatic HTTPS
curl -fsSL https://docs.ai.dtok.io/install.sh | sudo bash -s -- --domain panel.example.com --email you@example.com
```

Installs Docker if missing, generates secrets and a random admin password (shown once), starts the gateway behind Caddy
and installs the `ai-panel` helper (`status`, `logs`, `upgrade`, `backup`, `restore`, `passwd`, …).
**No internet on the server?** Use the offline bundle attached to every release:
`sudo bash install.sh --offline` ([DEPLOY.md §5](docs/DEPLOY.md#5-offline--intranet-install)).

### Docker

```bash
cp .env.example .env
docker build -t ai-panel .
docker run --rm -p 8080:8080 --env-file .env ai-panel
# open http://localhost:8080 → sign in
# health: GET http://localhost:8080/healthz
```

Coolify: point the app at this repo, see [`deploy/coolify/README.md`](deploy/coolify/README.md). All paths:
[`docs/DEPLOY.md`](docs/DEPLOY.md).

### Local development

```bash
cp .env.example .env
make run-backend                 # :8080
cd ai-panel-web && npm run dev   # Vite proxies /api → :8080
```

Seeded dev admin: `admin` / `password123` (**change it**; installs from `install.sh` get a random password).

Then: **Providers** → add an upstream key · **Users & Quota** → allocate balance / set the rate · **API Keys** → create a
key → copy the Claude Code / Cursor config · call `https://your-host/v1/chat/completions` with it.

## Documentation

[Deploy](docs/DEPLOY.md) · [Delivery status](docs/DELIVERY.md) · [Billing & limits](docs/LIMITS_AND_BILLING.md) ·
[Channels](docs/CHANNELS.md) · [Payments](docs/PAYMENTS.md) · [Sign-in security](docs/AUTH.md) ·
[Upgrade](docs/UPGRADE.md) · [Support & notifications](docs/SUPPORT.md) · [Changelog](CHANGELOG.md)

## Testing

```bash
make -C backend test
cd ai-panel-web && npm run test:e2e
```

## Tech stack

Go · Kratos · GORM (SQLite / PostgreSQL) · React · Vite · Ant Design · Caddy · Docker · Remotion (promo)

## License

Released under the [MIT License](LICENSE). Copyright (c) 2026 ai-dashboad.

[LINUX DO](https://linux.do)
