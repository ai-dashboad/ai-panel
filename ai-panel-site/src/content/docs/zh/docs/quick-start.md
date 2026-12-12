---
title: 快速上手
description: 在 Linux 服务器上安装 AI Panel，添加上游密钥，签发 Panel 密钥并完成第一次调用。
---

在一台全新的 Linux VPS 上、域名已解析到它的情况下，大约需要五分钟。还没有域名？可以去掉 `--domain`，用服务器 IP 走 HTTP 先体验。

## 1. 安装

```bash
curl -fsSL https://docs.ai.dtok.io/install.sh | bash -s -- --domain ai.example.com --email you@example.com
```

安装脚本是幂等的，它会：

- 在缺少 Docker 和 compose 插件时自动安装（加 `--no-docker-install` 可禁止）；
- 写入 `/opt/ai-panel/{.env,docker-compose.yml,Caddyfile}`，包含随机的 `JWT_SECRET` 和随机的首次启动管理员密码；
- 在 **Caddy** 后启动网关（指定 `--domain` 时自动通过 Let's Encrypt 签发 HTTPS），并默认同时安装用于升级的 **Watchtower**（`--no-watchtower` 可关闭）；
- 安装辅助命令 `ai-panel`，用于查看状态、日志、升级、备份、恢复和重置密码。

:::tip[先看再跑]
把脚本直接管道给 shell 是一种信任决定。可以先检查：`curl -fsSL https://docs.ai.dtok.io/install.sh | less`。用 `--dry-run` 只打印所有动作而不做任何更改。
:::

结束时它会打印访问地址、用户名 `admin` 和**仅显示一次的随机密码**，请立即保存。之后可用 `ai-panel passwd` 重置。

<details>
<summary>更喜欢手写 Docker Compose？</summary>

参见[部署](/zh/docs/deploy/#方式-b自己写-docker-compose)。简版：

```bash
mkdir ai-panel && cd ai-panel
cat > .env <<EOF
JWT_SECRET=$(openssl rand -base64 48 | tr -d '\n')
AI_PANEL_ADMIN_PASSWORD=$(openssl rand -base64 18 | tr -d '\n')
EOF
# 保存部署页里的 docker-compose.yml，然后：
docker compose up -d
```

</details>

## 2. 登录并添加上游密钥

打开你的地址，用 `admin` 登录。首次登录可能会先进入一个简短的**初始化**页面，继续进入控制台即可。

1. 进入 **Providers**。
2. 添加（或启用）OpenAI、Anthropic、DeepSeek 等渠道，粘贴你的**上游 API 密钥**。该密钥只保存在你的服务器上。
3. 在 **Models** 中确认需要的模型已出现并启用。

没有上游密钥时，补全请求会返回 `No upstream key available — configure Providers API keys`。全新安装出现这个是正常的。

## 3. 划拨额度

**模型池（Model Pool）**是你可发放的预算。打开 **Users & Quota**（管理员），选择用户（或你自己）并划拨余额。也可以顺便设置该用户的**计费倍率**（例如 `1.5`）。详见[用户、密钥与计费](/zh/docs/users-keys-billing/)。

## 4. 创建 Panel 密钥

进入 **API Keys → 创建**，复制 `sk-…` 密钥。控制台还可以为该密钥下载 Claude Code 的 `settings.json`、安装脚本或 Cursor 配置片段。

## 5. 发起调用

```bash
curl https://ai.example.com/v1/chat/completions \
  -H "Authorization: Bearer sk-YOUR_PANEL_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"你好"}]}'
```

回到控制台的 **Usage**：这次调用、token 数与扣费金额都会出现在那里。

## 接下来

- 接入工具：[Claude Code](/zh/docs/claude-code/)、[Cursor](/zh/docs/cursor/)、[Codex CLI](/zh/docs/codex/)、[OpenAI SDK](/zh/docs/openai-sdk/)。
- 加固：[安全加固清单](/zh/docs/security/)。
- 长期运行：[升级](/zh/docs/upgrading/)与[备份与恢复](/zh/docs/backup-restore/)。
