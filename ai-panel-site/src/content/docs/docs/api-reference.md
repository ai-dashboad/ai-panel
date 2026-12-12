---
title: API reference (summary)
description: Gateway endpoints, console API groups, authentication and the response envelope.
---

This is a map, not an exhaustive OpenAPI spec. The source of truth is the route registration in `backend/app/*/service`.

## Two kinds of credentials

| Surface | Credential | Used by |
| --- | --- | --- |
| Gateway `/v1/*` | **Panel API key** `sk-…` in `Authorization: Bearer` | Claude Code, Cursor, SDKs, your apps |
| Console API `/api/v1/*` | **JWT** from `POST /api/v1/auth/login`, sent as `Authorization: Bearer <jwt>` | The web console and admin scripts |

## Response envelope

Console API responses (and gateway errors) use:

```json
{ "code": 200, "message": "Success", "data": {}, "timestamp": 0, "requestId": "" }
```

`code: 200` is success. Some console endpoints report failures with HTTP `200` and a non-200 `code`, so always check `code`. Gateway success responses on `/v1/*` return the provider-style body as-is.

## Gateway (Panel key)

| Method & path | Purpose |
| --- | --- |
| `POST /v1/chat/completions` | OpenAI chat completions (streaming supported) |
| `POST /v1/responses` | OpenAI Responses API |
| `POST /v1/completions` | Legacy completions |
| `POST /v1/messages` | Anthropic Messages |
| `POST /v1/messages/count_tokens` | Anthropic token counting |
| `POST /v1/embeddings` | Embeddings |
| `POST /v1/images/generations` | Image generation |
| `POST /v1/wand/{path…}` | Image / video models that use the WAND protocol |
| `GET /v1/models` | Enabled models |
| `GET /healthz` | Liveness (`ok`) |

The same handlers are also mounted under `/api/v1/…` (for example `/api/v1/chat/completions`).

## Console API groups

| Prefix | What |
| --- | --- |
| `/api/v1/auth/*` | `login`, `logout`, `register` |
| `/api/v1/users/me`, `/api/v1/users/me/password` | Profile and password |
| `/api/v1/keys` | List, create, update, regenerate, delete Panel keys |
| `/api/v1/models`, `/api/v1/model-groups` | Catalog and groups (price multipliers) |
| `/api/v1/providers`, `/api/v1/providers/keys` | Providers, key pools, presets, discover-models, health |
| `/api/v1/routing/mode` | Get / set routing mode |
| `/api/v1/billing/*` | Balance, records, usage summary |
| `/api/v1/recharge/*` | Top-up SKUs and orders |
| `/api/v1/payment/*` | Online payment orders and provider webhooks (when adapters are configured) |
| `/api/v1/mcp`, `/skills`, `/prompts`, `/sessions` | MCP, skills, prompts, sessions |
| `/api/v1/admin/users` | List / create users; `PUT …/{id}/role`, `…/status`, `…/billing-rate` |
| `/api/v1/admin/pool`, `/admin/quota/*` | Model pool, top-up, allocate, ledger |
| `/api/v1/admin/alerts` | Alert config, events, check now |
| `/api/v1/admin/platforms`, `/admin/skus`, `/admin/orders` | Delivery workflow |
| `/api/v1/system/version` | Running version and update info |

## Business codes

`200` success · `400` parameter error · `401` unauthorized · `403` forbidden · `404` not found · `409` conflict · `500` internal · `503` unavailable · `4001` model not found · `4002` model unavailable · `4101` key limit reached · `4102` key invalid · `4201` insufficient quota.

## Example: log in and list keys

```bash
TOKEN=$(curl -s https://YOUR_HOST/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"usernameOrEmail":"admin","password":"YOUR_PASSWORD"}' | jq -r .data.token)

curl -s https://YOUR_HOST/api/v1/keys -H "Authorization: Bearer $TOKEN"
```

:::note
Field names in console API payloads can evolve between versions. Prefer the console UI for routine work and pin your version when you script against `/api/v1/*`.
:::
