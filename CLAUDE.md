# AI Panel - Project Guide

## Overview

Self-hosted enterprise AI gateway: OpenAI-compatible API, multi-provider routing, API keys, groups/pricing, billing.

## Architecture (Go / Kratos)

```
ai-panel/
├── backend/                 # Kratos Go API (replaces all Java services)
│   ├── cmd/apiserver        # HTTP entry (:8080)
│   ├── app/{user,key,model,billing,channel,dispatch}
│   ├── internal/data        # GORM models + seed
│   └── pkg/                 # R envelope, JWT, middleware
├── ai-panel-ui/             # Vue 3 frontend
└── docs/
```

Java Spring Cloud modules and Cloudflare Workers have been **removed**.

## Local Development

```bash
# API
make run-backend
# or: cd backend && make run

# UI (proxies /api → :8080)
cd ai-panel-ui && npm run dev
```

Seeded admin: `admin` / `password123`

## Response format

```json
{ "code": 200, "message": "Success", "data": {}, "timestamp": 0, "requestId": "" }
```

## Testing

```bash
make -C backend test
cd ai-panel-ui && npx playwright test
```
