# AI Panel System Analysis

## One-line positioning

**Self-hosted AI API gateway**: aggregate multiple LLM providers behind one OpenAI/Anthropic-compatible gateway, with user accounts, API keys, quota/billing, recharge requests, and delivery for internal teams or customer-facing deployments.

## Problems it solves

| Role | Need |
|------|------|
| Developers / IDE plugin users | Access many models via a single `/v1/*` endpoint (Cursor, Claude Code, VS Code, etc.) |
| Platform operators | Configure upstream provider keys, model routing, and failover |
| Operators / internal IT | Price or allocate API quota; quota-pack SKUs → Delivery fulfillment |

## Core capabilities (current)

- User login (JWT) and console roles
- API key management
- Provider configuration and catalog seed (`backend/internal/data/catalog.go`)
- Chat / messages / embeddings / images / WAND proxy paths
- Usage charging with peak/off-peak and cache token pricing
- Console recharge SKUs (CNY) → external orders / Delivery
- Model marketplace UI (groups, multipliers, health sparklines)

## Request flow

```mermaid
flowchart LR
  Client["Client_IDE_SDK"] --> Gateway["Go_gateway"]
  Gateway --> Auth["Validate_API_Key"]
  Auth --> Dispatch["dispatch_chat_proxy"]
  Dispatch --> Router["ResolveProviderCandidates"]
  Router --> Provider["OpenAI_Anthropic_etc"]
  Dispatch --> Billing["ChargeUsage"]
```

## Module map (Go)

| Path | Responsibility |
|------|----------------|
| `backend/cmd/gateway` | Production entry: API + SPA |
| `backend/cmd/apiserver` | API-only entry (dev / compose) |
| `backend/app/user` | Auth, users |
| `backend/app/key` | API keys |
| `backend/app/model` | Catalog, groups, health |
| `backend/app/channel` | Providers |
| `backend/app/dispatch` | Chat + protocol proxies |
| `backend/app/billing` | Quota / usage |
| `backend/app/delivery` | Order fulfillment |
| `backend/app/recharge` | CNY SKU list + apply orders |
| `ai-panel-web` | React + Ant Design console |

Java Spring modules are **gone** from the tree; history only in git. See [JAVA_REMOVED.md](JAVA_REMOVED.md).

## Tech stack summary

- Backend: Go, Kratos, GORM (SQLite default / MySQL optional)
- Frontend: React + Vite + Zustand + Ant Design + TypeScript
- Public contract: OpenAI-compatible + Anthropic messages + multimodal WAND

## Enterprise model ops (CC Switch–aligned)

- Catalog UI with group filters, provider filters, card pricing ($/¥ · 1M), peak/off-peak + cache prices, protocol tags, and health metrics
- `model_group` CRUD + multipliers → customer price (pricing rules) = upstream cost × multiplier
- First-party protocols only (no third-party “rebao” provider)
- Peak window: Asia/Shanghai weekdays 09–12 & 14–18
- Metrics from `t_request_log`

## Conclusion

AI Panel is a **self-hosted AI API gateway plus operations console**: multi-provider ingress with routing upstream, and a unified API plus key / billing / delivery loop downstream.
