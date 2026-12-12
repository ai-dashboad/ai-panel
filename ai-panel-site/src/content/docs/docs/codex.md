---
title: Connect Codex CLI
description: Run OpenAI Codex CLI against your own AI Panel endpoint.
---

Codex CLI uses the OpenAI API. Point it at AI Panel with environment variables:

```bash
export OPENAI_BASE_URL=https://YOUR_HOST/v1
export OPENAI_API_KEY=sk-YOUR_PANEL_KEY
codex
```

Pick a model that exists in your catalog (for example `gpt-4o-mini` or `gpt-4.1`).

## Custom provider in config.toml

Newer Codex CLI versions can also define a named provider. Check the Codex documentation for your version, then something like:

```toml title="~/.codex/config.toml"
model = "gpt-4.1"
model_provider = "aipanel"

[model_providers.aipanel]
name = "AI Panel"
base_url = "https://YOUR_HOST/v1"
env_key = "AI_PANEL_API_KEY"
wire_api = "chat"   # AI Panel also serves /v1/responses
```

```bash
export AI_PANEL_API_KEY=sk-YOUR_PANEL_KEY
```

:::note
AI Panel exposes `POST /v1/chat/completions` and `POST /v1/responses`. Which one a given Codex version needs depends on that version; if one `wire_api` value fails, try the other.
:::
