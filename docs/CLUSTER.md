# Cluster: controller + gateway nodes (design)

Status: **design** (0.6.0). 0.5.0 delivers the prerequisites: PostgreSQL, versioned migrations and
Redis-shared limiter / key-pool state (see [CLUSTER_STATE.md](CLUSTER_STATE.md), [DATABASE.md](DATABASE.md)).
Nothing in this file is implemented or tested until the CHANGELOG says so.

Modelled on 3x-ui: one **controller** panel manages many **nodes**; every node is the same binary
(`AI_PANEL_ROLE=node`) and is registered, monitored, configured and upgraded from the controller.

## Roles

| Role | Runs | Owns |
|---|---|---|
| `standalone` (default) | console + gateway + DB | everything (today's behaviour) |
| `controller` | console + gateway + DB (+ optional Redis) | users, balances, keys, providers, upstream keys, billing, node registry |
| `node` | gateway data plane only (`/v1/*`, `/api/v1/chat/...`) | nothing durable; a cached config snapshot |

A controller is also a working gateway, so a one-box install is simply a controller with zero nodes.
Nodes exist to (a) put the data plane near users or upstreams (HK/US/EU), (b) add capacity, (c) keep the
controller's origin address private.

## Trust and enrolment

1. Admin clicks **Nodes → Add node**. The controller creates `t_node` (name, region, labels) and a one-time
   **enrolment token** (random 256 bit, stored hashed, expires in 1 h) and shows a one-line install command.
2. The node's installer runs `install.sh --role node --controller https://ai.example.com --token <enrol>`.
3. The node calls `POST /node/v1/enroll` with the token and receives a long-lived **node token** (stored hashed on
   the controller, encrypted with `secretbox` on the node) plus the controller's config version.
4. All later calls: `Authorization: Bearer <node token>` over HTTPS. Optional mTLS is a later hardening.
5. Admin can revoke a node: its token stops working immediately; the node keeps serving only until its snapshot
   TTL expires (default 10 min) and then answers 503.

Node tokens never grant console/admin access; `/node/v1/*` is a separate route group with its own auth
(and is covered by the `routeaudit` test).

## Config snapshot (controller -> node)

`GET /node/v1/config?since=<version>` returns `304` or a snapshot (ETag = monotonically increasing config version):
providers, **upstream keys re-encrypted for the node** (sealed with a per-node key derived from the node token,
never the controller's `AI_PANEL_SECRET_KEY`), models, groups, model mappings, API-key records (hash, status,
expiry, limits, allowed models), user role + billing rate for key owners. Nodes poll every 5 s (long-poll later) and
apply atomically; a bad snapshot is rejected and the previous one kept.

Key-pool and limiter state is **not** in the snapshot: nodes share it through Redis when `AI_PANEL_REDIS_URL` is
set (same Redis as the controller, or a regional one with per-region semantics documented in CLUSTER_STATE.md).

## Money path (the hard part)

Balance is authoritative on the controller. Two strategies were considered:

| | A. per-request hold RPC | B. quota lease |
|---|---|---|
| Accuracy | exact (same row-locked hold as today) | approximate (lease can be overspent briefly) |
| Latency | +1 RTT to controller per request | none per request |
| Controller down | node cannot admit new paid requests | node keeps serving until lease is used up |

**Decision: A by default** (prepaid billing cannot tolerate oversell or reconciliation drift), B is a later opt-in
(`AI_PANEL_NODE_LEASE=1`) once real traffic shows the RTT matters.

Strategy A: `POST /node/v1/hold` -> `{holdId, ok|insufficient}`; after the upstream call
`POST /node/v1/settle {holdId, usage}`; `POST /node/v1/release {holdId}` on failure. All three are idempotent by
`requestId` (the controller already implements this in `billing/hold.go`). Settlement retries with backoff and a
local spool (disk) so a controller blip never loses usage; the hold janitor frees holds whose node died.
Request logs and usage rows are written by the controller from `settle`.

Controller unreachable: new requests fail closed with a protocol-native 503 + `Retry-After`
(`AI_PANEL_NODE_FAILMODE=closed|serve-free` — `serve-free` exists only for non-billed deployments and is off by default).

## Health, fleet view and routing hints

- Node heartbeat every 10 s: version, commit, uptime, in-flight, RPM, error rate, config version, clock skew, Redis
  state. Missed 3 beats = `offline`.
- Console **Nodes** page: status, region, version, load, config version, last error; actions: edit, disable, revoke,
  **upgrade**, restart, copy install command.
- Clients reach nodes via normal DNS / GeoDNS / a load balancer in front; the controller can publish a per-node
  "public base URL" and the **Connect** page offers a region picker. No custom client routing protocol.

## Upgrades (fleet)

See [UPGRADE.md](UPGRADE.md). Controller -> node `POST /node/v1/upgrade {version}` is answered by the node's local
updater; rolling strategy upgrades one node at a time and waits for the heartbeat to report the new version and a
passing health check before continuing; a failure halts the roll-out and (binary installs) restores the previous binary.
Version skew policy: a node may be at most **one minor version behind** the controller; the config snapshot carries
`minNodeVersion` and older nodes refuse to apply it and report `needs-upgrade`.

## Non-goals (0.6.0)

Multi-controller HA, Redis Cluster, cross-region active-active billing, node-to-node traffic, quota leases.

## Test plan

- Controller + 2 nodes as real processes on one machine against a real PostgreSQL + Redis, mock upstream.
- Enrol / revoke / token theft (wrong token, expired enrolment token, replay).
- Hold/settle idempotency under node crash between upstream call and settle; spool replay.
- Controller down: nodes fail closed, recover without double charging.
- Snapshot rejection, `minNodeVersion` skew, clock skew.
- Rolling upgrade across 3 nodes with an injected failure on the second.
