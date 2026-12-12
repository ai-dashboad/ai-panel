---
title: Connect Claude Code
description: Point Claude Code at your AI Panel with one settings.json or two environment variables.
---

Claude Code speaks the Anthropic Messages API. AI Panel serves it at `POST /v1/messages`.

:::note[Base URL has no `/v1`]
For Claude Code use `https://YOUR_HOST` — Claude Code appends `/v1/messages` itself. OpenAI-style clients use `https://YOUR_HOST/v1`.
:::

## Option 1: download from the console

In **API Keys**, create a key and use the one-click download: a ready `settings.json`, an install script, or an env file already filled with your host and key.

## Option 2: settings.json

```json title="~/.claude/settings.json"
{
  "env": {
    "ANTHROPIC_BASE_URL": "https://YOUR_HOST",
    "ANTHROPIC_AUTH_TOKEN": "sk-YOUR_PANEL_KEY",
    "ANTHROPIC_MODEL": "claude-sonnet-4",
    "ANTHROPIC_DEFAULT_OPUS_MODEL": "claude-opus-4",
    "ANTHROPIC_DEFAULT_SONNET_MODEL": "claude-sonnet-4",
    "ANTHROPIC_DEFAULT_HAIKU_MODEL": "claude-3-5-haiku-20241022",
    "CLAUDE_CODE_SUBAGENT_MODEL": "claude-sonnet-4"
  }
}
```

The model names must exist in **your** catalog (console → Models) and be routable to a provider you have configured. Edit them to match.

## Option 3: environment variables

```bash
export ANTHROPIC_BASE_URL=https://YOUR_HOST
export ANTHROPIC_AUTH_TOKEN=sk-YOUR_PANEL_KEY
export ANTHROPIC_MODEL=claude-sonnet-4
claude
```

:::caution[Use ANTHROPIC_AUTH_TOKEN]
The gateway reads the Panel key from the `Authorization: Bearer …` header. `ANTHROPIC_AUTH_TOKEN` sends exactly that. A client configured to send only an `x-api-key` header will get `401`.
:::

## Verify

```bash
curl https://YOUR_HOST/v1/messages \
  -H "Authorization: Bearer sk-YOUR_PANEL_KEY" \
  -H "Content-Type: application/json" \
  -H "anthropic-version: 2023-06-01" \
  -d '{"model":"claude-sonnet-4","max_tokens":64,"messages":[{"role":"user","content":"ping"}]}'
```

If this works but Claude Code does not, check the model names. If neither works, see [Troubleshooting](/docs/troubleshooting/).
