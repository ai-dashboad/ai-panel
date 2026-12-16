# Rate limits and prepaid holds

How the gateway protects itself and the balance. Code: `backend/pkg/ratelimit`, `backend/app/billing/service/hold.go`,
`backend/app/dispatch/service/limits.go`. Honest status: [DELIVERY.md](DELIVERY.md#rate-limits--prepaid-holds).

## 1. Rate limiting

Enforced **right after API-key authentication**, before the balance check, the model lookup and any upstream work, on:

* `POST /v1/chat/completions` (+ `/api/v1/…`) — OpenAI error shape
* `POST /v1/responses` — OpenAI error shape
* `POST /v1/messages` — Anthropic error shape
* the buffered proxy endpoints (`/v1/completions`, `/v1/embeddings`, `/v1/images/generations`, `/v1/messages/count_tokens`, `/v1/wand/*`): RPM / concurrency / user limits only (OpenAI error shape; no prepaid hold there)

Every request is checked against two **subjects** at once, all-or-nothing:

| Subject | Limits | Where it is set |
|---|---|---|
| the API key (`key:<id>`) | RPM, TPM, max concurrent | per-key override (API Keys page → edit) or the env default below |
| the user (`user:<id>`) — all of a user's keys together | RPM, TPM, max concurrent | env only (`AI_PANEL_USER_*`) |

`0` (or a negative value) means **unlimited**; an unset variable means the built-in default.

| Variable | Default | Meaning |
|---|---|---|
| `AI_PANEL_DEFAULT_RPM` | `600` | requests per rolling minute, per key without an override |
| `AI_PANEL_DEFAULT_TPM` | `0` (unlimited) | tokens per rolling minute, per key without an override |
| `AI_PANEL_DEFAULT_CONCURRENCY` | `32` | simultaneous in-flight requests, per key without an override |
| `AI_PANEL_USER_RPM` | `1200` | per user, all keys together |
| `AI_PANEL_USER_TPM` | `0` (unlimited) | per user |
| `AI_PANEL_USER_CONCURRENCY` | `128` | per user |
| `AI_PANEL_DEFAULT_MAX_TOKENS` | `4096` | output size assumed for TPM and for the hold when the client sends no `max_tokens` |

The defaults are meant to be invisible to normal use (a coding agent rarely exceeds 600 requests/min or 32 parallel streams on one key) while stopping a
runaway loop. TPM is unlimited by default because spend is already bounded by the prepaid hold. Set a variable to `0` to switch a dimension off.

A per-key override (create/edit form, `PUT /api/v1/keys/{id}`: `rateLimitPerMinute`, `tokenLimitPerMinute`, `maxConcurrency`) wins when `> 0`;
`null`/`0`/omitted falls back to the default. **`PUT` replaces all three overrides** (an omitted field clears it). Overrides cannot exceed the user-level limit,
which always applies on top. Negative values or values above 100,000,000 are rejected.

### Semantics

* **Window:** rolling 60 s, kept in 1-second buckets (exact to the second, constant memory per subject).
* **RPM:** each admitted request counts 1. Denied requests count nothing.
* **TPM:** at admission the request reserves `bytes(body)/4 + max_tokens` (or `AI_PANEL_DEFAULT_MAX_TOKENS`). At settlement the reservation is replaced by the real
  `prompt + completion` tokens; if the request never produced usage (failure, abort before the first byte) the reservation is refunded. A request that on its own needs more than the whole
  TPM can never pass and gets a 429 that says so (lower `max_tokens`).
* **Concurrency:** one slot per request, held for the whole life of the handler — including the full duration of a stream. Released by `defer` on every exit path:
  normal end, upstream failure, client disconnect, panic.
* **Retry-After / headers on 429:** `Retry-After` (seconds until enough of the window has expired, at least 1; 1 s for the concurrency cap) and
  `x-ratelimit-limit|remaining|reset-requests`, `x-ratelimit-limit|remaining|reset-tokens`, `x-ratelimit-limit|remaining-concurrent`
  (tightest subject per dimension; unlimited dimensions are omitted). `/v1/messages` additionally gets `anthropic-ratelimit-requests-*` / `-tokens-*`.
  The same `x-ratelimit-*` headers are sent on successful responses.
* **Bodies:** OpenAI shape `{"error":{"message","type":"rate_limit_error","param":null,"code":"rate_limit_exceeded"}}`; Anthropic shape
  `{"type":"error","error":{"type":"rate_limit_error","message":…}}`.
* Key list API (`GET /api/v1/keys`, `GET /api/v1/keys/{id}`) gets additive fields: `tokenLimitPerMinute`, `maxConcurrency`, `effectiveLimits{rpm,tpm,maxConcurrency,*IsDefault}` and
  live `usage{rpmUsed,tpmUsed,inFlight}`.

### Memory and eviction

At most 100,000 limited subjects are tracked. Idle subjects whose window has fully expired are swept every 30 s; above the cap the least recently used **idle** subject is dropped
(never one with an in-flight request). A dropped subject forgets its rolling usage — fail-open for that subject. Subjects with all-zero limits are never tracked.

### Known limits

* **In-memory, single process by default.** With several gateway replicas every replica counts on its own (effective limit ≈ replicas × configured), and counters reset on restart.
  Set `AI_PANEL_REDIS_URL` to share RPM / TPM / concurrency (and the key-pool health state) through Redis; see [CLUSTER_STATE.md](CLUSTER_STATE.md) for the failure behaviour and limitations.
* TPM uses a bytes/4 estimate, not a tokenizer; CJK text is under-estimated at admission (corrected at settlement).

## 2. Prepaid hold ("预扣再结算")

For `chat/completions`, `messages`, `responses` (stream and non-stream), **before any upstream call**:

1. **Estimate the worst case** — prompt tokens (`bytes/3`, deliberately conservative) × the dearest of input / cache-read / cache-write price + `max_tokens` × output price,
   at the dearer of peak and off-peak, then `× group multiplier × user billing rate` — the same factors `ChargeUsage` applies. `max_tokens` = the request's value, else
   `AI_PANEL_DEFAULT_MAX_TOKENS`, then fitted the same way the gateway rewrites the upstream body: catalog
   `MaxOutputTokens`, upstream ceilings (DB `t_upstream_model_cap` then embed) for the mapped model, remaining
   context vs prompt estimate, and a Groq hard fallback of 16384. See [GATEWAY_CAPS.md](GATEWAY_CAPS.md).
2. **Hold it** in table `t_balance_hold` (unique `request_id`; statuses `open`, `settled`, `released`, `expired`). In one transaction under the account row lock:
   `available = balance − SUM(open holds)`; if `available < hold` the request is rejected with **HTTP 402**, `insufficient_quota`
   (OpenAI shape) / `billing_error` (Anthropic shape), and the upstream is never called.
3. **Settle** after the call, in one transaction: close the hold and deduct the actual charge `cost × group × rate`, write the `t_billing_record`, update the pool.
   If the actual charge is larger than what the balance can pay (balance minus *other* requests' holds), only that amount is charged; the rest is the **overage**: stored on the hold row,
   written as a `QuotaLedger` entry of kind `overage`, noted as `billing_overage` in the request log and logged at WARN. The balance never goes negative.
4. **Release** (no charge) when the request ends without usage: all candidates failed, abort before the first byte, handler panic. Failover between candidates keeps the **same** hold.
5. A client abort **mid-stream** settles the tokens consumed so far (estimated, flagged `billed_consumed_tokens`).

All three operations are idempotent per request id: a second settle or release is a no-op and can never double-charge or double-free.
`ChargeUsage` (post-paid, rejects when the balance is short) is unchanged and still used by the delivery flow, the buffered proxy endpoints and tests.

`GET /api/v1/billing/me` and `/billing/balance` return the additive fields `held` and `availableBalance`; the console shows "Available $x (held $y)".

### Janitor

A background loop expires `open` holds older than `AI_PANEL_HOLD_MAX_AGE` (default `10m`) every `AI_PANEL_HOLD_JANITOR_INTERVAL` (default `1m`). Both accept Go durations (`90s`, `15m`) or bare seconds.
Holds of requests still running in the same process are never expired, so a 30-minute stream is safe on a single instance. An expired hold can still be settled later (it is treated as if the funds were not reserved).

### Known limits

* The estimate is not a tokenizer. A request that truly produces more than it held is only charged up to the available balance — the operator absorbs the overage (it is ledgered and counted, not hidden).
* A user with a small balance cannot send a large `max_tokens`; the 402 message states needed vs. available vs. held amounts.
* Hold correctness under concurrent writers relies on the account row lock (MySQL, `SELECT … FOR UPDATE`) and, in-process, on a per-user mutex plus busy-retry (SQLite). The MySQL path is **not tested here**.
* Multi-replica: another replica's long request can have its hold expired by this replica's janitor after the max age; it is then settled against the remaining balance (see above).

## 3. Observability

`GET /api/v1/admin/system/stats` (admin only) returns in-memory counters (reset on restart):

* `rateLimit`: `admitted`, `deniedRpm`, `deniedTpm`, `deniedConcurrency`, `evicted`, `trackedSubjects`, `inFlight`, `reconcileTokensAdjusted`
* `holds`: `placed`, `rejectedInsufficientFunds`, `settled`, `released`, `expiredByJanitor`, `settledAboveHold`, `overageEvents`, `overageAmount`, `openInProcess`
* `config`: effective defaults, `defaultMaxTokens`, `holdMaxAge`

Structured log lines (`log/slog`, key=value): `rate_limited`, `billing_hold_rejected`, `billing_overage`, `billing_hold_expired`, `billing_hold_failed`, `billing_hold_release_failed`.
Rate-limited and 402-rejected requests intentionally do not create ledger / usage-log rows.

## 4. Tests

```bash
cd backend
go test -race ./pkg/ratelimit ./app/billing/... ./app/key/... ./app/dispatch/...
cd ../ai-panel-web && npx playwright test e2e/key-limits.spec.ts
```

Dispatch tests (`limits_e2e_test.go`) drive the real handlers against `pkg/mockupstream`; no real vendor is ever called.
