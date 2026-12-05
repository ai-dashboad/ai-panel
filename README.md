# AI Panel

> Self-hosted **AI gateway and console**: one OpenAI/Anthropic-compatible endpoint, your own API keys, multi-provider routing, quota/billing, and delivery/recharge ops.

[English](#overview) · [中文简介](#中文简介) · [License](#license)

[![License: MIT](https://img.shields.io/badge/license-MIT-A78BFA?style=flat-square)](LICENSE) [![Release](https://img.shields.io/github/v/release/ai-dashboad/ai-panel?style=flat-square&color=EC4899)](https://github.com/ai-dashboad/ai-panel/releases) ![Go](https://img.shields.io/badge/Go-Kratos-00ADD8?style=flat-square&logo=go&logoColor=white) ![React](https://img.shields.io/badge/React-Ant%20Design-61DAFB?style=flat-square&logo=react&logoColor=white) ![OpenAI-compatible](https://img.shields.io/badge/API-OpenAI--compatible-7C3AED?style=flat-square)

---

## Overview

AI Panel is a **Go (Kratos) all-in-one gateway** plus a **React (Ant Design)** admin console. Former Java Spring Cloud modules and Cloudflare Workers were removed; see [docs/JAVA_REMOVED.md](docs/JAVA_REMOVED.md).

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
├── ai-panel-web/     # React + Ant Design console
├── deploy/           # Coolify / one-click helpers
├── docs/             # Roadmap, migration, system notes
└── Dockerfile        # Multi-stage: UI + Go gateway
```

## Quick start

```bash
cp .env.example .env
make run-backend          # :8080  (or: cd backend && make run)
cd ai-panel-web && npm run dev   # Vite → proxies /api to :8080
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

## Delivery status

See **[docs/DELIVERY.md](docs/DELIVERY.md)** for actual completion vs go-live ops (upstream keys + quota required for real LLM traffic). Production does **not** enable demo chat unless `AI_PANEL_DEMO_CHAT=1`.

## Testing

```bash
make -C backend test
cd ai-panel-web && npm run test:e2e
```

## Tech stack

| Layer | Stack |
| --- | --- |
| Backend | Go, Kratos HTTP, GORM (SQLite / MySQL) |
| Frontend | React, Vite, Zustand, Ant Design, TypeScript |
| Deploy | Docker / Coolify (`Dockerfile` → `cmd/gateway` + SPA) |

## Contributing

Issues and PRs welcome. Prefer Conventional Commits. Do **not** reintroduce Java Spring / Eureka modules.

## License

Released under the [MIT License](LICENSE). Copyright (c) 2026 ai-dashboad.
