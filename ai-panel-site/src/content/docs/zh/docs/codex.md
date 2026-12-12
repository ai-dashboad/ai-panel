---
title: 接入 Codex CLI
description: 让 OpenAI Codex CLI 连到你自己的 AI Panel 端点。
---

Codex CLI 使用 OpenAI API。用环境变量把它指向 AI Panel：

```bash
export OPENAI_BASE_URL=https://YOUR_HOST/v1
export OPENAI_API_KEY=sk-YOUR_PANEL_KEY
codex
```

模型请选择你目录中存在的名称（例如 `gpt-4o-mini` 或 `gpt-4.1`）。

## 在 config.toml 中自定义 provider

较新的 Codex CLI 版本还支持命名 provider。请先查阅你所用版本的 Codex 文档，大致如下：

```toml title="~/.codex/config.toml"
model = "gpt-4.1"
model_provider = "aipanel"

[model_providers.aipanel]
name = "AI Panel"
base_url = "https://YOUR_HOST/v1"
env_key = "AI_PANEL_API_KEY"
wire_api = "chat"   # AI Panel 同时提供 /v1/responses
```

```bash
export AI_PANEL_API_KEY=sk-YOUR_PANEL_KEY
```

:::note
AI Panel 提供 `POST /v1/chat/completions` 与 `POST /v1/responses`。具体哪个适用取决于 Codex 的版本；一个 `wire_api` 值不行时，请试另一个。
:::
