# AI Panel System Analysis

## One-line positioning

**AI Model Distribution Platform** (root POM description): aggregate multiple LLM providers behind one OpenAI-compatible gateway, with user accounts, API keys, quota/billing, and e-commerce auto-delivery for self-use or resale.

The roadmap states this more directly: *AI API Aggregation & Resale Platform*.

## Problems it solves

| Role | Need |
|------|------|
| Developers / IDE plugin users | Access many models via a single `/v1/chat/completions` endpoint (Cursor, Claude Code, VS Code, etc.) |
| Platform operators | Configure upstream provider key pools, model routing, and fallbacks |
| Resellers | Sell API quota externally; auto-fulfill orders from Taobao, Xianyu, and similar platforms |

## Core capabilities (current)

Delivered in v0.1 (see [ROADMAP.md](ROADMAP.md)):

- User registration and login (JWT)
- User-facing API key management
- Provider configuration and key pools
- Model routing with fallback and circuit breaking (Resilience4j)
- Usage statistics dashboard
- OpenAI-compatible chat completions (sync and SSE streaming)

Planned: recharge/payments, real-time per-token billing, subscription plans, deeper third-party auto-delivery.

## Request flow

```mermaid
flowchart LR
  Client["Client_IDE_SDK"] --> Gateway["Gateway"]
  Gateway --> Auth["Validate_API_Key"]
  Auth --> Limit["Rate_Limit_Redis"]
  Limit --> Dispatch["Dispatch_or_Channel"]
  Dispatch --> Router["ModelRouter"]
  Router --> Provider["OpenAI_Anthropic_etc"]
  Dispatch --> Billing["Billing_Quota_Log"]
```

Typical path:

1. Client calls an OpenAI-style API with an API key — e.g. `OpenAICompatibleController` at `/v1/chat/completions` (`ai-panel-channel`), or `ChatController` at `/api/v1/chat/completions` (`ai-panel-dispatch`).
2. Gateway validates the key, applies rate limits, and injects `X-User-Id` / `X-Api-Key-Id`.
3. Dispatch/Channel checks quota, routes the model, applies circuit breakers and fallbacks.
4. Upstream provider is called; usage is logged and fed into billing/analytics.

## Microservice responsibilities

| Module | Responsibility |
|--------|----------------|
| `ai-panel-eureka` | Service discovery |
| `ai-panel-gateway` | Unified entry, auth, rate limiting |
| `ai-panel-user` | Accounts, platform config, SKUs / external orders / webhooks (delivery) |
| `ai-panel-key` | API key lifecycle |
| `ai-panel-dispatch` | Core routing: `ModelRouterService`, OpenAI/Anthropic clients, request logs and quota |
| `ai-panel-model` | Model metadata |
| `ai-panel-billing` | Usage and billing |
| `ai-panel-channel` | Channel/provider config + OpenAI-compatible public API |
| `ai-panel-analytics` | Statistics and analytics |
| `ai-panel-common` | Shared DTOs, exceptions, `R<T>` response wrapper |
| `ai-panel-ui` | Vue 3 admin console |

Each service generally follows an API / Core / Data / Web four-layer layout.

**Note:** Provider clients currently implemented in code are mainly OpenAI and Anthropic (`dispatch-core/client/impl/`). Docs mention additional providers (Google, DeepSeek, Moonshot) as extension points. Gateway static routes in `application.yml` primarily cover user, key, dispatch, and billing; channel and analytics may be reached via discovery locator or direct service access depending on deployment.

## Admin console (frontend)

Routes in `ai-panel-ui/src/router/index.ts`:

- Dashboard, API Keys, Providers, Models
- Usage & Billing, Subscription Requests, Settings
- Delivery: Platforms / Product SKUs / Orders
- First-login Setup Wizard

## Tech stack summary

- Backend: Spring Boot 3.2, Java 17, Spring Cloud, MyBatis-Plus, Redis, Eureka, Apollo, Resilience4j
- Frontend: Vue 3 + Vite + Pinia + Element Plus + TypeScript
- Public contract: OpenAI-compatible chat completions and models list

## Enterprise model ops (CC Switch–aligned)

Internal deployment for employee resale adds a model marketplace console (Go gateway):

- Catalog UI with group filters, provider filters, card pricing ($/1M), and health metrics
- `model_group` CRUD + multipliers → employee sell price = upstream cost × multiplier
- Admin model CRUD; Providers preset picker + upstream `/v1/models` discovery
- Protocol adapters: Anthropic Messages + OpenAI-compatible (DeepSeek, Kimi, GLM, Qwen, MiniMax, OpenRouter, SiliconFlow, Gemini compat, Doubao, StepFun, Azure) + optional OpenAI Responses
- Routing modes: Direct / Routing (failover retry) / Aggregation (group-aware provider order)
- Metrics from `t_request_log` (tokens + success): success rate, latency, tokens/sec, recent-status sparkline; empty when no traffic

Seed catalog aligns with `scripts/sql/migrations/V005__model_catalog_groups.sql` via `backend/internal/data/catalog.go`. UI: `ai-panel-ui/src/views/models/Index.vue`, `providers/Index.vue`.

## Conclusion

AI Panel is not a standalone chat product. It is a **B2B / resale-oriented AI API gateway plus operations console**: multi-provider ingress with high-availability routing upstream, and a unified API plus key / billing / delivery loop downstream.
