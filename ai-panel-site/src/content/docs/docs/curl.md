---
title: curl examples
description: Raw HTTP examples for chat completions, Anthropic messages, models, embeddings and images.
---

Set once:

```bash
export HOST=https://YOUR_HOST
export KEY=sk-YOUR_PANEL_KEY
```

## Chat completions (OpenAI style)

```bash
curl $HOST/v1/chat/completions \
  -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"Hello"}]}'
```

Streaming: add `"stream": true` and `curl -N`.

## Messages (Anthropic style)

```bash
curl $HOST/v1/messages \
  -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/json" \
  -H "anthropic-version: 2023-06-01" \
  -d '{"model":"claude-sonnet-4","max_tokens":256,"messages":[{"role":"user","content":"Hello"}]}'
```

Token counting: `POST /v1/messages/count_tokens`.

## Responses API

```bash
curl $HOST/v1/responses \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","input":"Hello"}'
```

## Models

```bash
curl $HOST/v1/models
```

Lists the enabled models in your catalog.

## Embeddings

```bash
curl $HOST/v1/embeddings \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"text-embedding-3-small","input":"hello"}'
```

## Images

```bash
curl $HOST/v1/images/generations \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"YOUR_IMAGE_MODEL","prompt":"a calm lakeside cabin at dusk","size":"1024x1024"}'
```

Image / video models that use the WAND protocol are reachable under `/v1/wand/*`.

## Reading errors

Some failures (missing `model`, insufficient balance, no upstream key) are returned as a Panel-style JSON envelope rather than a provider error. Always read the body:

```json
{ "code": 4002, "message": "No upstream key available — configure Providers API keys", "data": null }
```

See [Troubleshooting](/docs/troubleshooting/).
