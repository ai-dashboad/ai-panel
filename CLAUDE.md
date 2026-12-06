# AI Panel - Project Guide

## Overview

Self-hosted AI API gateway + console: one OpenAI/Anthropic-compatible endpoint, BYOK upstream providers, Panel-issued keys, groups/billing rate, delivery top-up. Honest delivery status: `docs/DELIVERY.md`.

## Architecture (Go / Kratos)

```
ai-panel/
├── backend/                 # Kratos Go API
│   ├── cmd/gateway          # Coolify / SPA+API entry
│   ├── cmd/apiserver        # API-only entry (:8080)
│   ├── app/{user,key,model,billing,channel,dispatch,delivery,recharge,…}
│   ├── internal/data        # GORM models + seed
│   └── pkg/                 # R envelope, JWT, middleware
├── ai-panel-web/            # React + Ant Design frontend
├── Dockerfile               # UI + gateway image
└── docs/
```

Java Spring Cloud modules and Cloudflare Workers are **deleted** from the tree (see `docs/JAVA_REMOVED.md`).

## Local Development

```bash
# API
make run-backend
# or: cd backend && make run

# UI (proxies /api → :8080)
cd ai-panel-web && npm run dev
```

Seeded admin: `admin` / `password123`

## Response format

```json
{ "code": 200, "message": "Success", "data": {}, "timestamp": 0, "requestId": "" }
```

## Testing

```bash
make -C backend test
cd ai-panel-web && npm run test:e2e
```
