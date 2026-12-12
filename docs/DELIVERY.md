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
| Gateway protocols | **Code + mock-verified; no real upstream run** | chat / messages / responses with true SSE streaming and cross-protocol conversion — see [Gateway streaming & protocol matrix](#gateway-streaming--protocol-matrix). embeddings / images / WAND are buffered pass-through (unchanged) |
| Playwright page E2E | **Done** | Console UI smoke |
| Real upstream LLM call | **Ops-dependent** | Needs Provider keys + balance; **never exercised against a real vendor** (only [MOCK_UPSTREAM.md](MOCK_UPSTREAM.md)) |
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

## Gateway streaming & protocol matrix

Everything in this table was verified **only against the in-repo mock upstream** ([MOCK_UPSTREAM.md](MOCK_UPSTREAM.md)) through the real gateway handlers
(`backend/app/dispatch/service/e2e_*_test.go`, sqlite, `go test -race`). **No real OpenAI / Anthropic / other vendor has been called.**
Wire formats were written from the public API shapes and not diffed against vendor schemas; expect small real-world differences.

| Capability | Status | Verified how |
|---|---|---|
| True SSE streaming on `/v1/chat/completions`, `/v1/messages`, `/v1/responses` (flush per event, `text/event-stream`, `no-cache`, `X-Accel-Buffering: no`) | **Mock-verified** | first chunk arrives before upstream finishes (all 9 client×upstream pairs); also through the production middleware stack (otel/recover/CORS/kratos) |
| Client disconnect cancels the upstream request | **Mock-verified** | mock observes the hang-up |
| No hard total timeout on streams (kratos `Timeout(120s)` removed for LLM paths; upstream client has no `Timeout`; header / idle / non-stream limits instead) | **Mock-verified** (limits) / **not verified** at real-world durations (>2 min streams, reverse-proxy idle timeouts) | `e2e_failover_test.go` `TestTimeouts` |
| Protocol matrix chat / Anthropic / Responses client × chat / Anthropic / Responses upstream, stream + non-stream | **Mock-verified** | text, stop reason, usage, system prompt, 18 combos |
| Tools / tool_choice / tool results / multi-turn | **Mock-verified** | 18 combos, 2 turns each; images are covered by request-conversion unit tests only |
| Usage billing for stream and non-stream (incl. cache tokens), settled once | **Mock-verified** | billing record + balance + request log match upstream-reported usage; idempotent settle |
| Mid-stream cut / client disconnect: consumed tokens still billed, flagged `usage_estimated` / `billed_consumed_tokens` in the request log | **Mock-verified** | estimate is chars/4, not a real tokenizer |
| Failover only before the first byte; on network error, timeout, 408, 429 (skips candidate, never sleeps on `Retry-After`), 5xx, upstream 401/403 (bad upstream key → next candidate) | **Mock-verified** | no retry on 400/404/422; none after first byte |
| Protocol-native error bodies + real HTTP status on the three LLM endpoints (upstream secrets never surfaced) | **Mock-verified** | **behaviour change:** these endpoints no longer answer HTTP 200 with the panel `{code,message}` envelope |

Known gaps / not done:

* Responses-API built-in tools (`web_search`, `file_search`, `previous_response_id`, reasoning items), audio, `n>1`, `response_format`, Anthropic `thinking` blocks and prompt-cache `cache_control` are **not converted** across protocols (dropped); same-protocol pass-through is unaffected.
* Anthropic `message_start.usage.input_tokens` is `0` when the upstream is OpenAI-style (real input tokens are only known at the end and are sent in `message_delta.usage`).
* Billing: if the balance is lower than the final streamed cost, `ChargeUsage` rejects the charge and the tokens are not billed (logged as `billing_failed`); pre-existing behaviour, now more exposed for long streams.
* Provider key pools / key rotation (separate task); one key is resolved per provider.
* `cmd/apiserver` still uses `khttp.Timeout(120s)`, so streams through that entry point are capped at 120 s; `cmd/gateway` (the Docker image) is fixed.
* CORS allow-list (`pkg/middleware`) does not list `x-api-key` / `anthropic-version` (browser-direct use of the Anthropic format).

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
