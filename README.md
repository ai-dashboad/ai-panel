# AI Panel

> Self-hosted **AI gateway and console**: one OpenAI/Anthropic-compatible endpoint, your own API keys, multi-provider routing, quota/billing, and delivery/recharge ops.

[English](#overview) · [中文简介](#中文简介) · [License](#license)

[![License: MIT](https://img.shields.io/badge/license-MIT-A78BFA?style=flat-square)](LICENSE) [![Release](https://img.shields.io/github/v/release/ai-dashboad/ai-panel?style=flat-square&color=EC4899)](https://github.com/ai-dashboad/ai-panel/releases) ![Go](https://img.shields.io/badge/Go-Kratos-00ADD8?style=flat-square&logo=go&logoColor=white) ![Vue 3](https://img.shields.io/badge/Vue-3-4FC08D?style=flat-square&logo=vuedotjs&logoColor=white) ![OpenAI-compatible](https://img.shields.io/badge/API-OpenAI--compatible-7C3AED?style=flat-square)

---

## Overview

AI Panel is a **Go (Kratos) all-in-one gateway** plus a **Vue 3** admin console. Former Java Spring Cloud modules and Cloudflare Workers were removed; see [docs/JAVA_REMOVED.md](docs/JAVA_REMOVED.md).

It sits between your apps and upstream model providers (OpenAI, Anthropic, DeepSeek, Moonshot, …) and lets you:

- expose **one compatible API** (`/v1/chat/completions`, `/v1/messages`, `/v1/embeddings`, `/v1/images/generations`, `/v1/models`, …),
- issue and revoke **your own API keys** (`sk-…`),
- manage **upstream providers** with routing / failover,
- track **usage and quota**, plus console **代充 → Delivery** (CNY SKUs, no payment gateway),
- operate a **model marketplace** UI (groups, peak/off-peak pricing, health).

## Layout

```
ai-panel/
├── backend/          # Go/Kratos API + gateway (cmd/gateway, cmd/apiserver)
├── ai-panel-ui/      # Vue 3 console
├── deploy/           # Coolify / one-click helpers
├── docs/             # Roadmap, migration, system notes
└── Dockerfile        # Multi-stage: UI + Go gateway
```

## Quick start

```bash
cp .env.example .env
make run-backend          # :8080  (or: cd backend && make run)
cd ai-panel-ui && npm run dev   # Vite → proxies /api to :8080
```

Seeded admin: `admin` / `password123` — **change immediately**.

Coolify / single container:

```bash
docker build -t ai-panel .
# or: docker compose -f docker-compose.coolify.yml up -d --build
```

Health: `GET /healthz` · Login: `POST /api/v1/auth/login` · Details: [deploy/coolify/README.md](deploy/coolify/README.md), [backend/README.md](backend/README.md).

## Response envelope

```json
{ "code": 200, "message": "Success", "data": {}, "timestamp": 0, "requestId": "" }
```

## Testing

```bash
make -C backend test
cd ai-panel-ui && npx playwright test
```

## Tech stack

| Layer | Stack |
| --- | --- |
| Backend | Go, Kratos HTTP, GORM (SQLite / MySQL) |
| Frontend | Vue 3, Vite, Pinia, Element Plus, TypeScript |
| Deploy | Docker / Coolify (`Dockerfile` → `cmd/gateway` + SPA) |

## Contributing

Issues and PRs welcome. Prefer Conventional Commits. Do **not** reintroduce Java Spring / Eureka modules.

## License

Released under the [MIT License](LICENSE). Copyright (c) 2026 ai-dashboad.

---

## 中文简介

**AI Panel** 是可私有化部署的 **企业级 AI 网关 / 控制台**。后端为 **Go/Kratos** 单体网关，前端为 **Vue 3**。原 Java 微服务与 Workers 已从仓库删除。

提供统一 OpenAI / Anthropic 兼容接入、API Key、多上游路由、配额计费、代充申请与发货、模型目录与峰谷价等能力。

```bash
cp .env.example .env
make run-backend
cd ai-panel-ui && npm run dev
```

默认管理员 `admin` / `password123`，首次登录后请立即修改。
