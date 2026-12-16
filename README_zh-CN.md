<p align="center">
  <img src="docs/media/mark.svg" alt="AI Panel" width="72"/>
</p>

<h1 align="center">AI Panel</h1>

<p align="center">
  <strong>开箱即用的开源 Token 中转站售卖系统。</strong><br/>
  一条命令开站，接上游、定价格、卖充值，客户、额度、账单一站管好。<br/>
  The open-source, turnkey token relay store. · <a href="README.md">English</a>
</p>

<p align="center">
  <a href="https://ai.dtok.io/"><img src="https://img.shields.io/badge/在线演示-ai.dtok.io-22c55e?style=flat-square" alt="在线演示" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-A78BFA?style=flat-square" alt="License: MIT" /></a>
  <a href="https://github.com/ai-dashboad/ai-panel/releases"><img src="https://img.shields.io/github/v/release/ai-dashboad/ai-panel?style=flat-square&color=EC4899" alt="Release" /></a>
  <a href="https://github.com/ai-dashboad/ai-panel/stargazers"><img src="https://img.shields.io/github/stars/ai-dashboad/ai-panel?style=flat-square&color=6366F1" alt="GitHub stars" /></a>
  <img src="https://img.shields.io/badge/Go-Kratos-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/React-Ant%20Design-61DAFB?style=flat-square&logo=react&logoColor=white" alt="React" />
  <img src="https://img.shields.io/badge/Docker-一条命令安装-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker" />
</p>

<p align="center">
  <img src="docs/media/hero-zh.png" alt="AI Panel：开源 Token 中转与转卖" width="880" />
</p>

## 演示

<p align="center">
  <a href="docs/media/ai-panel-promo-zh.mp4"><img src="docs/media/ai-panel-demo-zh.gif" alt="AI Panel 演示：一个入口、上游自备、自定卖价、客户密钥、充值套餐、用量计量、一条命令安装" width="880" /></a>
</p>
<p align="center"><em>一个入口 → 上游号池 → 自定卖价 → 客户密钥 → 充值套餐 → 用量计量 → 一条命令安装（节选自宣传片）。</em></p>

<p align="center">
  ▶️ <a href="docs/media/ai-panel-promo-zh.mp4"><b>观看完整宣传片（1080p，1:03，中文旁白）</b></a> ·
  <a href="docs/media/ai-panel-promo.mp4">English (1:08)</a> ·
  🌐 <a href="https://ai.dtok.io/"><b>在线体验</b></a> ·
  📖 <a href="https://ai.dtok.io/docs">接入文档</a>
</p>
<p align="center"><sub>Docker 自建 · 上游密钥自备 · 卖价 = 成本 × 分组倍率 × 客户倍率 · MIT 协议</sub></p>

<table>
  <tr>
    <td align="center" width="33%"><img src="docs/screenshots/zh/01-dashboard.jpg" alt="仪表盘"/><br/><sub>仪表盘：流量、消耗、模型占比</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/zh/03-providers.jpg" alt="上游渠道"/><br/><sub>上游渠道、号池与自动切换</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/zh/05-users.jpg" alt="用户与额度"/><br/><sub>客户：余额与单独倍率</sub></td>
  </tr>
  <tr>
    <td align="center" width="33%"><img src="docs/screenshots/zh/04-keys.jpg" alt="API 密钥"/><br/><sub>每个客户一把 Panel 密钥</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/zh/09-skus.jpg" alt="产品 SKU"/><br/><sub>充值套餐（SKU）</sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/zh/10-orders.jpg" alt="订单"/><br/><sub>订单与发货</sub></td>
  </tr>
</table>

<p align="center"><sub>截图使用内置演示数据（<code>AI_PANEL_MODE=demo</code>），不是真实客户。</sub></p>

<details>
<summary><b>更多截图</b></summary>

模型与分组
![模型](docs/screenshots/zh/02-models.jpg)

模型池
![模型池](docs/screenshots/zh/06-pool.jpg)

用量
![用量](docs/screenshots/zh/07-usage.jpg)

充值
![充值](docs/screenshots/zh/08-recharge.jpg)

接入（Claude Code / Cursor / SDK 配置）
![接入](docs/screenshots/zh/11-connect.jpg)

公开价格页
![价格](docs/screenshots/zh/12-pricing.jpg)

</details>

<p align="center"><a href="README.md">English</a> · <b>简体中文</b></p>

## 开你的中转站

```bash
# 在一台新的 Linux VPS 上，自动 HTTPS
curl -fsSL https://docs.ai.dtok.io/install.sh | sudo bash -s -- --domain api.yourstore.com --email you@example.com

# 或先用演示数据看一看
docker run --rm -p 8080:8080 -e AI_PANEL_MODE=demo ghcr.io/ai-dashboad/ai-panel:latest
```

> **部署或接入遇到问题？联系作者，我来帮你解决 / Need help deploying or integrating? Contact the author.**
>
> [GitHub Issues](https://github.com/ai-dashboad/ai-panel/issues)
>
> **更多联系方式（占位，尚未开通）：** 微信 / Telegram / 邮箱 — 作者稍后补上。

1. **上游：** 在 Providers 粘贴上游密钥，组成号池，并设置故障切换顺序
2. **价格：** 成本 × 分组倍率 × 客户费率，以及峰谷价、缓存价
3. **充值：** 上架充值套餐（SKU）；可开启 Stripe，或易支付 / 支付宝 / 微信支付 / USDT <sup>beta</sup>，也可人工发货
4. **客户：** 注册可设为开放、仅邀请码或关闭；每个客户有密钥、余额和限额
5. **运营：** 在仪表盘查看流量、消耗、利润和订单；在控制台升级

## 运营者能得到什么

| | 状态 |
|---|---|
| 上游 key 池、健康检查、熔断、故障切换、模型映射 | ✅ |
| 加价定价、公开 /pricing 与 /docs | ✅ |
| 客户、余额、邀请码、RPM / TPM / 并发限制 | ✅ |
| 恰好一次用量结算，包括中途断开的流式请求 | ✅ |
| 充值套餐、订单、人工发货控制台 | ✅ |
| Stripe 结账 | ✅ 测试模式已验证 |
| 易支付 / 支付宝 / 微信支付 / USDT-TRC20 | ✅ <sup>beta</sup> |
| 平台 webhook 自动发货 | ✅ <sup>beta</sup> |
| 订阅套餐 | ✅ <sup>beta</sup> |
| 为客户提供 Claude Code / Cursor / Codex / Gemini CLI 配置 | ✅ |
| 一条命令安装（`install.sh`） | ✅ <sup>beta</sup> |
| 离线包、控制台升级并可回滚 | ✅ |

<sup>beta</sup> = 代码里已有，尚未完整实盘验证。

## AI Panel 与 New API / One API 对比（面向运营者）

| 运营需求 | AI Panel | New API | One API |
|---|---|---|---|
| 在线支付渠道 | Stripe ✅ · 易支付 / 支付宝 / 微信 / USDT <sup>beta</sup> | 请按实测填写 | 请按实测填写 |
| 充值套餐 + 订单发货控制台 | ✅ | 请按实测填写 | 请按实测填写 |
| 兑换码 | ❌ 还没有 | 请按实测填写 | 请按实测填写 |
| 加价：分组 × 客户费率，峰谷 / 缓存价 | ✅ | 请按实测填写 | 请按实测填写 |
| 预付冻结 + 流式恰好一次结算 | ✅ | 请按实测填写 | 请按实测填写 |
| 仅邀请码注册 | ✅ | 请按实测填写 | 请按实测填写 |
| 平台 webhook 自动发货 | <sup>beta</sup> | 请按实测填写 | 请按实测填写 |
| 订阅套餐 | <sup>beta</sup> | 请按实测填写 | 请按实测填写 |
| 一条命令安装（`install.sh`） | <sup>beta</sup> | 请按实测填写 | 请按实测填写 |
| 离线安装 + 控制台升级并可回滚 | ✅ | 请按实测填写 | 请按实测填写 |

> 运营者须自行遵守上游服务商的条款和当地规定。AI Panel 只是软件，不提供任何模型额度。以上不是法律意见。

在线演示：**[ai.dtok.io](https://ai.dtok.io/)** · 实际交付了什么、没交付什么：[`docs/DELIVERY.md`](docs/DELIVERY.md)

## 架构

```text
  Claude Code · Cursor · Codex · OpenAI / Anthropic SDK · curl
                        │  Panel sk-… 密钥
                        ▼
        ┌───────────────────────────────┐
        │  AI Panel 网关  (Go/Kratos)    │ ── React 控制台 (Ant Design)
        │  鉴权 · 限速 · 定价 ·          │
        │  路由 · 切换 · 计费            │ ──▶ SQLite（默认）/ PostgreSQL
        └──────────────┬────────────────┘
                       │  你自备的上游密钥
        OpenAI · Anthropic · Google · DeepSeek · OpenRouter · …
```

| 路径 | 内容 |
|:---|:---|
| `backend/` | Go / Kratos 网关（`cmd/gateway`、`cmd/apiserver`）、分发、计费、渠道、支付 |
| `ai-panel-web/` | React + Ant Design 控制台与公开页面 |
| `deploy/` | `install.sh`、compose 文件、Caddy、更新器、离线包工具 |
| `ai-panel-promo/` | 渲染宣传片与海报的 Remotion 工程 |
| `docs/` | 交付状态、部署、登录安全、支付、限速与计费、升级 |

## 前置说明（上线前请读）

| | 仓库 / 镜像是否已包含？ |
|:---|:---|
| 网关 + React 控制台（单个 Docker 镜像） | ✅ |
| 默认 SQLite（支持 PostgreSQL） | ✅ |
| 登录、密钥、目录、计费、充值与发货控制台 | ✅ |
| 上游 OpenAI / Anthropic / DeepSeek … 的 API 密钥 | ❌ **需要你自己在 Providers 里提供** |
| 客户余额 | ❌ **由你从模型池划拨**（或让客户付费） |
| Stripe 结账 | ✅ 测试模式已验证 |
| 易支付 / 支付宝 / 微信支付 / USDT-TRC20 | ✅ <sup>beta</sup> |
| 平台 webhook 自动发货、订阅套餐 | ✅ <sup>beta</sup> |
| 一条命令安装（`install.sh`） | ✅ <sup>beta</sup> |

没有上游密钥时软件也能启动，只是聊天调用会返回“没有上游密钥”（演示聊天默认关闭，需 `AI_PANEL_DEMO_CHAT=1`）。
运营者须自行遵守上游服务商的条款和当地规定。

## 快速开始

### 一条命令（Linux VPS）

安装命令见 [开你的中转站](#开你的中转站)。缺少 Docker 时自动安装，生成密钥和随机管理员密码（只显示一次），在 Caddy 后启动网关，
并安装 `ai-panel` 管理命令（`status`、`logs`、`upgrade`、`backup`、`restore`、`passwd` …）。
**服务器没有外网？** 使用每个版本附带的离线包：
`sudo bash install.sh --offline`（[DEPLOY.md §5](docs/DEPLOY.md#5-offline--intranet-install)）。

### Docker

```bash
cp .env.example .env
docker build -t ai-panel .
docker run --rm -p 8080:8080 --env-file .env ai-panel
# 打开 http://localhost:8080 → 登录
# 健康检查：GET http://localhost:8080/healthz
```

Coolify：把应用指向本仓库，见 [`deploy/coolify/README.md`](deploy/coolify/README.md)。全部方式：[`docs/DEPLOY.md`](docs/DEPLOY.md)。

### 本地开发

```bash
cp .env.example .env
make run-backend                 # :8080
cd ai-panel-web && npm run dev   # Vite 把 /api 代理到 :8080
```

开发用管理员：`admin` / `password123`（**请立即修改**；通过 `install.sh` 安装的实例是随机密码）。

然后：**Providers** 添加上游密钥 · **Users & Quota** 划拨余额并设置倍率 · **API Keys** 创建密钥并复制
Claude Code / Cursor 配置 · 用它调用 `https://your-host/v1/chat/completions`。

## 文档

[部署](docs/DEPLOY.md) · [交付状态](docs/DELIVERY.md) · [计费与限速](docs/LIMITS_AND_BILLING.md) ·
[渠道](docs/CHANNELS.md) · [支付](docs/PAYMENTS.md) · [登录安全](docs/AUTH.md) ·
[升级](docs/UPGRADE.md) · [客服与通知](docs/SUPPORT.md) · [更新日志](CHANGELOG.md)

## 测试

```bash
make -C backend test
cd ai-panel-web && npm run test:e2e
```

## 技术栈

Go · Kratos · GORM（SQLite / PostgreSQL）· React · Vite · Ant Design · Caddy · Docker · Remotion（宣传片）

## 许可证

基于 [MIT License](LICENSE) 发布。Copyright (c) 2026 ai-dashboad。

## 社区

**部署或接入遇到问题？联系作者，我来帮你解决 / Need help deploying or integrating? Contact the author.** [GitHub Issues](https://github.com/ai-dashboad/ai-panel/issues)

**更多联系方式（占位，尚未开通）：** 微信 / Telegram / 邮箱 — 作者稍后补上。

[LINUX DO](https://linux.do)（友链）

⭐ 点个 Star，关注后续版本。
