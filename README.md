<p align="center">
  <img src="docs/media/mark.svg" alt="AI Panel" width="72"/>
</p>

<h1 align="center">AI Panel</h1>

<p align="center">
  <strong>Self-hosted AI API gateway with per-user keys, prepaid balances and usage billing. MIT.</strong><br/>
  A turnkey, open-source self-hosted AI API gateway written in <b>Go (Kratos)</b> with a <b>React + Ant Design</b> console.<br/>
  One OpenAI / Anthropic-compatible endpoint → your upstream keys → your custom pricing rules → a key, a prepaid balance and a bill for every customer.<br/>
  Ships as a single Docker image. Install with one command, online or offline.
</p>

<p align="center">
  <a href="docs/media/ai-panel-promo.mp4"><img src="docs/media/ai-panel-demo.gif" alt="AI Panel demo: one endpoint, bring your own upstream keys, set pricing and quota rules, customer keys, quota & budget management, metering, one-command install" width="880" /></a>
</p>
<p align="center"><em>One endpoint → upstream pool → pricing rules → customer keys → quota & budget management → metering → one-command install (clips from the promo video).</em></p>

<p align="center">
  <a href="https://demo.ai.dtok.io/"><img src="https://img.shields.io/badge/live%20demo-demo.ai.dtok.io-22c55e?style=flat-square" alt="Live demo" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-A78BFA?style=flat-square" alt="License: MIT" /></a>
  <a href="https://github.com/ai-dashboad/ai-panel/releases"><img src="https://img.shields.io/github/v/release/ai-dashboad/ai-panel?style=flat-square&color=EC4899" alt="Release" /></a>
  <a href="https://github.com/ai-dashboad/ai-panel/stargazers"><img src="https://img.shields.io/github/stars/ai-dashboad/ai-panel?style=flat-square&color=6366F1" alt="GitHub stars" /></a>
  <img src="https://img.shields.io/badge/Go-Kratos-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go / Kratos" />
  <img src="https://img.shields.io/badge/React-Ant%20Design-61DAFB?style=flat-square&logo=react&logoColor=white" alt="React / Ant Design" />
</p>

<p align="center">
    <a href="https://linux.do" alt="LINUX DO">
        <img
            src="https://img.shields.io/badge/LINUX-DO-FFB003.svg?logo=data:image/svg%2bxml;base64,DQo8c3ZnIHhtbG5zPSJodHRwOi8vd3d3LnczLm9yZy8yMDAwL3N2ZyIgd2lkdGg9IjEwMCIgaGVpZ2h0PSIxMDAiPjxwYXRoIGQ9Ik00Ni44Mi0uMDU1aDYuMjVxMjMuOTY5IDIuMDYyIDM4IDIxLjQyNmM1LjI1OCA3LjY3NiA4LjIxNSAxNi4xNTYgOC44NzUgMjUuNDV2Ni4yNXEtMi4wNjQgMjMuOTY4LTIxLjQzIDM4LTExLjUxMiA3Ljg4NS0yNS40NDUgOC44NzRoLTYuMjVxLTIzLjk3LTIuMDY0LTM4LjAwNC0yMS40M1EuOTcxIDY3LjA1Ni0uMDU0IDUzLjE4di02LjQ3M0MxLjM2MiAzMC43ODEgOC41MDMgMTguMTQ4IDIxLjM3IDguODE3IDI5LjA0NyAzLjU2MiAzNy41MjcuNjA0IDQ2LjgyMS0uMDU2IiBzdHlsZT0ic3Ryb2tlOm5vbmU7ZmlsbC1ydWxlOmV2ZW5vZGQ7ZmlsbDojZWNlY2VjO2ZpbGwtb3BhY2l0eToxIi8+PHBhdGggZD0iTTQ3LjI2NiAyLjk1N3EyMi41My0uNjUgMzcuNzc3IDE1LjczOGE0OS43IDQ5LjcgMCAwIDEgNi44NjcgMTAuMTU3cS00MS45NjQuMjIyLTgzLjkzIDAgOS43NS0xOC42MTYgMzAuMDI0LTI0LjM4N2E2MSA2MSAwIDAgMSA5LjI2Mi0xLjUwOCIgc3R5bGU9InN0cm9rZTpub25lO2ZpbGwtcnVsZTpldmVub2RkO2ZpbGw6IzE5MTkxOTtmaWxsLW9wYWNpdHk6MSIvPjxwYXRoIGQ9Ik03Ljk4IDcwLjkyNmMyNy45NzctLjAzNSA1NS45NTQgMCA4My45My4xMTNRODMuNDI2IDg3LjQ3MyA2Ni4xMyA5NC4wODZxLTE4LjgxIDYuNTQ0LTM2LjgzMi0xLjg5OC0xNC4yMDMtNy4wOS0yMS4zMTctMjEuMjYyIiBzdHlsZT0ic3Ryb2tlOm5vbmU7ZmlsbC1ydWxlOmV2ZW5vZGQ7ZmlsbDojZjlhZjAwO2ZpbGwtb3BhY2l0eToxIi8+PC9zdmc+" /></a>
</p>

<p align="center"><b><a href="https://demo.ai.dtok.io/">Try the live demo →</a></b> sign in with <code>demo</code> / <code>demo123</code> (read-only demo data, no sign-up) · <a href="https://ai.dtok.io/">Website</a> · <a href="https://docs.ai.dtok.io/">Docs</a></p>

<p align="center">
  <img src="docs/media/hero-en.png" alt="AI Panel: open-source self-hosted AI API gateway" width="880" />
</p>

<p align="center"><a href="https://github.com/ai-dashboad/ai-panel/issues">Stuck deploying or integrating? Open an issue and I will help.</a></p>

<p align="center"><b>English</b> · <a href="README_zh-CN.md">简体中文</a></p>

> [!IMPORTANT]
> **🎁 Founding Self-Hoster Program — 20 free 1-on-1 deployment & lifetime maintenance slots**
>
> We are opening **20 slots** for teams and developers who want to self-host AI Panel. Each slot includes a free 1-on-1 deployment (single Docker image, online or offline), help configuring the upstream key pool and billing, and ongoing upgrade & troubleshooting support.
>
> **[Claim a Free Slot — Issue #7](https://github.com/ai-dashboad/ai-panel/issues/7)** · Try it first: [Live Demo](https://demo.ai.dtok.io/) (`demo` / `demo123`)

---

## Why AI Panel

| | |
|:---|:---|
| **One endpoint, two protocols** | OpenAI-compatible (`/v1/chat/completions`, `/v1/responses`, embeddings, images) and Anthropic-compatible (`/v1/messages`), with SSE streaming, tool calls and cross-protocol conversion. |
| **Upstream key pool** | OpenAI, Anthropic, Google, DeepSeek, OpenRouter and any OpenAI-compatible vendor. Priority tiers + weighted selection, per-key RPM and daily quota, health probes, cooldown and a provider circuit breaker. Upstream keys are encrypted at rest. |
| **Failover before the first byte** | 429 / 5xx / timeout / auth errors on one key move the request to the next healthy key while nothing has been written to the client, including SSE streams that fail before their first event. |
| **Per-customer keys, balances and limits** | Every customer gets their own `sk-…` key, a prepaid balance and RPM / TPM / concurrency limits; keys can be revoked at any time. One-click config for Claude Code / Cursor / Codex. |
| **Prepaid billing that adds up** | Each request places a worst-case balance hold, then settles the actual tokens exactly once (idempotent by request ID) and releases the remainder. |
| **Top-up and orders** | SKU catalogue, orders and a fulfilment console (manual delivery); optional online payment channels behind a switch. |
| **One image, anywhere** | Single Docker image (gateway + console), Docker Compose, one-command VPS install with automatic HTTPS, Coolify, or an offline / intranet bundle. SQLite by default, PostgreSQL optional. |

## Demo

<p align="center">
  ▶️ <a href="docs/media/ai-panel-promo.mp4"><b>Watch the full promo (1080p, 1:08)</b></a> ·
  <a href="docs/media/ai-panel-promo-zh.mp4">中文版 (1:03)</a> ·
  🌐 <a href="https://demo.ai.dtok.io/"><b>Try the live demo</b></a> ·
  📖 <a href="https://docs.ai.dtok.io/">Docs</a>
</p>
<p align="center"><sub>Self-host with Docker · bring your own upstream keys · custom pricing = cost × group × customer rate · MIT</sub></p>

<table>
  <tr>
    <td align="center" width="33%"><img src="docs/screenshots/en/01-dashboard.jpg" alt="Dashboard"/><br/><sub>Dashboard: traffic, spend, model mix</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/en/03-providers.jpg" alt="Providers"/><br/><sub>Upstream providers, key pool, failover</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/en/05-users.jpg" alt="Users and quota"/><br/><sub>Customers: balance and per-customer rate</sub></td>
  </tr>
  <tr>
    <td align="center" width="33%"><img src="docs/screenshots/en/04-keys.jpg" alt="API keys"/><br/><sub>A Panel key per customer</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/en/09-skus.jpg" alt="Product SKUs"/><br/><sub>Quota packs (SKUs)</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/en/10-orders.jpg" alt="Orders"/><br/><sub>Orders and fulfilment</sub></td>
  </tr>
</table>

<p align="center"><sub>Screenshots show the built-in demo data (<code>AI_PANEL_MODE=demo</code>), not real customers.</sub></p>

---

## Quick start

### Docker Compose (single image)

```bash
git clone https://github.com/ai-dashboad/ai-panel.git
cd ai-panel
cp .env.example .env
# edit .env: set JWT_SECRET (>= 32 random bytes) and AI_PANEL_ADMIN_PASSWORD

docker compose -f docker-compose.prod.yml up -d --build
# open http://localhost:8080 → sign in
# health: curl http://localhost:8080/healthz
```

The image is also published as `ghcr.io/ai-dashboad/ai-panel:latest`; `docker-compose.prod.yml` uses it when present, otherwise it builds locally.
See [DEPLOY.md §4](docs/DEPLOY.md#4-docker-compose-from-source) for MySQL / PostgreSQL + Redis profiles.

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

### Plain Docker

```bash
cp .env.example .env
docker build -t ai-panel .
docker run -d --name ai-panel -p 8080:8080 --env-file .env -v ai-panel-data:/data ai-panel
```

Coolify: point the app at this repo, see [`deploy/coolify/README.md`](deploy/coolify/README.md). All paths: [`docs/DEPLOY.md`](docs/DEPLOY.md).

### Local development

```bash
cp .env.example .env
make run-backend                 # :8080
cd ai-panel-web && npm run dev   # Vite proxies /api → :8080
```

**Local development only:** the seeded dev admin is `admin` / `password123`. Production installs should always set `AI_PANEL_ADMIN_PASSWORD`; `install.sh` generates one and shows it once.

### First request

1. **Providers** → add an upstream key (add several to form a pool).
2. **Users & Quota** → create a customer, allocate balance, set the customer's billing rate.
3. **API Keys** → create a key and copy the Claude Code / Cursor config.
4. Call the gateway:

```bash
curl https://your-host/v1/chat/completions \
  -H "Authorization: Bearer sk-your-panel-key" \
  -H "Content-Type: application/json" \
  -d '{"model": "gpt-4o-mini", "stream": true, "messages": [{"role": "user", "content": "Hello"}]}'
```

## Requirements (read before you call it "live")

| | Included in this repo / image? |
|:---|:---|
| Gateway + React console (single Docker image) | ✅ |
| SQLite by default (PostgreSQL supported) | ✅ |
| Auth, keys, catalogue, billing, top-up and delivery console | ✅ |
| Upstream OpenAI / Anthropic / DeepSeek / … API keys | ❌ **you provide** them in Providers |
| Customer balance | ❌ **you allocate** it from the Model Pool (or customers pay) |
| Online payments (Stripe, Epay, Alipay, WeChat, USDT) | ⚠️ implemented and unit-tested, **not yet exercised against live accounts**; test with a small real payment first |
| Marketplace auto-ship webhooks | ❌ roadmap only |
| Enterprise IM integration (Slack, Teams, Feishu/Lark, DingTalk, WeCom — access requests & balance/quota queries) | ❌ roadmap only ([docs/ROADMAP.md](docs/ROADMAP.md#phase-7-enterprise-internal-im-integration-)) |

The software boots without any upstream key; until you add one, chat calls answer "no upstream key" (demo chat is off
unless `AI_PANEL_DEMO_CHAT=1`). Be sure the way you operate the gateway complies with your upstream providers' terms and local rules.

## What it is

AI Panel is a **self-hosted AI API gateway with everything you need to manage API access**. Apps, IDEs and SDKs talk to one
base URL; behind it you plug in the upstream providers you already pay for. You decide what each model costs your
customers, hand every customer their own `sk-…` key and prepaid balance, manage quota and budget rules, and read usage and margin
in one console.

- **One endpoint.** `POST /v1/chat/completions`, `/v1/messages`, `/v1/responses`, embeddings, images, `GET /v1/models`.
  Streaming, tools and cross-protocol conversion (an OpenAI client can be served by an Anthropic upstream and back).
- **Bring your own upstream keys.** Key pool, cooldown / circuit breaker, health checks, model mapping, failover before
  the first byte. Upstream keys are encrypted at rest. The gateway does **not** ship free model capacity.
- **Your custom pricing rules.**
  `charge = model_cost × group_multiplier × customer_billing_rate`
  Peak / off-peak and cache prices are supported; the model pool tracks the raw cost, the customer sees the marked-up price.
- **A key, a balance, limits per customer.** Prepaid balance with a hold during in-flight calls, RPM / TPM /
  concurrency limits, revoke any time, one-click Claude Code / Cursor / Codex config download.
- **Quota & budget management.** SKU catalogue, orders and a fulfilment console work out of the box (manual delivery);
  online payment channels (Stripe, Epay, Alipay, WeChat Native, USDT-TRC20 (beta)) are implemented behind a switch.
- **Run it anywhere.** One-command VPS install with automatic HTTPS, Docker Compose, Coolify, plain Docker, or an
  **offline / intranet bundle**. Health-gated upgrades with automatic rollback.

Hosted site: **[ai.dtok.io](https://ai.dtok.io/)** · What is shipped and what is not, honestly: [`docs/DELIVERY.md`](docs/DELIVERY.md)

## How the pricing math works

| Step | Example |
|:---|---:|
| Model cost (raw, from the model pool) | `$0.0030` |
| × group multiplier (e.g. a "premium" group) | `× 1.20` |
| × customer billing rate (e.g. a customer tier) | `× 1.50` |
| **= price your customer is charged** | **`$0.0054`** (+80 %) |

Both multipliers are plain settings in the console. Usage, catalogue prices and the public `/pricing` page show the
customer price; the admin side keeps the raw cost. See [`docs/LIMITS_AND_BILLING.md`](docs/LIMITS_AND_BILLING.md).

## Engineering notes

### Streaming failover before the first byte

A streaming request is handled in two phases. Until the first canonical SSE event arrives, nothing is written to the
client: an HTTP error status, a stream that ends or idles out before its first event, or an in-band upstream error all
count as a failed attempt, and the request moves on to the next key or provider. Once the first event is forwarded the
response is committed; a later failure is reported in-band and the tokens consumed so far are settled.
A single request tries at most 3 keys per provider, and a 429 / 401 / 403 / 5xx on one key stays within that provider's pool,
while timeouts and transport errors move straight to the next provider.

### Key pool health

| Failure | Default cooldown |
|:---|:---|
| 429 with `Retry-After` | the server's value (clamped to 1 s … 1 h) |
| 429 without `Retry-After` | 30 s, doubled per consecutive failure, capped at 10 min |
| 5xx | 5 s, exponential, capped at 5 min |
| timeout | 10 s, exponential, capped at 5 min |
| 401 / 403 | 60 s, exponential; 3 consecutive → key marked **invalid** |
| provider-wide 5xx / timeout / network | 5 consecutive → provider circuit opens for 10 s … 2 min |

Cooldown state is persisted, so a restart does not send traffic back to a key that is still cooling down.

### Prepaid hold and settlement

```text
request ──▶ HoldBalance(worst case) ──▶ upstream call ──▶ SettleHold(actual tokens)
                 │                                              │
                 └─ available = balance − Σ open holds          ├─ close hold + deduct actual charge (one transaction)
                    reject if available < hold                  └─ release the remainder
            failure before any usage ──▶ ReleaseHold
```

Available balance is `balance − Σ open holds`, so concurrent requests from the same customer cannot overdraw it.
Hold, settle and release are idempotent per request ID; every balance writer takes the account row lock first, and
a janitor expires holds orphaned by a crash (default 10 min).

## From zero to selling tokens

| # | Step | What happens |
|:-:|:---|:---|
| 1 | **Install** | Docker Compose, one command on a VPS, or an offline bundle. |
| 2 | **Upstream** | Paste your provider keys in **Providers**; pool several, set priority, weight and the failover chain. |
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
| Usage & billing | Pre-hold → exactly-once settlement (stream and non-stream), call history, low-balance alerts |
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
| `backend/` | Go / Kratos gateway (`cmd/gateway`, `cmd/apiserver`), dispatch, `pkg/keypool`, billing (holds & settlement), channels, payments |
| `ai-panel-web/` | React + Ant Design console and public pages |
| `deploy/` | `install.sh`, compose files, Caddy, updater, offline bundle tooling |
| `ai-panel-promo/` | Remotion project that renders the promo video and stills |
| `docs/` | Delivery status, deploy, auth, payments, limits and billing, upgrade |

## Documentation

[Deploy](docs/DEPLOY.md) · [Delivery status](docs/DELIVERY.md) · [Billing & limits](docs/LIMITS_AND_BILLING.md) ·
[Channels](docs/CHANNELS.md) · [Payments](docs/PAYMENTS.md) · [Sign-in security](docs/AUTH.md) ·
[Upgrade](docs/UPGRADE.md) · [Support & notifications](docs/SUPPORT.md) · [Changelog](CHANGELOG.md) · [Security policy](SECURITY.md)

Online: [Docs site](https://docs.ai.dtok.io/) · [Website](https://ai.dtok.io/) · [Live demo](https://demo.ai.dtok.io/)

## Testing

```bash
make -C backend test
cd ai-panel-web && npm run test:e2e
```

## Tech stack

<img src="https://img.shields.io/badge/Go-Kratos-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" /> <img src="https://img.shields.io/badge/React-Ant%20Design-61DAFB?style=flat-square&logo=react&logoColor=white" alt="React" /> <img src="https://img.shields.io/badge/Docker-single%20image-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker" />

Go · Kratos · GORM (SQLite / PostgreSQL) · React · Vite · Ant Design · Caddy · Docker · Remotion (promo)

## Featured on

<p align="center">
  <a href="https://webspot.app" target="_blank" rel="noopener noreferrer"><img src="https://webspot.app/featured-light.svg" alt="Featured on Webspot" height="40" /></a>
  <a href="https://aihubs.ai" target="_blank" title="AiHubs - Discover The Best AI Tools" rel="noopener"><img src="https://aihubs.ai/badge/featured-on-aihubs.svg" alt="Featured on AiHubs" height="40" /></a>
  <a href="https://fastlaunch.io" target="_blank" rel="noopener"><img src="https://fastlaunch.io/images/badges/featured-light.svg" alt="Featured on FastLaunch" height="40" /></a>
  <a href="https://www.launchvault.dev" target="_blank" title="Featured on LaunchVault" rel="noopener"><img src="https://www.launchvault.dev/images/badges/launch-vault-badge.svg" alt="Featured on LaunchVault" height="40" /></a>
  <a href="https://aihuntlist.com/tool/ai-panel" target="_blank" rel="noopener noreferrer"><img src="https://aihuntlist.com/badge-light.svg" alt="Featured on aihuntlist.com" height="40" /></a>
  <a href="https://www.direct2app.com" target="_blank" rel="noopener"><img src="https://www.direct2app.com/featured-light.svg" alt="Featured On Direct2App" height="40" /></a>
  <a href="https://startupbase.io/products/ai?utm_source=startupbase&utm_medium=badge&utm_campaign=launch-badge-light" target="_blank" rel="noopener noreferrer"><img src="https://statics.startupbase.io/site/badges/launched-on-sb.svg" alt="Launched on StartupBase" height="40" /></a>
  <a href="https://askaiforit.com/tools/ai-panel" target="_blank" rel="noopener"><img src="https://askaiforit.com/badges/badge-3.svg" alt="Listed on Ask AI For It" height="40" /></a>
  <a href="https://findyouragent.ai" target="_blank" rel="noopener"><img src="https://findyouragent.ai/embed-badge-gradient.svg" alt="FindYourAgent" height="40" /></a>
  <a href="https://unitelist.com/product/ai-panel" target="_blank" rel="noopener"><img src="https://unitelist.com/assets/images/badge.png" alt="Listed on Unite List" height="54" /></a>
  <a href="https://startupvessel.com/product/ai-panel" target="_blank" rel="noopener"><img src="https://startupvessel.com/assets/images/badge.png" alt="Listed on Startup Vessel" height="54" /></a>
  <a href="https://launchpadly.co/startup/ai-panel?ref=badge" target="_blank" rel="noopener noreferrer" data-launchpadly-badge="ai-panel" data-launchpadly-badge-variant="listed-on"><img src="https://launchpadly.co/embed/badges/startup/ai-panel.svg?variant=listed-on" alt="Launchpadly Startup Directory" width="260" height="48" style="display:block;border:0;" /></a>
  <a href="https://toolrain.com/item/ai-panel" target="_blank" rel="noopener noreferrer"><img src="https://toolrain.com/badges/badge-listed-light.svg" alt="Listed on ToolRain" style="height: 60px; width: auto;" /></a>
</p>

<p align="center">
  <a href="https://aiagentsdirectory.com/" target="_blank" rel="noopener">AI Agents Directory</a>
  · <a href="https://neeed.directory/" target="_blank" rel="noopener">Neeed Directory</a>
  · <a href="https://www.toolpilot.ai/" target="_blank" rel="noopener">Toolpilot</a>
  · <a href="https://turbo0.com/" target="_blank" rel="noopener">Turbo0</a>
  · <a href="https://dang.ai/" target="_blank" rel="noopener">Dang.ai</a>
  · <a href="https://aifordevelopers.org/" target="_blank" rel="noopener">AI for Developers</a>
  · <a href="https://fazier.com/" target="_blank" rel="noopener">Fazier</a>
  · <a href="https://startupfa.me/" target="_blank" rel="noopener">StartupFame</a>
  · <a href="https://altern.ai/" target="_blank" rel="noopener">Altern.ai</a>
  · <a href="https://openi.cn/" target="_blank" rel="noopener">OpenI AI时代</a>
  · <a href="https://deeplaunch.io/" target="_blank" rel="noopener">DeepLaunch</a>
  · <a href="https://firstlook.tools/" target="_blank" rel="noopener">FirstLook Tools</a>
  · <a href="https://dofollow.tools/" target="_blank" rel="noopener">Dofollow.Tools</a>
  · <a href="https://self-hosted.directory/" target="_blank" rel="noopener">Self-Hosted Directory</a>
  · <a href="https://showmebest.ai/" target="_blank" rel="noopener">ShowMeBest AI</a>
  · <a href="https://openhunts.com/" target="_blank" rel="noopener">OpenHunts</a>
  · <a href="https://foundrlist.com/" target="_blank" rel="noopener">FoundrList</a>
  · <a href="https://shapelessai.com/" target="_blank" rel="noopener">ShapelessAI</a>
  · <a href="https://yourhack.ai/" target="_blank" rel="noopener">YourHack.ai</a>
  · <a href="https://uno.directory/" target="_blank" rel="noopener">Uno Directory</a>
  · <a href="https://huzzler.so/" target="_blank" rel="noopener">Huzzler</a>
  · <a href="https://startuptrusted.com/" target="_blank" rel="noopener">StartupTrusted</a>
  · <a href="https://shipybara.com/" target="_blank" rel="noopener">Shipybara</a>
  · <a href="https://realisticai.io/" target="_blank" rel="noopener">Realistic AI</a>
</p>

## Community

[LINUX DO](https://linux.do)

## License

Released under the [MIT License](LICENSE). Copyright (c) 2026 ai-dashboad.
