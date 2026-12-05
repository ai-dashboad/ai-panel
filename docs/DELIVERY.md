# AI Panel — Delivery status (actual completion)

> Snapshot for handoff. Do **not** claim “LLM production-ready” until go-live checklist is green.

**Product surface:** `https://ai.dtok.io` (Coolify auto-deploy from `main`)  
**Stack:** Go gateway + React console · OpenAI / Anthropic compatible · CNY top-up via admin Delivery (no payment gateway)

---

## Completion overview

| Area | Status | Notes |
|------|--------|--------|
| Auth / JWT / roles | **Done** | Seeded `admin` / `password123` — change on go-live |
| Console pages (React) | **Done** | Vue → React parity for core ops pages |
| Public `/pricing` `/docs` | **Done** | Catalog + client setup docs |
| API Keys + Claude/Cursor one-click config | **Done** | Download settings / install script / Cursor snippet |
| Providers / model catalog / groups | **Done** | Group multiplier used in sell display + charge path |
| Peak / cache pricing | **Done** | Asia/Shanghai peak windows |
| Per-user billing rate | **Done** | `charge = cost × groupMult × userRate`; UI shows marked-up $ |
| Quota allocate / pool | **Done** | Admin Users & Quota + Model Pool |
| Top-up (代充) SKU → apply → Delivery | **Done (manual)** | No Alipay/WeChat/Stripe |
| Gateway protocols | **Done (code)** | chat / messages / embeddings / images / WAND |
| Playwright page E2E | **Done** | UI smoke on console pages |
| **Real upstream LLM call** | **Not ready until ops** | Needs Provider API keys + user balance |
| Online payment | **Out of scope** | Roadmap only |
| Marketplace auto-delivery webhooks | **Out of scope** | Roadmap Phase 2 |
| Subscription plan SKUs (Free/Pro cycles) | **Partial** | Request workflow only |

**Honest product level:** management console + gateway **software** is deliverable; **live inference** depends on operator configuring upstream keys and quota.

---

## Go-live checklist (operator)

1. [ ] Change admin password  
2. [ ] **Providers** → add at least one upstream API key (OpenAI / Anthropic / DeepSeek / OpenRouter…)  
3. [ ] **Model Pool** → confirm budget; **Users & Quota** → allocate balance to employees  
4. [ ] Set **Billing rate** per user if markup needed (e.g. `2×`)  
5. [ ] Create an API Key → download Claude / Cursor config  
6. [ ] Smoke: `POST /v1/chat/completions` and/or `/v1/messages` returns real model text  
7. [ ] Confirm `AI_PANEL_DEMO_CHAT` is **unset** in production (demo replies disabled by default)

---

## Billing formula (delivered)

```
employee_charge = model_cost × group_price_multiplier × user_billing_rate
```

- Employee balance / Usage / catalog sell prices: **include** multipliers  
- Pool `consumed`: tracks **raw model cost** (pre user markup)

---

## Explicitly not delivered

- Payment gateway (Alipay / WeChat / Stripe)  
- Taobao / Xianyu auto key delivery webhooks  
- Bill CSV/PDF export  
- Full subscription plan engine  
- Guaranteed real Claude/Codex traffic without your upstream keys  

---

## Verify locally

```bash
make -C backend test
cd ai-panel-web && npm run build && npm run test:e2e   # needs backend or PLAYWRIGHT_BASE_URL
```

Demo chat (dev only): `AI_PANEL_DEMO_CHAT=1`
