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
| Top-up → Delivery | **Done (manual)** | No Alipay / WeChat / Stripe |
| Gateway protocols | **Done (code)** | chat / messages / embeddings / images / WAND |
| Playwright page E2E | **Done** | Console UI smoke |
| Real upstream LLM call | **Ops-dependent** | Needs Provider keys + balance |
| Online payment | **Not shipped** | Roadmap |
| Marketplace auto-delivery | **Not shipped** | Roadmap |
| Subscription plan engine | **Partial** | Request workflow only |

---

## Requirements (like OpenMontage “you provide”)

| | In image / repo? |
|:---|:---|
| Gateway + console | ✅ |
| Upstream LLM API keys | ❌ you provide |
| Employee quota | ❌ you allocate |
| Payment gateway | ❌ not shipped |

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
