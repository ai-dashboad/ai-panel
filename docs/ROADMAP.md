# AI Panel Development Roadmap

> AI API Aggregation & Self-hosted Gateway Platform - Development Plan

> **Note:** Backend is Go/Kratos (`backend/`). Older sections below that mention Java Spring modules or `workers/` are historical planning text; those trees were deleted (see [JAVA_REMOVED.md](JAVA_REMOVED.md)).

## Current Status (v0.1)

### Completed Features ✅
- [x] User registration & login (JWT authentication)
- [x] User API Key management
- [x] Provider configuration with key pool
- [x] Model routing with fallback
- [x] Basic usage statistics dashboard
- [x] Playwright E2E testing

---

## Phase 1: Payment & Billing System 💰

**Priority: HIGH | Timeline: 2-3 weeks**

### 1.1 Balance & Recharge
- [ ] User balance management
- [ ] Recharge order system
- [ ] Payment gateway integration
  - [ ] Alipay (支付宝)
  - [ ] WeChat Pay (微信支付)
  - [ ] Stripe (international)
- [ ] Recharge history & receipts
- [ ] Balance alerts (low balance notification)

### 1.2 Real-time Billing
- [ ] Per-token billing calculation
- [ ] Model-specific pricing configuration
- [ ] Real-time balance deduction
- [ ] Usage cost breakdown
- [ ] Bill export (CSV/PDF)

### 1.3 Subscription Plans
- [ ] Plan management (Free/Basic/Pro/Enterprise)
- [ ] Monthly/Annual billing cycles
- [ ] Plan upgrade/downgrade
- [ ] Quota management per plan

### Database Schema
```sql
-- Recharge orders
CREATE TABLE recharge_order (
    id BIGINT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    order_no VARCHAR(64) UNIQUE,
    amount DECIMAL(10,2) NOT NULL,
    payment_method VARCHAR(20),
    payment_channel VARCHAR(20),
    status VARCHAR(20),
    paid_at DATETIME,
    created_at DATETIME
);

-- User balance
CREATE TABLE user_balance (
    user_id BIGINT PRIMARY KEY,
    balance DECIMAL(12,4) DEFAULT 0,
    frozen_balance DECIMAL(12,4) DEFAULT 0,
    total_recharged DECIMAL(12,2) DEFAULT 0,
    total_consumed DECIMAL(12,2) DEFAULT 0,
    updated_at DATETIME
);

-- Balance transactions
CREATE TABLE balance_transaction (
    id BIGINT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    type VARCHAR(20), -- recharge, consume, refund, gift
    amount DECIMAL(12,4),
    balance_after DECIMAL(12,4),
    reference_id VARCHAR(64),
    description VARCHAR(255),
    created_at DATETIME
);
```

---

## Phase 2: Third-Party Platform Integration 🛒

**Priority: HIGH | Timeline: 1-2 weeks**

### 2.1 Auto-Delivery System (自动发货)

Support quota-pack order fulfilment for platforms like Taobao (淘宝), Xianyu (闲鱼), Pinduoduo (拼多多)

#### Features
- [ ] Order webhook receiver
- [ ] Auto-generate API Key for new orders
- [ ] Auto-send delivery message (发货信息)
- [ ] Delivery templates management
- [ ] Order-to-user binding

#### Workflow
```
1. Customer purchases on Taobao/Xianyu
2. Platform sends order notification (webhook/polling)
3. System auto-creates user account (or uses existing)
4. System generates API Key with purchased quota
5. System sends delivery info via platform API
6. Customer receives API Key + usage guide
```

### 2.2 Delivery Message Template
```
【AI Panel API Key 发货通知】

🎉 感谢您的购买！

📌 您的 API Key：
sk-xxxxxxxxxxxxxxxxxxxx

📌 API 地址：
https://api.your-domain.com/v1

📌 使用额度：
{quota_tokens} Tokens / {quota_days} 天

📌 快速开始：
curl https://api.your-domain.com/v1/chat/completions \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o","messages":[{"role":"user","content":"Hello"}]}'

📌 支持的模型：
GPT-4o, GPT-4-Turbo, Claude-3, DeepSeek 等

📌 使用文档：
https://your-domain.com/docs

如有问题请联系客服，祝您使用愉快！
```

### 2.3 Platform Integrations

#### Taobao/Tmall (淘宝/天猫)
- [ ] TOP API integration
- [ ] Order sync (订单同步)
- [ ] Auto delivery API (自动发货)
- [ ] Refund handling

#### Xianyu (闲鱼)
- [ ] Order notification parsing
- [ ] Manual/Semi-auto delivery support

#### Generic Webhook
- [ ] Custom webhook endpoint
- [ ] Configurable payload parsing
- [ ] Support any platform with webhook

### Database Schema
```sql
-- Third-party platform config
CREATE TABLE platform_config (
    id BIGINT PRIMARY KEY,
    platform VARCHAR(30) NOT NULL, -- taobao, xianyu, pdd, custom
    app_key VARCHAR(100),
    app_secret VARCHAR(200),
    callback_url VARCHAR(255),
    delivery_template TEXT,
    enabled TINYINT(1) DEFAULT 1,
    config_json JSON,
    created_at DATETIME
);

-- External orders
CREATE TABLE external_order (
    id BIGINT PRIMARY KEY,
    platform VARCHAR(30) NOT NULL,
    external_order_id VARCHAR(100) NOT NULL,
    buyer_id VARCHAR(100),
    buyer_contact VARCHAR(100), -- phone/wangwang
    product_sku VARCHAR(50),
    amount DECIMAL(10,2),
    quantity INT DEFAULT 1,
    user_id BIGINT, -- linked AI Panel user
    api_key_id BIGINT, -- generated API key
    delivery_status VARCHAR(20), -- pending, delivered, failed
    delivery_content TEXT,
    delivered_at DATETIME,
    created_at DATETIME,
    UNIQUE KEY uk_platform_order (platform, external_order_id)
);

-- Product SKU to quota mapping
CREATE TABLE product_quota_mapping (
    id BIGINT PRIMARY KEY,
    platform VARCHAR(30),
    sku VARCHAR(50) NOT NULL,
    product_name VARCHAR(100),
    quota_tokens BIGINT, -- token quota
    quota_days INT, -- validity days
    price DECIMAL(10,2),
    enabled TINYINT(1) DEFAULT 1,
    created_at DATETIME,
    UNIQUE KEY uk_platform_sku (platform, sku)
);
```

---

## Phase 3: Admin Management System 🔐

**Priority: MEDIUM | Timeline: 2 weeks**

### 3.1 Admin Dashboard
- [ ] Global statistics overview
- [ ] Revenue analytics
- [ ] User growth charts
- [ ] Provider cost analysis

### 3.2 User Management
- [ ] User list with search/filter
- [ ] User detail view
- [ ] Balance adjustment
- [ ] Quota adjustment
- [ ] Account enable/disable
- [ ] Usage history per user

### 3.3 Order Management
- [ ] Recharge order list
- [ ] External order list (third-party platforms)
- [ ] Refund processing
- [ ] Manual delivery

### 3.4 System Configuration
- [ ] Global pricing settings
- [ ] Plan configuration
- [ ] Notification settings
- [ ] Rate limit settings

### 3.5 Audit Logs
- [ ] Admin operation logs
- [ ] User activity logs
- [ ] Security event logs

---

## Phase 4: API Gateway Enhancement 📡

**Priority: MEDIUM | Timeline: 2 weeks**

### 4.1 OpenAI Compatible API
- [x] `/v1/chat/completions` endpoint
- [x] `/v1/completions` endpoint
- [x] `/v1/embeddings` endpoint
- [x] `/v1/models` endpoint
- [x] `/v1/messages` (Anthropic) + `/v1/images/generations` + `/v1/wand/*`
- [ ] Full streaming (SSE) support

### 4.2 Request Processing
- [ ] Request logging
- [ ] Sensitive content filtering
- [ ] Request/Response transformation
- [ ] Error standardization

### 4.3 Advanced Routing
- [ ] Cost-based routing
- [ ] Latency-based routing
- [ ] Geographic routing
- [ ] Custom routing rules

### 4.4 Caching
- [ ] Response caching (optional)
- [ ] Embedding caching
- [ ] Cache invalidation

---

## Phase 5: Documentation & SDK 📚

**Priority: LOW | Timeline: 1-2 weeks**

### 5.1 API Documentation
- [ ] Interactive API docs (Swagger/Redoc)
- [ ] Quick start guide
- [ ] Authentication guide
- [ ] Model comparison guide
- [ ] Error code reference
- [ ] Rate limit explanation

### 5.2 Playground
- [ ] Online API testing
- [ ] Model comparison tool
- [ ] Code snippet generator

### 5.3 SDKs
- [ ] Python SDK
- [ ] Node.js SDK
- [ ] Java SDK
- [ ] Usage examples

---

## Phase 6: User Experience Enhancement 🎨

**Priority: LOW | Timeline: 1 week**

### 6.1 Notifications
- [ ] Email notifications
- [ ] SMS alerts (low balance)
- [ ] In-app notifications

### 6.2 Multi-language
- [ ] Chinese (Simplified)
- [ ] English
- [ ] i18n framework

### 6.3 Mobile Responsive
- [ ] Mobile-friendly UI
- [ ] PWA support

---

## Technical Architecture

### Backend Services
```
ai-panel/
├── ai-panel-common/          # Shared utilities
├── ai-panel-eureka/          # Service registry
├── ai-panel-gateway/         # API Gateway
├── ai-panel-user/            # User management
├── ai-panel-key/             # API Key management
├── ai-panel-channel/         # Provider & Model routing ✅
├── ai-panel-analytics/       # Usage analytics
├── ai-panel-billing/         # Payment & Billing (NEW)
├── ai-panel-order/           # Order management (NEW)
├── ai-panel-delivery/        # Auto-delivery service (NEW)
├── ai-panel-admin/           # Admin backend (NEW)
└── ai-panel-web/             # React + Ant Design frontend
```

### New Services to Create

#### ai-panel-billing
```
- Payment gateway integration
- Balance management
- Transaction processing
- Invoice generation
```

#### ai-panel-order
```
- Recharge order management
- External order processing
- Order status tracking
```

#### ai-panel-delivery
```
- Platform integrations (Taobao, etc.)
- Webhook receivers
- Auto-delivery logic
- Template management
```

#### ai-panel-admin
```
- Admin authentication
- Management APIs
- Audit logging
```

---

## Deployment Architecture

```
                    ┌─────────────────┐
                    │   Nginx/CDN     │
                    └────────┬────────┘
                             │
              ┌──────────────┼──────────────┐
              │              │              │
    ┌─────────▼─────┐ ┌──────▼──────┐ ┌─────▼─────────┐
    │  Frontend UI  │ │ API Gateway │ │ Admin Portal  │
    │   (Vue 3)     │ │  (Spring)   │ │   (Vue 3)     │
    └───────────────┘ └──────┬──────┘ └───────────────┘
                             │
         ┌───────────────────┼───────────────────┐
         │                   │                   │
    ┌────▼────┐        ┌─────▼─────┐       ┌─────▼─────┐
    │  User   │        │  Channel  │       │  Billing  │
    │ Service │        │  Service  │       │  Service  │
    └────┬────┘        └─────┬─────┘       └─────┬─────┘
         │                   │                   │
         └───────────────────┼───────────────────┘
                             │
                    ┌────────▼────────┐
                    │  MySQL + Redis  │
                    └─────────────────┘
```

---

---

## Phase 7: Enterprise Internal IM Integration 💬

**Priority: HIGH | Timeline: 1-2 weeks**

Integrate AI Panel with enterprise internal IM tools so employees and teams can request access and monitor usage directly inside their daily workspace without logging into the web console.

### 7.1 Supported IM Platforms
- [ ] **Feishu / Lark (飞书)** — Bot commands, interactive approval cards & event callbacks
- [ ] **DingTalk (钉钉)** — Enterprise internal app bot, OA approval integration & card callbacks
- [ ] **WeCom (企业微信)** — Self-built app bot, approval webhook & org member binding
- [ ] **Slack** — Slash commands (`/ai-panel`), Block Kit modals & interactive approval messages
- [ ] **Microsoft Teams** — Bot Framework commands & Adaptive Cards

### 7.2 Core Self-Service & Governance Workflows
- [ ] **Self-Service Access Request (申请开通)**: Employees submit a request for LLM gateway access / new `sk-…` API key or quota top-up directly in IM; routes to department/IT admin for one-click approval and automatic key provisioning
- [ ] **Balance & Quota Queries (查余额 / 查配额)**: Instant bot command or menu action to check remaining balance, monthly/daily quota, model permissions, and recent token spend breakdown
- [ ] **Proactive Alerts**: Push low-balance warnings, quota-threshold notifications, and key-expiry reminders directly to users or ops channels
- [ ] **Identity & Department Sync**: Map IM user IDs and department hierarchy to AI Panel accounts, roles, and cost-center budgets

---

## Success Metrics

### Business Metrics
- Monthly Active Users (MAU)
- Monthly Recurring Revenue (MRR)
- Average Revenue Per User (ARPU)
- Churn Rate

### Technical Metrics
- API Response Time (p99 < 500ms)
- System Uptime (> 99.9%)
- Error Rate (< 0.1%)

---

## Timeline Summary

| Phase | Focus | Duration | Priority |
|-------|-------|----------|----------|
| Phase 1 | Payment & Billing | 2-3 weeks | HIGH |
| Phase 2 | Third-Party Integration | 1-2 weeks | HIGH |
| Phase 3 | Admin System | 2 weeks | MEDIUM |
| Phase 4 | API Enhancement | 2 weeks | MEDIUM |
| Phase 5 | Documentation | 1-2 weeks | LOW |
| Phase 6 | UX Enhancement | 1 week | LOW |
| Phase 7 | Enterprise Internal IM Integration | 1-2 weeks | HIGH |

**Total Estimated: 9-12 weeks**

---

## Next Steps

1. Review and approve this roadmap
2. Start with Phase 1 (Payment system) or Phase 2 (Third-party integration)
3. Create detailed technical specs for each phase
4. Set up development sprints

---

*Last Updated: 2026-12-19*
