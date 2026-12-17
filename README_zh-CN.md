<p align="center">
  <img src="docs/media/mark.svg" alt="AI Panel" width="72"/>
</p>

<h1 align="center">AI Panel</h1>

<p align="center">
  <strong>自托管 AI API 网关：每人一把 key、预付余额、精确计费。MIT 协议。</strong><br/>
  开箱即用的 token 中转站售卖系统。<br/>
  一个兼容 OpenAI / Anthropic 的入口 → 你自备的上游密钥 → 你自己定的卖价 → 每个客户一把密钥、一份余额、一张账单。<br/>
  一条命令自建部署，支持联网与内网离线。
</p>

<p align="center">
  <a href="docs/media/ai-panel-promo-zh.mp4"><img src="docs/media/ai-panel-demo-zh.gif" alt="AI Panel 演示：一个入口、上游自备、自定卖价、客户密钥、充值套餐、用量计量、一条命令安装" width="880" /></a>
</p>
<p align="center"><em>一个入口 → 上游号池 → 自定卖价 → 客户密钥 → 充值套餐 → 用量计量 → 一条命令安装（节选自宣传片）。</em></p>

<p align="center">
  <a href="https://demo.ai.dtok.io/"><img src="https://img.shields.io/badge/在线演示-demo.ai.dtok.io-22c55e?style=flat-square" alt="在线演示" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-A78BFA?style=flat-square" alt="License: MIT" /></a>
  <a href="https://github.com/ai-dashboad/ai-panel/releases"><img src="https://img.shields.io/github/v/release/ai-dashboad/ai-panel?style=flat-square&color=EC4899" alt="Release" /></a>
  <a href="https://github.com/ai-dashboad/ai-panel/stargazers"><img src="https://img.shields.io/github/stars/ai-dashboad/ai-panel?style=flat-square&color=6366F1" alt="GitHub stars" /></a>
</p>

<p align="center"><b><a href="https://demo.ai.dtok.io/">在线体验 →</a></b> 账号 <code>demo</code> / 密码 <code>demo123</code>（演示数据，无需注册）· <a href="https://ai.dtok.io/">官网</a> · <a href="https://docs.ai.dtok.io/">文档</a></p>

## 与 new-api / one-api 对比

| | AI Panel | new-api | one-api |
|:---|:---|:---|:---|
| 许可证 | MIT | AGPLv3 | MIT |
| 安装 | 一条命令、自动 HTTPS、离线包、控制台升级失败自动回滚 | Docker / compose | Docker / compose |
| 计费模型 | 每请求冻结 → 幂等结算 / 释放；成本 × 分组倍率 × 用户倍率 | 模型倍率 × 分组倍率，预扣后多退少补 | 倍率 + 预扣额度 |
| 在线支付 | Stripe、易支付、支付宝、微信、USDT，按开关启用；较新 | 成熟，用户多 | 较少 |
| 上游渠道 | 主流厂商 + 任意 OpenAI 兼容 | 最多 | 多 |
| 社区 | 小，项目较新 | 非常大 | 大 |

new-api 的上游渠道更多、支付集成更成熟、社区也大得多。AI Panel 的重点是 MIT 协议、清晰的 Go/Kratos 代码结构、严格的预付账务，以及不用人帮忙也能装好、升好的部署方式。

<p align="center">
  <img src="docs/media/hero-zh.png" alt="AI Panel：开源 Token 中转与转卖" width="880" />
</p>

<p align="center"><a href="https://github.com/ai-dashboad/ai-panel/issues">部署或接入遇到问题？联系作者，我来帮你解决。</a></p>

<p align="center"><a href="README.md">English</a> · <b>简体中文</b></p>

## 演示

<p align="center">
  ▶️ <a href="docs/media/ai-panel-promo-zh.mp4"><b>观看完整宣传片（1080p，1:03，中文旁白）</b></a> ·
  <a href="docs/media/ai-panel-promo.mp4">English (1:08)</a> ·
  🌐 <a href="https://demo.ai.dtok.io/"><b>在线体验</b></a> ·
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

---

## 快速开始

### 一条命令（Linux VPS）

```bash
# 先用 :80 的 HTTP 体验
curl -fsSL https://docs.ai.dtok.io/install.sh | sudo bash

# 生产环境：自动 HTTPS
curl -fsSL https://docs.ai.dtok.io/install.sh | sudo bash -s -- --domain panel.example.com --email you@example.com
```

缺少 Docker 时自动安装，生成密钥和随机管理员密码（只显示一次），在 Caddy 后启动网关，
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

**仅限本地开发：** 种子管理员为 `admin` / `password123`。通过 `install.sh` 安装的实例会生成随机管理员密码，只显示一次。

然后：**Providers** 添加上游密钥 · **Users & Quota** 划拨余额并设置倍率 · **API Keys** 创建密钥并复制
Claude Code / Cursor 配置 · 用它调用 `https://your-host/v1/chat/completions`。

<p align="center"><a href="https://github.com/ai-dashboad/ai-panel/stargazers"><img src="https://img.shields.io/github/stars/ai-dashboad/ai-panel?style=for-the-badge&label=%E2%AD%90%20Star%20%E5%85%B3%E6%B3%A8%E7%89%88%E6%9C%AC%E6%9B%B4%E6%96%B0&color=6366F1" alt="Star 关注版本更新" /></a></p>

## 前置说明（上线前请读）

| | 仓库 / 镜像是否已包含？ |
|:---|:---|
| 网关 + React 控制台（单个 Docker 镜像） | ✅ |
| 默认 SQLite（支持 PostgreSQL） | ✅ |
| 登录、密钥、目录、计费、充值与发货控制台 | ✅ |
| 上游 OpenAI / Anthropic / DeepSeek … 的 API 密钥 | ❌ **需要你自己在 Providers 里提供** |
| 客户余额 | ❌ **由你从模型池划拨**（或让客户付费） |
| 在线支付（Stripe、易支付、支付宝、微信、USDT） | ⚠️ 已实现并有单元测试，**尚未对真实账号验证**；上线前请先用小额真实支付测试 |
| 淘宝类自动发货回调 | ❌ 仅在路线图 |

没有上游密钥时软件也能启动，只是聊天调用会返回“没有上游密钥”（演示聊天默认关闭，需 `AI_PANEL_DEMO_CHAT=1`）。
请确认你的转卖方式符合上游服务商的条款以及当地法规。

## 这是什么

AI Panel 是一个**自托管的 Token 中转站，并自带转卖所需的全部运营能力**。应用、IDE 和 SDK 只连一个 Base URL；
后面接你已经在付费的上游。每个模型卖多少钱由你定，每个客户拿到自己的 `sk-…` 密钥和余额，你可以上架充值套餐，
并在同一个控制台里看用量和利润。

- **一个入口。** `POST /v1/chat/completions`、`/v1/messages`、`/v1/responses`、embeddings、图片、`GET /v1/models`。
  支持流式、工具调用和跨协议转换（OpenAI 客户端可以用 Anthropic 上游，反之亦然）。
- **上游密钥自备。** OpenAI、Anthropic、Google、DeepSeek、OpenRouter 以及任何 OpenAI 兼容的厂商。
  号池、冷却 / 熔断、健康检查、模型映射，首字节之前自动切换渠道，上游密钥加密存储。
  网关**不会**附赠任何免费模型额度。
- **卖价自己定。**  
  `扣费 = 模型成本 × 分组倍率 × 客户倍率`  
  支持高峰 / 低谷与缓存价格；模型池记录原始成本，客户看到的是加价后的价格。
- **每个客户独立密钥、余额与限速。** 预付余额，调用进行中会冻结额度，RPM / TPM / 并发限制，
  随时撤销，Claude Code / Cursor / Codex 配置一键下载。
- **上架充值套餐。** SKU 目录、订单和发货控制台开箱即用（手动发货）；
  在线支付渠道（Stripe、易支付、支付宝、微信 Native、USDT-TRC20 (beta)）已实现，按开关启用。
- **随处部署。** VPS 一条命令安装 (beta) 并自动 HTTPS，也支持 Coolify、纯 Docker，
  以及无外网服务器使用的**内网离线安装包**。升级带健康检查，失败自动回滚。

在线演示：**[ai.dtok.io](https://ai.dtok.io/)** · 实际交付了什么、没交付什么：[`docs/DELIVERY.md`](docs/DELIVERY.md)

## 转卖的账怎么算

| 步骤 | 示例 |
|:---|---:|
| 模型成本（原始成本，来自模型池） | `$0.0030` |
| × 分组倍率（例如“高级”分组） | `× 1.20` |
| × 客户倍率（例如分销商等级） | `× 1.50` |
| **= 客户被扣的价格** | **`$0.0054`**（+80%） |

两个倍率都是控制台里的普通设置。用量、目录价和公开的 `/pricing` 页面展示客户价格，管理侧保留原始成本。
详见 [`docs/LIMITS_AND_BILLING.md`](docs/LIMITS_AND_BILLING.md)。

## 从零开始卖 Token

| # | 步骤 | 做什么 |
|:-:|:---|:---|
| 1 | **安装** | VPS 一条命令（或离线包）。管理员密码自动生成，只显示一次。 |
| 2 | **上游** | 在 **Providers** 粘贴上游密钥，多个渠道组成号池并设置切换顺序。 |
| 3 | **价格** | 在 **Models** 选模型、设分组倍率和高峰 / 缓存价格。 |
| 4 | **客户** | 创建用户，从**模型池**划拨余额，设置每个客户的倍率。 |
| 5 | **密钥** | 客户自己创建（或由你签发）Panel 密钥，把 Base URL 和密钥填进工具里。 |
| 6 | **充值** | 上架 SKU，客户申请或支付，你在 **Delivery → Orders** 发货（或交给支付渠道）。 |
| 7 | **运营** | 看用量、消耗和告警，在控制台里升级。 |

## 平台模块

| 模块 | 作用 |
|:---|:---|
| 统一 API | OpenAI chat / responses、Anthropic messages、embeddings、图片；真实 SSE 流式；协议转换 |
| 渠道与上游 | 上游渠道、号池、健康检查、熔断、模型映射、自动切换 |
| 模型与分组 | 目录、高峰 / 低谷与缓存价、分组倍率、公开 `/pricing` 与 `/docs` |
| 用户与额度 | 划拨模型池余额、单独客户倍率、重置客户密码 |
| 密钥与接入 | 创建 / 撤销密钥、单密钥限速、Claude Code / Cursor / Codex / Gemini CLI 配置 |
| 用量与计费 | 流式与非流式都只结算一次、调用明细、低余额告警 |
| 充值与发货 | SKU、订单、手动发货、可选在线支付 |
| 登录安全 | 防暴力破解、TOTP、Passkey、扫码登录、OAuth（GitHub / Google / Discord）、邮件找回 |
| 客户沟通 | 在线客服挂件，充值到账与低余额的 Telegram / 邮件 / Webhook 通知 |
| 运维 | 演示模式、一条命令安装、离线包、控制台升级与回滚、中 / 英 / 日界面 |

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

## 文档

[部署](docs/DEPLOY.md) · [交付状态](docs/DELIVERY.md) · [计费与限速](docs/LIMITS_AND_BILLING.md) ·
[渠道](docs/CHANNELS.md) · [支付](docs/PAYMENTS.md) · [登录安全](docs/AUTH.md) ·
[升级](docs/UPGRADE.md) · [客服与通知](docs/SUPPORT.md) · [更新日志](CHANGELOG.md) · [安全策略](SECURITY.md)

## 测试

```bash
make -C backend test
cd ai-panel-web && npm run test:e2e
```

## 技术栈

<img src="https://img.shields.io/badge/Go-Kratos-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" /> <img src="https://img.shields.io/badge/React-Ant%20Design-61DAFB?style=flat-square&logo=react&logoColor=white" alt="React" /> <img src="https://img.shields.io/badge/Docker-一条命令安装-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker" />

Go · Kratos · GORM（SQLite / PostgreSQL）· React · Vite · Ant Design · Caddy · Docker · Remotion（宣传片）

## Star 历史

[![Star History Chart](https://api.star-history.com/svg?repos=ai-dashboad/ai-panel&type=Date)](https://star-history.com/#ai-dashboad/ai-panel&Date)

<p align="center"><a href="https://github.com/ai-dashboad/ai-panel/stargazers"><img src="https://img.shields.io/github/stars/ai-dashboad/ai-panel?style=for-the-badge&label=%E2%AD%90%20Star%20%E5%85%B3%E6%B3%A8%E7%89%88%E6%9C%AC%E6%9B%B4%E6%96%B0&color=6366F1" alt="Star 关注版本更新" /></a></p>

## 收录与推荐

<p align="center">
  <a href="https://webspot.app" target="_blank" rel="noopener noreferrer"><img src="https://webspot.app/featured-light.svg" alt="Featured on Webspot" height="40" /></a>
  <a href="https://aihubs.ai" target="_blank" title="AiHubs - Discover The Best AI Tools" rel="noopener"><img src="https://aihubs.ai/badge/featured-on-aihubs.svg" alt="Featured on AiHubs" height="40" /></a>
  <a href="https://fastlaunch.io" target="_blank" rel="noopener"><img src="https://fastlaunch.io/images/badges/featured-light.svg" alt="Featured on FastLaunch" height="40" /></a>
  <a href="https://www.launchvault.dev" target="_blank" title="Featured on LaunchVault" rel="noopener"><img src="https://www.launchvault.dev/images/badges/launch-vault-badge.svg" alt="Featured on LaunchVault" height="40" /></a>
  <a href="https://aihuntlist.com/tool/ai-panel" target="_blank" rel="noopener noreferrer"><img src="https://aihuntlist.com/badge-light.svg" alt="Featured on aihuntlist.com" height="40" /></a>
  <a href="https://www.direct2app.com" target="_blank" rel="noopener"><img src="https://www.direct2app.com/featured-light.svg" alt="Featured On Direct2App" height="40" /></a>
  <a href="https://startupbase.io/products/ai?utm_source=startupbase&utm_medium=badge&utm_campaign=launch-badge-light" target="_blank" rel="noopener noreferrer"><img src="https://statics.startupbase.io/site/badges/launched-on-sb.svg" alt="Launched on StartupBase" height="40" /></a>
  <a href="https://askaiforit.com/tools/ai-panel" target="_blank" rel="noopener"><img src="https://askaiforit.com/badges/badge-3.svg" alt="Listed on Ask AI For It" height="40" /></a>
  <a href="https://findyouragent.ai" target="_blank" rel="noopener"><img src="https://findyouragent.ai/embed-badge-gradient.svg" alt="FindYourAgent" height="40" /></a>
  <a href="https://unitelist.com/product/ai-panel" target="_blank" rel="noopener"><img src="https://unitelist.com/assets/images/badge.png" alt="Listed on Unite List" height="54" /></a>
  <a href="https://startupvessel.com/product/ai-panel" target="_blank" rel="noopener"><img src="https://startupvessel.com/assets/images/badge.png" alt="Listed on Startup Vessel" height="54" /></a>
  <a href="https://launchpadly.co/startup/ai-panel?ref=badge" target="_blank" rel="noopener noreferrer" data-launchpadly-badge="ai-panel" data-launchpadly-badge-variant="listed-on"><img src="https://launchpadly.co/embed/badges/startup/ai-panel.svg?variant=listed-on" alt="Launchpadly Startup Directory" width="260" height="48" style="display:block;border:0;" /></a>
  <a href="https://toolrain.com/item/ai-panel" target="_blank" rel="noopener noreferrer"><img src="https://toolrain.com/badges/badge-listed-light.svg" alt="Listed on ToolRain" style="height: 60px; width: auto;" /></a>
</p>

<p align="center">
  <a href="https://aiagentsdirectory.com/" target="_blank" rel="noopener">AI Agents Directory</a>
  · <a href="https://neeed.directory/" target="_blank" rel="noopener">Neeed Directory</a>
  · <a href="https://www.toolpilot.ai/" target="_blank" rel="noopener">Toolpilot</a>
  · <a href="https://turbo0.com/" target="_blank" rel="noopener">Turbo0</a>
  · <a href="https://dang.ai/" target="_blank" rel="noopener">Dang.ai</a>
  · <a href="https://aifordevelopers.org/" target="_blank" rel="noopener">AI for Developers</a>
  · <a href="https://fazier.com/" target="_blank" rel="noopener">Fazier</a>
  · <a href="https://startupfa.me/" target="_blank" rel="noopener">StartupFame</a>
  · <a href="https://altern.ai/" target="_blank" rel="noopener">Altern.ai</a>
  · <a href="https://openi.cn/" target="_blank" rel="noopener">OpenI AI时代</a>
  · <a href="https://deeplaunch.io/" target="_blank" rel="noopener">DeepLaunch</a>
  · <a href="https://firstlook.tools/" target="_blank" rel="noopener">FirstLook Tools</a>
  · <a href="https://dofollow.tools/" target="_blank" rel="noopener">Dofollow.Tools</a>
  · <a href="https://self-hosted.directory/" target="_blank" rel="noopener">Self-Hosted Directory</a>
  · <a href="https://showmebest.ai/" target="_blank" rel="noopener">ShowMeBest AI</a>
  · <a href="https://openhunts.com/" target="_blank" rel="noopener">OpenHunts</a>
  · <a href="https://foundrlist.com/" target="_blank" rel="noopener">FoundrList</a>
  · <a href="https://shapelessai.com/" target="_blank" rel="noopener">ShapelessAI</a>
  · <a href="https://yourhack.ai/" target="_blank" rel="noopener">YourHack.ai</a>
  · <a href="https://uno.directory/" target="_blank" rel="noopener">Uno Directory</a>
  · <a href="https://huzzler.so/" target="_blank" rel="noopener">Huzzler</a>
  · <a href="https://startuptrusted.com/" target="_blank" rel="noopener">StartupTrusted</a>
  · <a href="https://shipybara.com/" target="_blank" rel="noopener">Shipybara</a>
  · <a href="https://realisticai.io/" target="_blank" rel="noopener">Realistic AI</a>
</p>

## 许可证

基于 [MIT License](LICENSE) 发布。Copyright (c) 2026 ai-dashboad。

[LINUX DO](https://linux.do)
