# Sharing limiter and key-pool state across nodes (Redis)

By default every gateway process keeps its rate-limit counters and its upstream key-pool health
(cooldowns, circuit breaker, per-key RPM window) **in memory**. With several replicas each one then
counts on its own. Setting `AI_PANEL_REDIS_URL` moves that runtime state into Redis so all nodes share it.

Not affected: balances, prepaid holds (`t_balance_hold`), API keys, provider rows — those live in the SQL
database as before. Unset `AI_PANEL_REDIS_URL` = exactly the previous single-node, in-memory behaviour.

Code: `backend/pkg/redisx` (client, env, health), `backend/pkg/ratelimit/redis.go`,
`backend/pkg/keypool/redis_store.go`, `backend/pkg/cluster` (wiring, status).

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `AI_PANEL_REDIS_URL` | unset (= in-memory) | `redis://[:password@]host:port/db`, or `rediss://…` for TLS. An unparsable URL stops start-up; an unreachable server does not. |
| `AI_PANEL_REDIS_PREFIX` | `aipanel:` | Prefix of every key. Use a different one per environment sharing a Redis. |
| `AI_PANEL_REDIS_FAILMODE` | `open` | `open` or `closed`; what the **rate limiter** does while Redis is unreachable (below). |
| `AI_PANEL_REDIS_TIMEOUT` | `300ms` | Go duration; dial/read/write timeout of every Redis command. |

Requirements: Redis **>= 6** (uses Lua scripts, `TIME` inside scripts, `ZADD XX`). Only a single endpoint
(standalone, or primary + replicas / Sentinel through one address) is supported — see limitations.
The tests ran against Redis 7.0.8 only.

## What is shared

**Rate limiter** (`ratelimit.Redis`, same semantics as the in-memory `Memory` limiter):

* RPM and TPM: rolling 60 s window in 1 s buckets, one hash per subject.
* Admission over all subjects of a request (API key + user) is **one Lua script**: it reads every
  subject, denies without writing anything if any one is over its limit, otherwise reserves on all of
  them. Redis runs a script atomically, so concurrent nodes cannot interleave and a denied request never
  leaves a partial reservation.
* TPM: estimate at admission, `Reconcile` replaces it with the real figure in the same 1 s bucket.
* Concurrency slots: a sorted set per subject, one member per in-flight request, scored by its expiry
  time. Each node extends the expiry of its own in-flight requests every `SlotTTL/3` (heartbeat). A node
  that crashes stops heartbeating, and its slots are removed by the next admission after `SlotTTL`
  (default **30 s**). Slots are therefore never held forever, but a crash can occupy them for up to 30 s.
* Window arithmetic uses the Redis server clock, so clock skew between gateway nodes does not matter.
* `Usage()` (shown on the API-keys page) reads the cluster-wide values. `Stats()` in
  `/api/v1/admin/system/stats` are **this node's** counters.

**Key pool** (`keypool.RedisStore`): per key / provider state (cooldown, consecutive failures, recent
outcomes, provider circuit breaker) as one JSON value per scope, updated with `WATCH`/`MULTI` and
retried on conflict; per-key `rate_limit_per_minute` as a sorted-set sliding window checked and
recorded in one Lua script. A cooldown opened by one node is honoured by the others.
Durable mirrors in the SQL database (`cooldown_until`, `status`, usage counters) are unchanged.

## Key names

All under `AI_PANEL_REDIS_PREFIX` (shown with the default):

| Key | Type | Content |
|---|---|---|
| `aipanel:rl:<subject>:w` | hash | fields `r:<unix-sec>` / `t:<unix-sec>` = requests / tokens in that second; expires 120 s after last write |
| `aipanel:rl:<subject>:c` | zset | member = lease id, score = slot expiry (ms) |
| `aipanel:kp:state:<scope>` | string (JSON) | key-pool health state; expires 30 days after last write |
| `aipanel:kp:win:<scope>` | zset | request timestamps (ms) of the per-key RPM window |

`<subject>` is `key:<keyId>` or `user:<userId>`; `<scope>` is `key:<id>`, `provider:<id>` or `legacy:<providerId>`.

## When Redis is unavailable

The first failed command opens a circuit; while it is open no request waits on Redis. One call per
~2 s (and a background ping) probes; on success everything switches back by itself. Transitions are
logged once (`redis_down` / `redis_up`); per-request fallback messages are throttled to one per 30 s.

* **Rate limiter, `open` (default):** requests are decided by a node-local in-memory limiter (the same
  code as the single-node mode), so limits become *per node* during the outage. The gateway keeps serving.
* **Rate limiter, `closed`:** requests that need a limit check get `503` (`rate_limiter_unavailable`,
  protocol-native error body, `Retry-After: 1`). Subjects without any limit are not affected.
* **Key pool:** always falls back to a node-local in-memory store (there is no "closed" mode: the pool
  cannot fail a request just because its health cache is unreachable).
* `Release` / `Reconcile` during an outage are skipped: slots expire by TTL, and a TPM estimate is not
  corrected (counts a bit more, not less).
* State written during an outage stays local and is not merged back. After a Redis *restart without
  persistence* all shared counters start empty, and in-flight slots are not re-created.
* `GET /api/v1/admin/system/stats` → `data.cluster`: `limiterBackend` / `keyPoolBackend`
  (`memory` or `redis`), `mode` (`single-node`, `shared`, `degraded`) and, with Redis configured,
  `redis` (address without credentials, `connected`, `lastError`, `downSince`, `failMode`, …).

## Known limitations

* **No Redis Cluster.** Admission scripts touch several subjects' keys at once (cross-slot).
* Redis becomes a hard dependency of *accuracy*, not of availability: one extra round trip per request
  (admission) plus one for release (and one for reconcile when the token count differs from the estimate);
  the key pool adds a few small reads per upstream pick.
* Key-pool RPM windows use the timestamp of the calling node (not Redis time); keep node clocks NTP-synced.
* A key-pool `Apply` that loses the optimistic-lock race 50 times in a row is applied to node-local state
  only (logged). Not observed in the tests (30 concurrent writers on one scope).
* A heartbeat that cannot reach Redis for longer than `SlotTTL` lets the slots of still-running requests
  expire, so concurrency can be briefly under-counted after a long outage.
* Per-node counters in `rateLimit` stats are not cluster totals; `TrackedSubjects` only counts the local fallback.
* Prepaid holds and balance accounting are not touched by this feature (they are already in the database).
* `SlotTTL` (30 s) and heartbeat are fixed in code (`ratelimit.RedisOptions`), not configurable by env.
* The Redis connection is only checked with real `redis-server` processes started by the tests; managed
  Redis variants, TLS (`rediss://`), AUTH and ACLs are not covered by tests.
