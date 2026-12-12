---
title: curl 示例
description: chat completions、Anthropic messages、models、embeddings 与图像的原始 HTTP 示例。
---

先设置：

```bash
export HOST=https://YOUR_HOST
export KEY=sk-YOUR_PANEL_KEY
```

## Chat completions（OpenAI 风格）

```bash
curl $HOST/v1/chat/completions \
  -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"你好"}]}'
```

流式：加上 `"stream": true` 并使用 `curl -N`。

## Messages（Anthropic 风格）

```bash
curl $HOST/v1/messages \
  -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/json" \
  -H "anthropic-version: 2023-06-01" \
  -d '{"model":"claude-sonnet-4","max_tokens":256,"messages":[{"role":"user","content":"你好"}]}'
```

token 计数：`POST /v1/messages/count_tokens`。

## Responses API

```bash
curl $HOST/v1/responses \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","input":"你好"}'
```

## 模型列表

```bash
curl $HOST/v1/models
```

返回目录中已启用的模型。

## Embeddings

```bash
curl $HOST/v1/embeddings \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"text-embedding-3-small","input":"hello"}'
```

## 图像

```bash
curl $HOST/v1/images/generations \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"YOUR_IMAGE_MODEL","prompt":"a calm lakeside cabin at dusk","size":"1024x1024"}'
```

使用 WAND 协议的图像 / 视频模型通过 `/v1/wand/*` 访问。

## 读懂错误

有些失败（缺少 `model`、余额不足、没有上游密钥）以 Panel 风格的 JSON 信封返回，而不是服务商原始错误。请务必看响应体：

```json
{ "code": 4002, "message": "No upstream key available — configure Providers API keys", "data": null }
```

见[故障排查](/zh/docs/troubleshooting/)。
