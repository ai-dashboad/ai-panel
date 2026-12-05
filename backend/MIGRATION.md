# Java → Go/Kratos Full Rewrite

## What was replaced

| Java module | Go package |
|---|---|
| ai-panel-eureka | removed (no registry needed for all-in-one; add Nacos later if split) |
| ai-panel-gateway | `cmd/apiserver` entry + middleware |
| ai-panel-user | `app/user` |
| ai-panel-key | `app/key` |
| ai-panel-model / dispatch model APIs | `app/model` |
| ai-panel-billing | `app/billing` |
| ai-panel-channel | `app/channel` + `app/dispatch` chat |
| ai-panel-dispatch | `app/dispatch` |
| ai-panel-analytics | deferred (usage mock / billing records cover UI) |
| workers/* | logic ported; Workers optional/deleted |

## API compatibility

- Envelope `{ code, message, data, timestamp, requestId }` with `code=200` success
- Paths under `/api/v1/*` unchanged for UI
- OpenAI-compatible `POST /v1/chat/completions`

## Next hardening (optional)

1. Split `cmd/apiserver` into per-service binaries + Kratos registry
2. Add protobuf `api/**/*.proto` and generate HTTP/gRPC bindings
3. Wire DI per service

Demo chat is **off by default**; set `AI_PANEL_DEMO_CHAT=1` only for local smoke without upstream keys. See [docs/DELIVERY.md](../docs/DELIVERY.md).
