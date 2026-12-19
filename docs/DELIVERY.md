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
| Online payment (balance top-up + SKU) | **Stripe test-mode live (local + hosted); others code-only** | Stripe ✅ CreatePayment against api.stripe.com + signed webhook Settle on localhost and `https://ai.dtok.io` (2026-12-16). Epay/Alipay/WeChat/USDT still ❌ live — need merchant credentials — see [PAYMENTS.md](PAYMENTS.md) |
| Gateway protocols | **Code + mock-verified; live free-upstream capability matrix (local + hosted)** | chat / messages / responses (stream + non-stream), tools, `response_format=json_object` against NIM / Groq / CF (hosted @ `13f433e`) and Ollama (local only) — `scripts/smoke-upstream-capabilities.sh`. embeddings / images / WAND still buffered pass-through |
| Rate limits (RPM / TPM / concurrency) + prepaid balance hold | **Code + mock-verified; Redis optional for multi-replica** | See [Rate limits & prepaid holds](#rate-limits--prepaid-holds) and [LIMITS_AND_BILLING.md](LIMITS_AND_BILLING.md) |
| Channels: key pool, cooldown / circuit breaker, health check, model mapping, upstream keys encrypted | **Code + mock-verified; Redis optional for shared pool state** | See [Channels](#channels-key-pool-health-model-mapping-key-encryption) and [CHANNELS.md](CHANNELS.md) |
| Playwright page E2E | **Done** | Console UI smoke |
| Real upstream LLM call | **Verified (local + hosted ai.dtok.io @ 13f433e)** | **Local** 2026-12-16: NIM / Groq / CF / Ollama; matrix **38 OK**. **Hosted** after deploy `13f433e`: NIM + Groq + CF + Groq OSS seeded; `SMOKE_PANEL_URL=https://ai.dtok.io SMOKE_CAP_MODELS="smoke-chat smoke-groq smoke-cf smoke-groq-oss" AI_PANEL_SMOKE_CAPABILITIES=1 ./scripts/smoke-upstream-capabilities.sh` → **SMOKE_CAPABILITIES_OK** (**25 OK**, 7 soft-SKIP on NIM free-tier 429/503). Catalog OpenAI/Anthropic/Google/DeepSeek/Moonshot key rows still not live-working. Ollama not on hosted. |
| Marketplace auto-delivery | **MVP shipped; hosted webhook live-verified** | `POST /api/v1/webhooks/{platform}` (HMAC) + fulfill. Hosted 2026-12-16: xianyu webhook → `fulfilled:true` + API key issued. No Taobao/Xianyu official API. |
| Subscription plan engine | **Partial (MVP); hosted approve credit live-verified** | Plan catalog + request + approve credits `creditUsd` (hosted: +$5 on approve 2026-12-16). No auto-renew / Stripe subscriptions. |
| VPS one-click install (`deploy/install.sh`) | **Generated + locally smoke-tested; Docker harness available** | `scripts/docker-verify-install.sh` + `make verify-local-docker`. Real remote VPS still operator-run. |
| Offline / intranet install (`install.sh --offline`, `scripts/make-offline-bundle.sh`, own TLS certificate) | **Verified on Docker Desktop (arm64) with real images; not run on an air-gapped Linux server; CI bundle job untested until the first release that contains it** | [DEPLOY.md §5](DEPLOY.md#5-offline--intranet-install). Real run: bundle built from GHCR, local image deleted, install from bundle (`up --pull never`), upgrade 0.6.7 → 0.7.0 with automatic data backup, HTTPS with a supplied certificate. 35 more checks in `deploy/test-install.sh`; e2e asserts the console requests nothing from another host |
| Versioning / update notice / console upgrade | **Updater (health gate + rollback) verified end to end against a real Docker daemon and a local registry; not yet against GHCR / a Linux VPS** | [DEPLOY.md](DEPLOY.md), [UPGRADE.md](UPGRADE.md) |
| Release pipeline (GHCR multi-arch + GitHub Release) | **Workflow written; never executed** | First tag will be the first real run |

---

## Deployment & upgrade status

| Item | Verified locally | Not verified |
|---|---|---|
| `install.sh` logic: arg validation, secret generation, `.env` merge on re-run, compose/Caddyfile generation (domain / no-domain / `--no-watchtower`), `docker compose config`, `--dry-run`, uninstall/purge, helper-CLI syntax + shellcheck | ✅ `deploy/test-install.sh` (70+ checks, fake `docker` shim, no daemon) | ❌ no real Linux VPS run: Docker auto-install, systemd, real image pull, Let's Encrypt issuance, `hostname -I` URL, CentOS/Alpine paths |
| `ai-panel` helper CLI (`backup`/`restore`/`upgrade`/`passwd`…) | ⚠️ control flow exercised against a fake `docker` shim (backup/restore/upgrade pin/passwd) + shellcheck | ❌ never run against real containers (the tar-inside-container backup/restore and volume lookup are untested) |
| Dockerfile (ldflags version, non-root user, entrypoint chown, OCI labels) | ⚠️ reviewed; Go binary built with the same ldflags and run | ❌ `docker build` not run (no Docker daemon available); arm64 (QEMU/CGO sqlite) build untested |
| `GET /api/v1/system/version` + GitHub release check (cache, disable, failure, semver, prerelease) | ✅ Go tests + live run against a fake releases server | ❌ real api.github.com rate limits |
| `POST /api/v1/admin/system/upgrade` → AI Panel updater (auth, 501 unsupported, demo refuse, 409 on concurrent clicks; good upgrade, crash-loop / unhealthy / wrong-version rollback, interrupted updater, Watchtower→updater migration) | ✅ Go tests + live runs on Docker Desktop with a local registry (see [UPGRADE.md](UPGRADE.md#measured-results)) | ❌ GHCR images, a Linux VPS, Docker Engine ≥ 27, private-registry credentials, PostgreSQL schema-forward rollback |
| Console update badge / modal / progress (dark theme) | ✅ browser-checked up to the progress steps | ❌ light theme not eyeballed; real restart + reload not observed |
| First-run admin password (`AI_PANEL_ADMIN_PASSWORD`), `gateway admin-reset-password` | ✅ Go tests (seed, hardened install skips public `employee`, reset) | — |
| `release.yml` / `ci.yml` | ⚠️ YAML parses | ❌ never run on GitHub; GHCR package visibility and first tag are manual steps |

## Gateway streaming & protocol matrix

Everything in this table was verified **against the in-repo mock upstream** ([MOCK_UPSTREAM.md](MOCK_UPSTREAM.md)) through the real gateway handlers
(`backend/app/dispatch/service/e2e_*_test.go`, sqlite, `go test -race`), plus a live **NVIDIA NIM** chat smoke (see overview). Official OpenAI chat is blocked on org credit balance; Anthropic not yet smoked.
Wire formats were written from the public API shapes and not diffed against vendor schemas; expect small real-world differences.

| Capability | Status | Verified how |
|---|---|---|
| True SSE streaming on `/v1/chat/completions`, `/v1/messages`, `/v1/responses` (flush per event, `text/event-stream`, `no-cache`, `X-Accel-Buffering: no`) | **Mock-verified + live free upstream** | mock: first chunk before upstream finishes (9 pairs). Live 2026-12-16: SSE OK for chat/messages/responses via NIM, Groq, CF, Ollama (`smoke-upstream-capabilities.sh`) |
| Client disconnect cancels the upstream request | **Mock-verified** | mock observes the hang-up |
| No hard total timeout on streams (kratos `Timeout(120s)` removed for LLM paths; upstream client has no `Timeout`; header / idle / non-stream limits instead) | **Mock-verified** (limits) / **not verified** at real-world durations (>2 min streams, reverse-proxy idle timeouts) | `e2e_failover_test.go` `TestTimeouts` |
| Protocol matrix chat / Anthropic / Responses client × chat / Anthropic / Responses upstream, stream + non-stream | **Mock-verified** | text, stop reason, usage, system prompt, 18 combos |
| Tools / tool_choice / tool results / multi-turn | **Mock-verified; live tools first-turn OK on NIM/Groq/CF** | mock: 18 combos, 2 turns. Live: `tools_chat` OK on NIM/Groq/CF/gpt-oss; Ollama tinyllama SKIP (no tools). Multi-turn tool follow-up still mock-only |
| Usage billing for stream and non-stream (incl. cache tokens), settled once | **Mock-verified** | billing record + balance + request log match upstream-reported usage; idempotent settle |
| Mid-stream cut / client disconnect: consumed tokens still billed, flagged `usage_estimated` / `billed_consumed_tokens` in the request log | **Mock-verified** | estimate is chars/4, not a real tokenizer |
| Failover only before the first byte; on network error, timeout, 408, 429 (skips candidate, never sleeps on `Retry-After`), 5xx, upstream 401/403 (bad upstream key → next candidate) | **Mock-verified** | no retry on 400/404/422; none after first byte |
| Protocol-native error bodies + real HTTP status on the three LLM endpoints (upstream secrets never surfaced) | **Mock-verified** | **behaviour change:** these endpoints no longer answer HTTP 200 with the panel `{code,message}` envelope |

Known gaps / not done:

* Cross-protocol now carries `response_format`, Anthropic `thinking`/`redacted_thinking` (as native Anthropic blocks or bracketed text elsewhere), and rejects silent `n>1` conversion to non-chat upstreams. Still not converted: Responses built-in tools (`web_search`, `file_search`), `previous_response_id`, audio, prompt-cache `cache_control` (same-protocol pass-through unaffected).
* Anthropic `message_start.usage.input_tokens` is `0` when the upstream is OpenAI-style (real input tokens are only known at the end and are sent in `message_delta.usage`).
* Billing of the three LLM endpoints is now prepaid-hold based (see [Rate limits & prepaid holds](#rate-limits--prepaid-holds)); the old "long stream finishes, then `billing_failed`" case is closed for them. embeddings / completions / images / WAND are still post-paid via `ChargeUsage` and can still fail to bill when the balance runs out.
* Provider key pools / key rotation: shipped, see [Channels](#channels-key-pool-health-model-mapping-key-encryption).
* `cmd/apiserver` still uses `khttp.Timeout(120s)`, so streams through that entry point are capped at 120 s; `cmd/gateway` (the Docker image) is fixed.
* CORS allow-list (`pkg/middleware`) does not list `x-api-key` / `anthropic-version` (browser-direct use of the Anthropic format).

## Channels (key pool, health, model mapping, key encryption)

Verified **only** with Go tests (real handlers + sqlite + the in-repo mock upstream, `go test -race`) and a mocked-API Playwright spec. No real vendor, no MySQL, no multi-instance deployment was involved. Design and env vars: [CHANNELS.md](CHANNELS.md).

| Capability | Status | Verified how |
|---|---|---|
| Key pool selection: priority tiers + weighted random, skips cooling / invalid / disabled / over-RPM / over-daily-quota keys; no pool keys → falls back to `provider.api_key` | **Mock-verified** | weighted distribution, tier order, RPM window, quota cutoff, fallback |
| Per-key cooldown + per-provider circuit breaker (429 + `Retry-After`/backoff, 5xx/timeout escalation, 401/403 → `invalid` after 3, success resets) | **Mock-verified** | mock-429 / mock-500 / mock-401 per credential, injectable clock for recovery |
| Failover: next key of the same provider, then next provider, only before the first byte; 400/404/422 never retried | **Mock-verified** | stream + non-stream |
| Served key recorded per request (`provider_key_id`, id only); usage/tokens counted on the key actually used (stream + non-stream) | **Mock-verified** | request log + key counters |
| Active health check loop (`AI_PANEL_HEALTH_INTERVAL`, opt-in per provider, `GET /models`, off in demo/tests) + manual key test endpoint | **Mock-verified** | probe against mock; the background ticker itself only exercised via `CheckAll`, never observed running for minutes |
| Model mapping (exact + trailing wildcard, provider restriction, group visibility), all 3 protocols, public name echoed incl. stream events, billing on the public model | **Mock-verified** | 3 protocols x stream/non-stream; unmapped unchanged; `/v1/models` filtering |
| Upstream keys encrypted at rest (`enc:v1:`, shared `pkg/secretbox`, startup migration) | **Unit/Go-tested** | round trip, idempotent migration, masked admin API, no secret in any client error; ⚠️ plaintext + WARN when neither `AI_PANEL_SECRET_KEY` nor `JWT_SECRET` is set; no rotation tool |
| Console: key state / cooldown / last error / usage / test / enable, provider health badge, model-mappings table | **Mock-API Playwright-verified** | dark theme screenshot only; light theme **not eyeballed**; not run against the real backend |

Known gaps / not done:

* Pool / rate-limit state is **in-memory by default**; set `AI_PANEL_REDIS_URL` to share via Redis ([CLUSTER_STATE.md](CLUSTER_STATE.md)). Multi-replica smoke: `scripts/verify-redis-cluster.sh`.
* Admin auth was **added** to the previously open provider / key mutation and key-list endpoints (behaviour change).
* Pool rows with `rate_limit_per_minute = 60` (old seed) are now enforced; new keys default to 0 = unlimited.
* Group visibility uses the user role (no user-group entity); `connect/meta` model listing is not mapping-aware.
* Timeouts / connection errors go straight to the next provider; max 3 keys tried per provider.
* No secret-key rotation tool; losing / changing the key makes stored upstream keys unusable.

## Rate limits & prepaid holds

Verified **only** with Go tests (real handlers + sqlite + the in-repo mock upstream, `go test -race`) and a mocked-API Playwright spec. No real vendor, no MySQL, no multi-instance deployment was involved. Semantics and env vars: [LIMITS_AND_BILLING.md](LIMITS_AND_BILLING.md).

| Capability | Status | Verified how |
|---|---|---|
| Per-key RPM / TPM / max-concurrency, per-user aggregate limits, env defaults (`AI_PANEL_DEFAULT_*`, `AI_PANEL_USER_*`), enforced right after API-key auth on `/v1/chat/completions`, `/v1/messages`, `/v1/responses` (and RPM/concurrency on the buffered proxy endpoints) | **Mock-verified** | 429 with `Retry-After` + `x-ratelimit-*`, OpenAI error shape (chat/responses) and Anthropic error shape (messages); upstream never called on 429 |
| Concurrency slot freed on every exit path | **Mock-verified** | parallel streams at the cap, client disconnect mid-stream, handler panic, upstream failure |
| TPM: pre-check with `estimated prompt (bytes/4) + max_tokens`, reconciled with actual usage at settlement | **Mock-verified** | refund after a short answer; in-flight reservation blocks a parallel request |
| Prepaid hold (`t_balance_hold`): worst-case cost reserved before the upstream call, settled to the actual charge in one transaction, 402 `insufficient_quota` when the available balance is short | **Mock-verified** | success (stream + non-stream, 3 protocols), failover (hold survives, settled once), all-fail (released), client abort (consumed tokens settled), overage capped at the balance and ledgered, idempotent settle/release |
| N parallel requests cannot overdraw a balance | **Mock-verified** (sqlite) | 12 parallel streams vs. a balance for exactly 3 holds; billing-level race tests incl. a multi-connection file DB |
| Orphaned holds freed by a janitor (default 10 min) | **Unit-tested** | never observed after a real crash/restart |
| Counters on `GET /api/v1/admin/system/stats` | **Done** | in-memory, reset on restart |
| Console: per-key limits (create + edit), live usage, "available (held)" balance | **Mock-API Playwright-verified** | dark + light; not run against the real backend |

Known limits (be honest with operators):

* Without Redis the limiter is **in-memory and per process** (N replicas ≈ N× limit). With `AI_PANEL_REDIS_URL`, RPM/TPM/concurrency and keypool state are shared ([CLUSTER_STATE.md](CLUSTER_STATE.md)). Counters still reset if Redis is flushed.
* Holds live in the database, so they *are* shared across replicas. Concurrency-safety of the hold transaction relies on the account row lock (`SELECT … FOR UPDATE` on MySQL/Postgres) and on a per-user in-process mutex plus busy-retry on SQLite. **MySQL holds verified** via `AI_PANEL_TEST_MYSQL_DSN` / `scripts/verify-mysql-holds.sh`.
* A hold is sized from a **byte-length token estimate** (bytes/3 prompt) and `max_tokens` (default 4096 when omitted, clamped to the model's max output). A request that really produces more than it held is charged only up to the available balance; the uncollected part is recorded as an `overage` ledger entry — the user's balance never goes negative, but the operator absorbs that loss.
* Users with a small balance cannot call a model with a large `max_tokens` (the hold would not fit) until they lower `max_tokens` or top up.
* The janitor spares holds of requests still running in the *same* process; a request that outlives the janitor age on another replica gets its hold expired early and is then settled against whatever balance is left.
* No ledger / usage-log row is written for rate-limited or 402-rejected requests (by design); they are visible only in structured log lines (`rate_limited`, `billing_hold_rejected`, `billing_overage`, `billing_hold_expired`) and in the in-memory counters.
* API-key `expiresAt` is persisted on create/update/regenerate and rejected when expired at the gateway; `allowedModels` is enforced on LLM paths, buffered proxy paths, `/v1/models` listing, and key validate.

## Online payment status (per provider)

| Provider | Unit-tested (no network) | Live-verified |
|---|---|---|
| Stripe Checkout + webhook | ✅ HMAC signature/tolerance, event parsing, form encoding, idempotent credit, amount tamper | ✅ test-mode CreatePayment against api.stripe.com + signed webhook Settle on 2026-12-15 (`scripts/smoke-payment-stripe.sh`); Dashboard card UI optional |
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

1. [x] Change admin password *(rotated in 0.2.2 hotfix; still using that value — rotate again into a password manager)*  
2. [x] Providers → add ≥1 upstream API key *(hosted: NIM + Groq + Cloudflare Workers AI live-verified 2026-12-16; catalog OpenAI/Anthropic/… rows present but not live-working)*  
3. [x] Model Pool budget OK; Users & Quota → allocate balance *(pool topped up; admin allocated for smoke)*  
4. [ ] Set billing rate per user if custom pricing is needed  
5. [x] Create API Key → download Claude / Cursor config *(smoke keys issued; console download not re-checked)*  
6. [x] Smoke real `POST /v1/chat/completions` and/or `/v1/messages` *(hosted matrix SMOKE_CAPABILITIES_OK on NIM+Groq+CF+OSS)*  
7. [x] Confirm `AI_PANEL_DEMO_CHAT` unset in production *(version endpoint has no demo mode; production responses)*  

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
