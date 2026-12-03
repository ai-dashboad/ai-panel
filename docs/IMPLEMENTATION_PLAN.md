# AI Panel Implementation Plan

> 基于现有微服务架构实现完整功能

## 现有服务功能分配

```
┌─────────────────────────────────────────────────────────────────┐
│                        现有微服务                                │
├──────────────────┬──────────────────────────────────────────────┤
│ ai-panel-user    │ + 余额管理、第三方订单、自动发货、管理后台     │
│ ai-panel-billing │ + 支付集成、充值订单、账单明细                 │
│ ai-panel-key     │ + 带配额的 Key 生成、Key 模板                  │
│ ai-panel-channel │ + OpenAI 兼容 API、实时计费扣款               │
│ ai-panel-gateway │ + 请求日志、敏感词过滤                        │
│ ai-panel-ui      │ + 支付页面、管理后台、文档页面                 │
└──────────────────┴──────────────────────────────────────────────┘
```

---

## Phase 1: 支付与计费 (ai-panel-billing + ai-panel-user)

### 1.1 数据库设计

```sql
-- ========== ai-panel-user 数据库 ==========

-- 用户余额表
ALTER TABLE user ADD COLUMN balance DECIMAL(12,4) DEFAULT 0;
ALTER TABLE user ADD COLUMN frozen_balance DECIMAL(12,4) DEFAULT 0;
ALTER TABLE user ADD COLUMN total_recharged DECIMAL(12,2) DEFAULT 0;
ALTER TABLE user ADD COLUMN total_consumed DECIMAL(12,2) DEFAULT 0;

-- 或独立余额表
CREATE TABLE user_balance (
    user_id BIGINT PRIMARY KEY,
    balance DECIMAL(12,4) DEFAULT 0 COMMENT '可用余额',
    frozen_balance DECIMAL(12,4) DEFAULT 0 COMMENT '冻结余额',
    total_recharged DECIMAL(12,2) DEFAULT 0,
    total_consumed DECIMAL(12,2) DEFAULT 0,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

-- ========== ai-panel-billing 数据库 ==========

-- 充值订单
CREATE TABLE recharge_order (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    order_no VARCHAR(64) UNIQUE NOT NULL,
    user_id BIGINT NOT NULL,
    amount DECIMAL(10,2) NOT NULL COMMENT '充值金额',
    tokens_granted BIGINT COMMENT '赠送Token数',
    payment_method VARCHAR(20) COMMENT 'alipay/wechat/stripe',
    payment_no VARCHAR(100) COMMENT '第三方支付单号',
    status VARCHAR(20) DEFAULT 'pending' COMMENT 'pending/paid/failed/refunded',
    paid_at DATETIME,
    expire_at DATETIME COMMENT '支付超时时间',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_user_id (user_id),
    INDEX idx_status (status)
);

-- 余额流水
CREATE TABLE balance_transaction (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    user_id BIGINT NOT NULL,
    type VARCHAR(20) NOT NULL COMMENT 'recharge/consume/refund/gift/adjust',
    amount DECIMAL(12,4) NOT NULL COMMENT '变动金额(正负)',
    balance_before DECIMAL(12,4),
    balance_after DECIMAL(12,4),
    reference_type VARCHAR(30) COMMENT '关联类型: order/api_call/admin',
    reference_id VARCHAR(64) COMMENT '关联ID',
    description VARCHAR(255),
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_user_id (user_id),
    INDEX idx_created_at (created_at)
);

-- 模型定价配置
CREATE TABLE model_pricing (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    model_id VARCHAR(100) NOT NULL,
    provider VARCHAR(30),
    input_price DECIMAL(10,6) COMMENT '输入价格/1K tokens',
    output_price DECIMAL(10,6) COMMENT '输出价格/1K tokens',
    enabled TINYINT(1) DEFAULT 1,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_model (model_id)
);
```

### 1.2 后端实现 (ai-panel-billing)

```
billing-api/
└── dto/
    ├── request/
    │   ├── CreateRechargeOrderRequest.java
    │   └── PaymentCallbackRequest.java
    └── response/
        ├── RechargeOrderResponse.java
        └── BalanceResponse.java

billing-core/
└── service/
    ├── RechargeService.java          # 充值订单
    ├── BalanceService.java           # 余额管理
    ├── BillingService.java           # 计费扣款
    └── payment/
        ├── PaymentStrategy.java      # 支付策略接口
        ├── AlipayPayment.java        # 支付宝
        ├── WechatPayment.java        # 微信
        └── StripePayment.java        # Stripe

billing-web/
└── controller/
    ├── RechargeController.java       # POST /api/v1/recharge
    ├── PaymentCallbackController.java # POST /api/v1/payment/callback/{channel}
    └── BalanceController.java        # GET /api/v1/balance
```

### 1.3 前端页面 (ai-panel-ui)

```
src/views/
├── billing/
│   ├── Recharge.vue        # 充值页面
│   ├── Transactions.vue    # 流水记录
│   └── Pricing.vue         # 价格说明
```

---

## Phase 2: 第三方平台自动发货 (ai-panel-user)

### 2.1 数据库设计

```sql
-- ========== ai-panel-user 数据库 ==========

-- 第三方平台配置
CREATE TABLE platform_config (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    platform VARCHAR(30) NOT NULL COMMENT 'taobao/xianyu/pdd/custom',
    name VARCHAR(50) NOT NULL,
    app_key VARCHAR(100),
    app_secret VARCHAR(200),
    webhook_secret VARCHAR(100) COMMENT 'Webhook验签密钥',
    delivery_template TEXT COMMENT '发货消息模板',
    auto_create_user TINYINT(1) DEFAULT 1 COMMENT '自动创建用户',
    enabled TINYINT(1) DEFAULT 1,
    config JSON COMMENT '扩展配置',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_platform (platform)
);

-- 商品SKU与配额映射
CREATE TABLE product_sku (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    platform VARCHAR(30),
    sku VARCHAR(100) NOT NULL COMMENT '商品SKU/ID',
    product_name VARCHAR(100),
    quota_type VARCHAR(20) DEFAULT 'tokens' COMMENT 'tokens/days/unlimited',
    quota_value BIGINT COMMENT '配额值',
    validity_days INT DEFAULT 30 COMMENT '有效期天数',
    price DECIMAL(10,2),
    enabled TINYINT(1) DEFAULT 1,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_platform_sku (platform, sku)
);

-- 第三方订单
CREATE TABLE external_order (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    platform VARCHAR(30) NOT NULL,
    external_order_id VARCHAR(100) NOT NULL COMMENT '平台订单号',
    external_item_id VARCHAR(100) COMMENT '商品ID',
    sku VARCHAR(100),
    buyer_nick VARCHAR(100) COMMENT '买家昵称',
    buyer_phone VARCHAR(20) COMMENT '买家手机',
    buyer_message TEXT COMMENT '买家留言',
    quantity INT DEFAULT 1,
    amount DECIMAL(10,2),
    user_id BIGINT COMMENT '关联的系统用户',
    api_key_id BIGINT COMMENT '生成的API Key',
    status VARCHAR(20) DEFAULT 'pending' COMMENT 'pending/processing/delivered/failed',
    delivery_content TEXT COMMENT '发货内容',
    delivery_time DATETIME,
    fail_reason VARCHAR(255),
    raw_data JSON COMMENT '原始订单数据',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_platform_order (platform, external_order_id),
    INDEX idx_status (status),
    INDEX idx_user_id (user_id)
);
```

### 2.2 后端实现 (ai-panel-user)

```
user-api/
└── dto/
    ├── request/
    │   ├── PlatformConfigRequest.java
    │   ├── ProductSkuRequest.java
    │   └── ManualDeliveryRequest.java
    └── response/
        ├── ExternalOrderResponse.java
        └── DeliveryResultResponse.java

user-core/
└── service/
    ├── ExternalOrderService.java     # 外部订单处理
    ├── AutoDeliveryService.java      # 自动发货逻辑
    ├── PlatformConfigService.java    # 平台配置管理
    └── webhook/
        ├── WebhookHandler.java       # Webhook处理接口
        ├── TaobaoWebhook.java        # 淘宝回调
        ├── XianyuWebhook.java        # 闲鱼回调
        └── CustomWebhook.java        # 通用Webhook

user-web/
└── controller/
    ├── WebhookController.java        # POST /api/v1/webhook/{platform}
    ├── ExternalOrderController.java  # 外部订单管理
    ├── PlatformConfigController.java # 平台配置
    └── ProductSkuController.java     # SKU配置
```

### 2.3 自动发货流程

```
┌──────────────┐    ┌──────────────┐    ┌──────────────┐
│  淘宝/闲鱼    │───▶│   Webhook    │───▶│  订单解析    │
│  下单支付     │    │   Receiver   │    │              │
└──────────────┘    └──────────────┘    └──────┬───────┘
                                               │
                    ┌──────────────────────────┘
                    ▼
        ┌───────────────────────┐
        │  查找/创建用户         │
        │  (根据手机号或昵称)    │
        └───────────┬───────────┘
                    │
                    ▼
        ┌───────────────────────┐
        │  根据SKU生成API Key   │
        │  设置配额和有效期      │
        └───────────┬───────────┘
                    │
                    ▼
        ┌───────────────────────┐
        │  发送发货信息         │
        │  (平台API或短信)      │
        └───────────────────────┘
```

### 2.4 发货模板配置

```java
// 模板变量
{
  "api_key": "sk-xxxxxxx",
  "api_base": "https://api.example.com/v1",
  "quota_tokens": 1000000,
  "quota_days": 30,
  "expire_date": "2024-02-19",
  "models": "GPT-4o, Claude-3, DeepSeek",
  "docs_url": "https://example.com/docs",
  "support_contact": "客服微信: xxx"
}
```

### 2.5 前端页面

```
src/views/
├── admin/
│   ├── platforms/
│   │   ├── Index.vue           # 平台配置列表
│   │   └── Edit.vue            # 编辑平台配置
│   ├── products/
│   │   ├── Index.vue           # SKU列表
│   │   └── Edit.vue            # 编辑SKU
│   └── orders/
│       ├── Index.vue           # 外部订单列表
│       └── Detail.vue          # 订单详情/手动发货
```

---

## Phase 3: 管理后台 (ai-panel-user + ai-panel-ui)

### 3.1 管理员角色

```sql
-- 在 user 表添加角色
ALTER TABLE user ADD COLUMN role VARCHAR(20) DEFAULT 'user' COMMENT 'user/admin/super_admin';
```

### 3.2 管理接口 (ai-panel-user)

```
user-web/
└── controller/admin/
    ├── AdminUserController.java      # 用户管理
    ├── AdminOrderController.java     # 订单管理
    ├── AdminStatsController.java     # 统计数据
    └── AdminConfigController.java    # 系统配置

接口列表:
GET    /api/v1/admin/users              # 用户列表
GET    /api/v1/admin/users/{id}         # 用户详情
PUT    /api/v1/admin/users/{id}/status  # 启用/禁用
PUT    /api/v1/admin/users/{id}/balance # 调整余额
GET    /api/v1/admin/stats/overview     # 总览统计
GET    /api/v1/admin/stats/revenue      # 收入统计
GET    /api/v1/admin/stats/usage        # 使用统计
```

### 3.3 前端管理后台

```
src/views/admin/
├── Dashboard.vue           # 管理首页/数据概览
├── users/
│   ├── Index.vue          # 用户列表
│   └── Detail.vue         # 用户详情
├── orders/
│   ├── Recharge.vue       # 充值订单
│   └── External.vue       # 第三方订单
├── platforms/             # 平台配置 (Phase 2)
├── products/              # SKU配置 (Phase 2)
└── settings/
    ├── Pricing.vue        # 定价配置
    └── System.vue         # 系统配置
```

---

## Phase 4: OpenAI 兼容 API (ai-panel-channel)

### 4.1 API 端点

```
channel-web/
└── controller/
    └── openai/
        ├── ChatCompletionController.java    # /v1/chat/completions
        ├── CompletionController.java        # /v1/completions
        ├── EmbeddingController.java         # /v1/embeddings
        └── ModelController.java             # /v1/models
```

### 4.2 请求处理流程

```
Client Request
    │
    ▼
┌─────────────────────┐
│  Gateway 认证       │  验证 API Key
└──────────┬──────────┘
           │
           ▼
┌─────────────────────┐
│  余额检查           │  调用 billing-service
└──────────┬──────────┘
           │
           ▼
┌─────────────────────┐
│  Channel 路由       │  选择 Provider & Key
└──────────┬──────────┘
           │
           ▼
┌─────────────────────┐
│  调用上游 API       │  OpenAI/Claude/DeepSeek
└──────────┬──────────┘
           │
           ▼
┌─────────────────────┐
│  计费扣款           │  根据 tokens 扣费
└──────────┬──────────┘
           │
           ▼
Response to Client
```

### 4.3 实时计费集成

```java
// ChannelService 调用后计费
public ChatCompletionResponse chat(ChatCompletionRequest request, Long userId) {
    // 1. 预检查余额
    balanceService.checkBalance(userId, estimatedCost);

    // 2. 调用上游 API
    ChatCompletionResponse response = routerService.chatCompletion(request);

    // 3. 实际扣费
    BigDecimal cost = pricingService.calculate(
        request.getModel(),
        response.getUsage().getPromptTokens(),
        response.getUsage().getCompletionTokens()
    );
    balanceService.deduct(userId, cost, "api_call", response.getId());

    return response;
}
```

---

## Phase 5: 前端完整页面结构

```
src/
├── views/
│   ├── auth/
│   │   ├── Login.vue
│   │   └── Register.vue
│   ├── dashboard/
│   │   └── Index.vue
│   ├── api-keys/
│   │   └── Index.vue
│   ├── providers/              # ✅ 已完成
│   │   └── Index.vue
│   ├── models/
│   │   └── Index.vue
│   ├── billing/                # 🆕 Phase 1
│   │   ├── Recharge.vue        # 充值页面
│   │   ├── Transactions.vue    # 交易记录
│   │   └── Pricing.vue         # 价格说明
│   ├── usage/
│   │   └── Index.vue
│   ├── settings/
│   │   └── Index.vue
│   ├── docs/                   # 🆕 Phase 5
│   │   ├── Index.vue           # API文档
│   │   └── Playground.vue      # 在线测试
│   ├── admin/                  # 🆕 Phase 3
│   │   ├── Dashboard.vue
│   │   ├── users/
│   │   ├── orders/
│   │   ├── platforms/          # 🆕 Phase 2
│   │   ├── products/           # 🆕 Phase 2
│   │   └── settings/
│   └── error/
│       └── 404.vue
├── layouts/
│   ├── MainLayout.vue          # 用户布局
│   └── AdminLayout.vue         # 🆕 管理布局
└── router/
    ├── index.ts
    └── admin.ts                # 🆕 管理路由
```

---

## 实现顺序建议

### Sprint 1 (1周): 第三方发货基础
```
1. 创建数据库表 (platform_config, product_sku, external_order)
2. 实现 WebhookController 接收订单
3. 实现 AutoDeliveryService 自动发货逻辑
4. 前端: 平台配置页面, SKU配置页面
5. 测试: 模拟 Webhook 发货流程
```

### Sprint 2 (1周): 支付系统
```
1. 创建数据库表 (recharge_order, balance_transaction, model_pricing)
2. 实现余额管理 BalanceService
3. 集成支付宝/微信支付
4. 前端: 充值页面, 交易记录
5. 测试: 完整充值流程
```

### Sprint 3 (1周): 实时计费 + OpenAI API
```
1. 实现模型定价配置
2. Channel 服务集成计费
3. 实现 OpenAI 兼容 /v1/chat/completions
4. 流式响应支持
5. 测试: API 调用扣费
```

### Sprint 4 (1周): 管理后台
```
1. 添加管理员角色
2. 实现管理接口
3. 前端: 管理后台页面
4. 测试: 管理功能
```

### Sprint 5 (1周): 完善与文档
```
1. API 文档页面
2. Playground 在线测试
3. 错误处理优化
4. E2E 测试补充
```

---

## 技术要点

### Feign 服务间调用
```java
// billing-api 提供 Feign Client
@FeignClient(name = "ai-panel-billing")
public interface BillingClient {
    @PostMapping("/internal/balance/deduct")
    R<Void> deduct(@RequestBody DeductRequest request);

    @GetMapping("/internal/balance/{userId}")
    R<BalanceResponse> getBalance(@PathVariable Long userId);
}

// channel-core 调用
@Service
@RequiredArgsConstructor
public class ChannelBillingService {
    private final BillingClient billingClient;

    public void deductForApiCall(Long userId, BigDecimal cost, String referenceId) {
        billingClient.deduct(new DeductRequest(userId, cost, "api_call", referenceId));
    }
}
```

### Webhook 安全验证
```java
@PostMapping("/webhook/{platform}")
public R<Void> handleWebhook(
    @PathVariable String platform,
    @RequestBody String rawBody,
    @RequestHeader("X-Signature") String signature
) {
    // 1. 验证签名
    if (!webhookService.verifySignature(platform, rawBody, signature)) {
        return R.fail(401, "Invalid signature");
    }
    // 2. 处理订单
    webhookService.processOrder(platform, rawBody);
    return R.ok();
}
```

---

## 下一步

确认此计划后，我将从 **Sprint 1 (第三方发货)** 开始实现：
1. 创建数据库迁移脚本
2. 实现后端服务
3. 创建前端管理页面
4. 编写 Playwright 测试

是否开始实施？
