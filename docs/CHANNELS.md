# Channels: key pool, cooldown, health checks, model mapping, key encryption

Scope: how the gateway (`backend/`) chooses an upstream **provider key**, what happens when a key or
provider misbehaves, how public model names are rewritten, and how upstream keys are stored.
Honest status lives in [DELIVERY.md](DELIVERY.md#channels-key-pool-health-model-mapping-key-encryption).
Everything below was verified **only against the in-repo mock upstream** ([MOCK_UPSTREAM.md](MOCK_UPSTREAM.md)); no real vendor was called.

## 1. Key pool

A provider (`t_provider`) owns zero or more pool keys (`t_provider_api_key`).

**Selection** (`backend/pkg/keypool`, `Pool.Pick`):

1. Drop keys that are disabled, `invalid`, cooling down, over their RPM, or over their daily token quota, and keys this request already tried.
2. Take the lowest `priority` number among the rest (priority tier; lower = earlier).
3. Inside that tier pick randomly, proportional to `weight` (`weight = 0` keys are only used if no weighted key is left in the tier).
4. A provider with **no pool keys** falls back to `t_provider.api_key` (legacy single key); that path has no pool state.

Per-key limits (admin sets them on the key): `rate_limit_per_minute` (requests, in-memory sliding window; **0 = unlimited**) and `daily_quota` (tokens per day; **0 = unlimited**; day = server local date). Usage is added after the request (stream and non-stream) to the key that **actually served** it.

State is in memory behind the `keypool.Store` interface (`MemStore`). A copy of the interesting fields (`status`, `cooldown_until`, `consecutive_failures`, `last_error_class`, `last_error_at`, `last_checked_at`, `used_quota_today`) is mirrored into the DB so the console and a restart see them. Single process only; a Redis store is an interface seam, **not implemented**.

## 2. Cooldowns and circuit breaker

Per **key** (`pkg/keypool/policy.go`, all defaults):

| Upstream result | Key effect |
|---|---|
| 429 | cooldown = `Retry-After` (capped 1 h), else 30 s doubling per consecutive failure (cap 10 min) |
| 5xx | 5 s doubling (cap 5 min) |
| timeout (incl. 408/504) | 10 s doubling (cap 5 min) |
| connection error | 5 s doubling (cap 5 min) |
| 401 / 403 | 60 s doubling (cap 1 h); after **3 consecutive** auth failures the key becomes `invalid` (never picked again until an admin resets it) |
| success | clears cooldown + failure counters |
| 400 / 404 / 422 | no key effect, **never retried** (client error) |

Per **provider**: 5 consecutive provider-wide failures (5xx/timeout/network on any key) open a circuit for 10 s doubling up to 2 min; while open the provider is skipped. A success closes it. Auth and 429 failures are key problems and do not trip the provider circuit.

**Failover order inside one request**, only **before the first response byte** is written:
next key of the same provider (up to 3 keys per provider per request) → next provider candidate from `routing.ResolveProviderCandidates`. Timeouts and connection errors skip straight to the next provider (no same-provider key retry). After the first byte there is never a retry.

The request log records which key served the call: `t_request_log.provider_key_id` (id only, never the secret) and `upstream_model` (set only when a mapping rewrote the model).

Client-visible errors never contain an upstream key: they are protocol-native, generic text, with status 502/503.

## 3. Active health check

* `AI_PANEL_HEALTH_INTERVAL` — Go duration (`90s`) or plain seconds; default **60s**; `0` / `off` disables. The loop is not started in demo mode and not in tests.
* **Opt-in per provider**: `healthProbe` (stored as `{"healthProbe":true}` in `t_provider.config_json`; toggle in the provider edit dialog; accepted by `POST/PUT /api/v1/providers`).
* Probe = `GET <base>/models` with the key (Anthropic-style headers for Anthropic providers): cheapest call, not billed. 404/405 = *inconclusive* (vendor has no model list) and changes nothing.
* Effects: key `ok`/`failed` via the same cooldown rules, `Provider.HealthStatus` (`unknown|up|down`), `health_checked_at`, `health_error` (error class only).
* Manual: `POST /api/v1/admin/providers/{id}/keys/{keyId}/test` → `{ok, inconclusive, httpStatus, errorClass, latencyMs, key}`; the pool is updated with the result.
* A successful probe does **not** resurrect a key that was marked `invalid`; use *Reset* (below).

## 4. Admin API

All admin-only (`Authorization: Bearer <admin JWT>`), response envelope `{code,message,data}`.

| Endpoint | Purpose |
|---|---|
| `GET /api/v1/providers/keys[?providerId=]` | keys with pool state: `status` (`active|invalid`), `state` (`ready|cooldown|invalid|quota_exhausted|rate_limited|disabled`), `cooldownUntil`, `lastErrorClass`, `successRate`, `recentSamples`, `rpmUsed`, `consecutiveFailures`, `usedQuotaToday`, … (key is masked: `keyPrefix` only) |
| `POST /api/v1/providers/keys` | create `{providerId,keyName,apiKey,weight,priority,rateLimitPerMinute,dailyQuota,enabled}` |
| `PUT /api/v1/providers/keys/{id}` | partial update (`apiKey` re-encrypts; `status:"active"` revives) |
| `POST /api/v1/providers/keys/{id}/reset` | clear `invalid`/cooldown/counters |
| `DELETE /api/v1/providers/keys/{id}` | delete |
| `POST /api/v1/admin/providers/{id}/keys/{keyId}/test` | probe one key |
| `GET/POST /api/v1/admin/model-mappings`, `PUT/DELETE …/{id}` | model mappings |
| `GET /api/v1/providers` | now also `healthStatus`, `healthCheckedAt`, `healthError`, `healthProbe`, `circuitOpenUntil` |

Behaviour change: the provider/key **mutation and key-list endpoints now require admin** (they were previously unauthenticated).

## 5. Model mapping / aliases

Table `t_model_mapping`: `public_model` → `upstream_model`, optional `provider_code`, optional `group_codes` (comma list), `enabled`, `description`.

* `public_model` is exact, or ends in a single `*` (`claude-*`). An `upstream_model` ending in `*` re-appends the matched suffix: `claude-* → anthropic/claude-*` maps `claude-sonnet-4` to `anthropic/claude-sonnet-4`.
* Precedence when several rules match: exact > wildcard; provider-specific > generic; longer wildcard prefix > shorter; then lowest id. A provider-restricted rule only applies when that provider serves the request, so the same public name can map differently per provider.
* `group_codes`: the rule (and the model in `/v1/models`) is visible only to those groups. There is no user-group entity in the tree, so **group = user role** (`admin` / `employee`) for now (`modelmap.UserGroups` is the hook).
* The `model` field is rewritten for **all three protocols** (chat, Anthropic messages, Responses). The client always receives the **public** name, including every stream event.
* Billing, limits and the model catalogue keep using the public model: a public model still needs its `t_model` pricing row. Unmapped models are sent unchanged.
* Validation: names must be non-empty, ≤128 chars, no whitespace/control characters, at most one `*` and only at the end; duplicate `(public, provider)` → 409.
* Applied to `GET /v1/models` (hidden-by-group models are omitted). `connect/meta` is **not** changed.

## 6. Upstream keys encrypted at rest

`pkg/secretbox` (extracted from the payment code, which now uses it unchanged): `enc:v1:` + base64(AES-256-GCM), key derived with HKDF-SHA256 from `AI_PANEL_SECRET_KEY`, falling back to `JWT_SECRET`, with a per-consumer domain-separated `info` (payment secrets and upstream keys do not share a derived key; existing payment ciphertext still decrypts).

* Applies to `t_provider_api_key.key_cipher` and `t_provider.api_key`; encrypted on write, decrypted only when building an upstream request; admin APIs only ever return a masked prefix.
* Startup migration encrypts existing plaintext rows once and is idempotent (rows already `enc:v1:` are untouched).
* No key set → rows stay **plaintext** and the process logs a WARN at startup.
* No key rotation tool. Changing `AI_PANEL_SECRET_KEY`/`JWT_SECRET` makes existing ciphertext undecryptable (the key is then treated as unusable, never sent upstream as ciphertext) — re-enter the keys.

## 7. Env vars

| Var | Default | Meaning |
|---|---|---|
| `AI_PANEL_HEALTH_INTERVAL` | `60s` | health loop period; `0`/`off` disables |
| `AI_PANEL_SECRET_KEY` | – | secret-at-rest key (preferred) |
| `JWT_SECRET` | – | fallback secret-at-rest key |

## 8. Known limits

* Pool state (RPM window, cooldown, circuit) is per process and in memory; the DB mirror is informational for the console, and the daily quota counter is reloaded from it on restart. Multi-instance deployments would each keep their own window.
* Existing pool rows seeded with `rate_limit_per_minute = 60` are now actually enforced (before, nothing read the column). New keys default to 0 = unlimited.
* Timeouts / connection errors do not retry another key of the same provider.
* At most 3 keys per provider are tried per request.
* Streaming requests count tokens on completion (or the char/4 estimate on cut streams), so a key can overshoot its daily quota by one request.
