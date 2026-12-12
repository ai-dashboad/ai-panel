# AI Panel — Delivery status (actual completion)

> Handoff document. Marketing claims must match this file.  
> Do **not** call the deployment “LLM-ready” until the go-live checklist is green.

**Live:** [https://ai.dtok.io](https://ai.dtok.io) · **README:** [../README.md](../README.md) · [中文](../README_zh-CN.md)

---

## Product level (one sentence)

**Delivered:** self-hosted gateway + ops console (keys, routing, billing rate, top-up Delivery, public docs).  
**Not included until you configure it:** real upstream completions (your Provider API keys + employee balance).

Same honesty pattern as “bring your own keys” products: the software ships; model capacity is yours.

---

## Completion overview

| Area | Status | Notes |
|------|--------|--------|
| Auth / JWT / roles | **Done** | Change seeded `admin` / `password123` |
| Console (React) | **Done** | Core ops pages |
| Public `/pricing` `/docs` | **Done** | Catalog + client setup |
| API Keys + Claude/Cursor one-click | **Done** | settings.json / install script / Cursor snippet |
| Providers / catalog / groups | **Done** | Group multiplier in display **and** charge |
| Peak / cache pricing | **Done** | Asia/Shanghai peak windows |
| Per-user billing rate | **Done** | `cost × group × userRate`; UI shows marked-up $ |
| Quota allocate / pool | **Done** | Users & Quota + Model Pool |
| Top-up → Delivery | **Done (manual)** | Fallback when no payment provider is enabled |
| Online payment (balance top-up + SKU) | **Code done; not live-verified** | Stripe, Epay, Alipay, WeChat Native, USDT-TRC20 — see below and [PAYMENTS.md](PAYMENTS.md) |
| Gateway protocols | **Done (code)** | chat / messages / embeddings / images / WAND |
| Playwright page E2E | **Done** | Console UI smoke |
| Real upstream LLM call | **Ops-dependent** | Needs Provider keys + balance |
| Marketplace auto-delivery | **Not shipped** | Roadmap |
| Subscription plan engine | **Partial** | Request workflow only |
| VPS one-click install (`deploy/install.sh`) | **Generated + locally smoke-tested; not run on a real VPS** | See [Deployment & upgrade status](#deployment--upgrade-status) |
| Versioning / update notice / console upgrade | **Code + tests done; end-to-end restart not run against real Watchtower** | [DEPLOY.md](DEPLOY.md), [UPGRADE.md](UPGRADE.md) |
| Release pipeline (GHCR multi-arch + GitHub Release) | **Workflow written; never executed** | First tag will be the first real run |

---

## Deployment & upgrade status

| Item | Verified locally | Not verified |
|---|---|---|
| `install.sh` logic: arg validation, secret generation, `.env` merge on re-run, compose/Caddyfile generation (domain / no-domain / `--no-watchtower`), `docker compose config`, `--dry-run`, uninstall/purge, helper-CLI syntax + shellcheck | ✅ `deploy/test-install.sh` (70+ checks, fake `docker` shim, no daemon) | ❌ no real Linux VPS run: Docker auto-install, systemd, real image pull, Let's Encrypt issuance, `hostname -I` URL, CentOS/Alpine paths |
| `ai-panel` helper CLI (`backup`/`restore`/`upgrade`/`passwd`…) | ⚠️ control flow exercised against a fake `docker` shim (backup/restore/upgrade pin/passwd) + shellcheck | ❌ never run against real containers (the tar-inside-container backup/restore and volume lookup are untested) |
| Dockerfile (ldflags version, non-root user, entrypoint chown, OCI labels) | ⚠️ reviewed; Go binary built with the same ldflags and run | ❌ `docker build` not run (no Docker daemon available); arm64 (QEMU/CGO sqlite) build untested |
| `GET /api/v1/system/version` + GitHub release check (cache, disable, failure, semver, prerelease) | ✅ Go tests + live run against a fake releases server | ❌ real api.github.com rate limits |
| `POST /api/v1/admin/system/upgrade` → Watchtower API (auth, 501 unsupported, demo refuse, failure/`unchanged` reporting) | ✅ Go tests + live run against a fake Watchtower | ❌ real Watchtower: container actually replaced, restart timing, rolling-restart behaviour |
| Console update badge / modal / progress (dark theme) | ✅ browser-checked up to the progress steps | ❌ light theme not eyeballed; real restart + reload not observed |
| First-run admin password (`AI_PANEL_ADMIN_PASSWORD`), `gateway admin-reset-password` | ✅ Go tests (seed, hardened install skips public `employee`, reset) | — |
| `release.yml` / `ci.yml` | ⚠️ YAML parses | ❌ never run on GitHub; GHCR package visibility and first tag are manual steps |

## Online payment status (per provider)

| Provider | Unit-tested (no network) | Live-verified |
|---|---|---|
| Stripe Checkout + webhook | ✅ HMAC signature/tolerance, event parsing, form encoding, idempotent credit, amount tamper | ❌ no live/test-mode account run |
| Epay (MD5) | ✅ sign vectors, notify GET/POST, tamper, idempotent credit | ❌ |
| Alipay RSA2 (page / precreate) | ✅ own-key sign/verify, notify forgery/tamper/app_id/amount, precreate response signature (forged/unsigned/tampered rejected; mock server) | ❌ no sandbox run |
| WeChat Pay v3 Native | ✅ request signature, notify platform-cert signature + 5-min timestamp + fail-closed, cert download/decrypt/cache/rotation (locally generated keys + httptest), AES-256-GCM decrypt/forgery | ❌ never run against real WeChat (real cert chain/serial format unverified) |
| Payment secrets at rest | ✅ AES-256-GCM (`enc:v1:`), key from `AI_PANEL_SECRET_KEY`/`JWT_SECRET`, startup migration idempotent, admin API masked | ⚠️ plaintext (+WARN) if no key is set; no key rotation tool |
| USDT TRC20 (TronGrid poll / Epusdt) | ✅ unique-amount allocation, transfer matching, poller settle, Epusdt MD5 | ❌ no real chain/gateway run |
| Core (idempotent settle, SKU server-side price, masked secrets, admin mark-paid) | ✅ incl. concurrent settle | — |

Treat each provider as **beta until you complete one real small payment** end to end.

## Requirements (like OpenMontage “you provide”)

| | In image / repo? |
|:---|:---|
| Gateway + console | ✅ |
| Upstream LLM API keys | ❌ you provide |
| Employee quota | ❌ you allocate |
| Payment gateway | ❌ you provide merchant/API credentials per provider (code ships, off by default) |

Demo chat is **off** unless `AI_PANEL_DEMO_CHAT=1`.

---

## Go-live checklist

1. [ ] Change admin password  
2. [ ] Providers → add ≥1 upstream API key  
3. [ ] Model Pool budget OK; Users & Quota → allocate balance  
4. [ ] Set billing rate per user if markup needed  
5. [ ] Create API Key → download Claude / Cursor config  
6. [ ] Smoke real `POST /v1/chat/completions` and/or `/v1/messages`  
7. [ ] Confirm `AI_PANEL_DEMO_CHAT` unset in production  

---

## Billing formula (shipped)

```
employee_charge = model_cost × group_price_multiplier × user_billing_rate
```

- Employee-facing amounts **include** multipliers  
- Pool `consumed` tracks **raw** model cost  

---

## Verify

```bash
make -C backend test
cd ai-panel-web && npm run build
```
