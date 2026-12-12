---
title: 接入 Claude Code
description: 用一份 settings.json 或两个环境变量，让 Claude Code 连到你的 AI Panel。
---

Claude Code 使用 Anthropic Messages API，AI Panel 在 `POST /v1/messages` 提供该接口。

:::note[Base URL 不带 `/v1`]
Claude Code 请填 `https://YOUR_HOST`，它会自己拼接 `/v1/messages`。OpenAI 风格的客户端则使用 `https://YOUR_HOST/v1`。
:::

## 方式 1：从控制台下载

在 **API Keys** 创建密钥后，使用一键下载：已填好你的地址和密钥的 `settings.json`、安装脚本或环境变量文件。

## 方式 2：settings.json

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

模型名必须存在于**你自己的**目录（控制台 → Models），并且能路由到你已配置的渠道。请按实际情况修改。

## 方式 3：环境变量

```bash
export ANTHROPIC_BASE_URL=https://YOUR_HOST
export ANTHROPIC_AUTH_TOKEN=sk-YOUR_PANEL_KEY
export ANTHROPIC_MODEL=claude-sonnet-4
claude
```

:::caution[请使用 ANTHROPIC_AUTH_TOKEN]
网关从 `Authorization: Bearer …` 请求头读取 Panel 密钥，`ANTHROPIC_AUTH_TOKEN` 发送的正是这种头。只发送 `x-api-key` 头的客户端会得到 `401`。
:::

## 验证

```bash
curl https://YOUR_HOST/v1/messages \
  -H "Authorization: Bearer sk-YOUR_PANEL_KEY" \
  -H "Content-Type: application/json" \
  -H "anthropic-version: 2023-06-01" \
  -d '{"model":"claude-sonnet-4","max_tokens":64,"messages":[{"role":"user","content":"ping"}]}'
```

如果这条能通但 Claude Code 不行，请检查模型名；两者都不行，见[故障排查](/zh/docs/troubleshooting/)。
