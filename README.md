<p align="center">
  <img src="docs/media/mark.svg" alt="AI Panel" width="72"/>
</p>

<h1 align="center">AI Panel</h1>

<p align="center">
  <strong>The open-source, turnkey token relay store.</strong><br/>
  Launch your own AI API reselling site with one command: plug in upstream keys, set your markup, sell top-ups, bill every customer.<br/>
  开箱即用的 Token 中转站售卖系统 · <a href="README_zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://ai.dtok.io/"><img src="https://img.shields.io/badge/live%20demo-ai.dtok.io-22c55e?style=flat-square" alt="Live demo" /></a>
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

<p align="center"><b>English</b> · <a href="README_zh-CN.md">简体中文</a></p>

## Open your relay store

```bash
# on a fresh Linux VPS, with automatic HTTPS
curl -fsSL https://docs.ai.dtok.io/install.sh | sudo bash -s -- --domain api.yourstore.com --email you@example.com

# or look around first with demo data
docker run --rm -p 8080:8080 -e AI_PANEL_MODE=demo ghcr.io/ai-dashboad/ai-panel:latest
```

> **部署或接入遇到问题？联系作者，我来帮你解决 / Need help deploying or integrating? Contact the author.**
>
> [GitHub Issues](https://github.com/ai-dashboad/ai-panel/issues)
>
> **Extra contact (placeholder, not live):** WeChat / Telegram / email — the owner will paste the channel here.

1. **Upstream:** paste your provider keys in Providers, pool them, set the failover chain
2. **Prices:** cost × group multiplier × customer rate, plus peak and cache prices
3. **Top-ups:** publish top-up packs (SKUs); switch on Stripe, Epay / Alipay / WeChat Pay / USDT <sup>beta</sup>, or fulfil by hand
4. **Customers:** open sign-up, invite-only or closed; every customer gets a key, a balance and limits
5. **Operate:** watch traffic, spend, margin and orders on the dashboard; upgrade from the console

## What an operator gets

| | Status |
|---|---|
| Upstream key pools, health checks, circuit breaker, failover, model mapping | ✅ |
| Markup pricing, public /pricing and /docs pages | ✅ |
| Customers, balances, invite codes, RPM / TPM / concurrency limits | ✅ |
| Exactly-once usage billing, incl. streams cut off midway | ✅ |
| Top-up packs, orders, manual fulfilment console | ✅ |
| Stripe checkout | ✅ test mode verified |
| Epay / Alipay / WeChat Pay / USDT-TRC20 | ✅ <sup>beta</sup> |
| Marketplace webhook auto-delivery | ✅ <sup>beta</sup> |
| Subscription plans | ✅ <sup>beta</sup> |
| Claude Code / Cursor / Codex / Gemini CLI config for your customers | ✅ |
| One-command install (`install.sh`) | ✅ <sup>beta</sup> |
| Offline bundle, console upgrade with rollback | ✅ |

<sup>beta</sup> = in the repo, not fully live-tested yet.

## AI Panel vs New API / One API (for operators)

| Operator need | AI Panel | New API | One API |
|---|---|---|---|
| Online payment channels | Stripe ✅ · Epay / Alipay / WeChat / USDT <sup>beta</sup> | 请按实测填写 | 请按实测填写 |
| Top-up packs + order fulfilment console | ✅ | 请按实测填写 | 请按实测填写 |
| Redeem codes | ❌ not yet | 请按实测填写 | 请按实测填写 |
| Markup: group × customer rate, peak / cache prices | ✅ | 请按实测填写 | 请按实测填写 |
| Prepaid hold + exactly-once streaming billing | ✅ | 请按实测填写 | 请按实测填写 |
| Invite-only registration | ✅ | 请按实测填写 | 请按实测填写 |
| Marketplace webhook auto-delivery | <sup>beta</sup> | 请按实测填写 | 请按实测填写 |
| Subscription plans | <sup>beta</sup> | 请按实测填写 | 请按实测填写 |
| One-command install (`install.sh`) | <sup>beta</sup> | 请按实测填写 | 请按实测填写 |
| Offline install + console upgrade with rollback | ✅ | 请按实测填写 | 请按实测填写 |

> Operators are responsible for complying with their upstream providers' terms and local rules. AI Panel is software and ships no model capacity. This is not legal advice.

Hosted demo: **[ai.dtok.io](https://ai.dtok.io/)** · What is shipped and what is not, honestly: [`docs/DELIVERY.md`](docs/DELIVERY.md)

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
| Stripe checkout | ✅ test mode verified |
| Epay / Alipay / WeChat Pay / USDT-TRC20 | ✅ <sup>beta</sup> |
| Marketplace webhook auto-delivery, subscription plans | ✅ <sup>beta</sup> |
| One-command install (`install.sh`) | ✅ <sup>beta</sup> |

The software boots without any upstream key; until you add one, chat calls answer "no upstream key" (demo chat is off
unless `AI_PANEL_DEMO_CHAT=1`). Operators are responsible for complying with their upstream providers' terms and local rules.

## Quick start

### One command (Linux VPS)

The install command is in [Open your relay store](#open-your-relay-store). It installs Docker if missing, generates secrets and a random admin password (shown once), starts the gateway behind Caddy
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

## Community

**部署或接入遇到问题？联系作者，我来帮你解决 / Need help deploying or integrating? Contact the author.** [GitHub Issues](https://github.com/ai-dashboad/ai-panel/issues)

**Extra contact (placeholder, not live):** WeChat / Telegram / email — the owner will paste the channel here.

[LINUX DO](https://linux.do)

⭐ Star the repo to follow releases.
