<p align="center">
  <strong>AI Panel</strong>
</p>

<h1 align="center">自托管 AI API 网关</h1>

<p align="center">
  <strong>给团队一个 OpenAI / Anthropic 兼容入口。</strong><br/>
  自建 <code>sk-…</code> 密钥 · 多上游路由 · 配额、计费倍率与履约运营 —— 一个控制台搞定。
</p>

<p align="center">
  <a href="https://ai.dtok.io/"><img src="https://img.shields.io/badge/live-ai.dtok.io-22c55e?style=flat-square" alt="线上" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-A78BFA?style=flat-square" alt="License" /></a>
  <img src="https://img.shields.io/badge/Go-Kratos-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/React-Ant%20Design-61DAFB?style=flat-square&logo=react&logoColor=white" alt="React" />
</p>

<p align="center">
  <sub>Docker / Coolify 单容器 · 启动后登录 → 在 Providers 粘贴<strong>上游</strong> Key → 划拨额度 → 给员工发 Panel Key</sub>
</p>

<p align="center"><a href="README.md">English</a> · <b>简体中文</b></p>

---

## 线上

<p align="center">
  <a href="docs/media/ai-panel-promo-zh.mp4"><img src="docs/media/ai-panel-demo-zh.gif" alt="AI Panel 宣传片预览" width="880" /></a>
</p>
<p align="center">
  ▶️ <a href="docs/media/ai-panel-promo-zh.mp4"><b>完整有声宣传片（约 51 秒 · 中文界面 · 晓晓旁白）</b></a> ·
  🌐 <a href="https://ai.dtok.io/"><b>在线演示</b></a> ·
  🖼 <a href="docs/media/hero.png">主视觉</a> ·
  <a href="docs/media/features.png">能力卡</a>
</p>

<p align="center">
  <a href="https://ai.dtok.io/pricing"><b>模型价格</b></a> ·
  <a href="https://ai.dtok.io/docs"><b>接入文档</b></a> ·
  <a href="https://ai.dtok.io/login"><b>控制台</b></a> ·
  <a href="docs/DELIVERY.md">实际交付说明</a>
</p>

<p align="center">
  <sub>
    自托管 · <b>上游大模型 Key 需自备</b> ·
    员工只用 Panel 的 <code>sk-…</code> ·
    支持 Claude Code / Cursor 一键配置 ·
    MIT
  </sub>
</p>

---

## 这是什么

AI Panel 是**自托管的 AI 网关 + 运营控制台**。业务与 IDE 只连**一个** Base URL；背后由你接入 OpenAI、Anthropic、DeepSeek、OpenRouter 等。员工拿 Panel 发放的密钥、分组定价、用户计费倍率和用量明细 —— 不必每人持有厂商 Key。

- **上游 Key 自备。** 真要出字，必须在 **Providers** 配置上游密钥。网关不会凭空提供免费 Claude/GPT 额度。
- **客户端一把 Panel Key。** Claude Code、Cursor、Codex、OpenAI SDK 使用 Panel 的 `sk-…` 与本站地址。控制台可下载 Claude `settings.json`、安装脚本或 Cursor 配置。
- **显示多少就扣多少。**  
  `员工扣费 = 模型成本 × 分组倍率 × 用户计费倍率`  
  用量与售价按加价后金额展示；模型池按成本记账。

演示站：**[ai.dtok.io](https://ai.dtok.io/)** · 完成度说明：[`docs/DELIVERY.md`](docs/DELIVERY.md)

---

## 已交付能力

| 模块 | 作用 |
|:---|:---|
| 统一 API | `chat/completions`、`messages`、embeddings、图像/WAND、`/v1/models` |
| API Keys | 签发/作废；Claude Code / Cursor 一键下载配置 |
| Providers | 上游渠道、Key 池、路由与故障切换 |
| 模型与分组 | 目录、峰谷/缓存价、分组倍率 |
| 用户与配额 | 从模型池划拨余额；设置用户 **billing rate**（如 2×） |
| 用量 | 余额、消费、调用记录（金额含倍率） |
| 代充 Top-up | CNY SKU 申请 → 管理员 **Delivery** 履约（**无**在线支付） |
| 公开站 | `/pricing`、`/docs` |

---

## 上线前必读（真实可交付边界）

| | 本仓库 / 镜像是否包含 |
|:---|:---|
| 网关 + React 控制台（单镜像） | ✅ |
| 默认 SQLite（可选 MySQL） | ✅ |
| 登录、密钥、目录、计费、履约控制台 | ✅ |
| 上游厂商 API Key | ❌ **需自备**，配在 Providers |
| 员工余额 | ❌ **需划拨**，来自 Model Pool |
| 支付宝 / 微信 / Stripe | ❌ 未交付，代充为人工履约 |
| 淘宝自动发货 Webhook | ❌ 仅在路线图 |

镜像启动的是**软件**。要真实补全对话，请配置上游 Key 并划拨额度。未配置时接口返回无上游 Key（除非开发环境设置 `AI_PANEL_DEMO_CHAT=1`）。

---

## 快速开始

```bash
cp .env.example .env
docker build -t ai-panel .
docker run --rm -p 8080:8080 --env-file .env ai-panel
# 打开 http://localhost:8080
```

本地开发：

```bash
make run-backend
cd ai-panel-web && npm run dev
```

默认管理员：`admin` / `password123` —— **立刻改密**。

启动后四步：Providers 加上游 Key → Users & Quota 划拨余额 → 创建 API Key 并下载客户端配置 → 用该 Key 调 `/v1/chat/completions`。

---

## 许可证

[MIT License](LICENSE)。Copyright (c) 2026 ai-dashboad.
