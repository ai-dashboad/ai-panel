---
title: 故障排查
description: 常见错误：无上游密钥、401、额度不足、流式卡顿、HTTPS 与登录问题。
---

## 先看错误响应体

网关错误以 JSON 信封返回。HTTP 状态码并不总是全部信息，请查看 `code` 与 `message`：

```json
{ "code": 4102, "message": "valid API key required", "data": null, "timestamp": 1797054016000 }
```

| `code` | 含义 | 处理 |
| --- | --- | --- |
| `400` | 请求有误，如 `model required` | 请求体中带上 `model`。 |
| `401` / `4102` | Panel 密钥缺失或无效 | 用 **API Keys** 里的密钥发送 `Authorization: Bearer sk-…`，并确认其已启用。 |
| `403` | 无权限 | 用户没有权限，或该模型不被允许。 |
| `4001` / `4002` | 模型不存在 / 不可用 | 模型不在目录里、已被禁用，或没有渠道提供。对照 `GET /v1/models`。 |
| `4201` | 额度不足 | 在 **Users & Quota** 给用户划拨余额。 |
| `503` / “No upstream key available” | 没有可用的上游密钥 | 在 **Providers** 添加上游密钥并启用该渠道。 |

## 常见现象

**一切请求都返回 “No upstream key available”。**全新安装属正常。添加渠道密钥 —— 见[渠道与 BYOK](/zh/docs/providers/)。

**Claude Code 返回 401。**请用 `ANTHROPIC_AUTH_TOKEN`（发送 `Authorization: Bearer`）。`ANTHROPIC_BASE_URL` 末尾不带 `/v1`。

**OpenAI SDK 报 404。**`base_url` **必须**以 `/v1` 结尾。

**流式输出卡住或一次性返回。**代理在缓冲。Caddy 用 `flush_interval -1`；nginx 用 `proxy_buffering off;`，并调大读取超时（网关自身的请求超时为 120 秒）。

**登录页能打开，但重启后无法登录。**`JWT_SECRET` 变了（或未设置时回退值不同），旧密钥签发的会话失效。重新登录，并保持密钥稳定。

**忘记管理员密码。**

```bash
ai-panel passwd            # 打印一次新的随机密码
# 或：docker exec -u 10001 ai-panel-gateway /app/gateway admin-reset-password --user admin
```

**HTTPS 证书没签下来。**域名必须解析到服务器，80/443 要对公网开放；Caddy 会自动重试。`ai-panel logs caddy` 可看到原因。

**容器 unhealthy。**`ai-panel logs gateway`。常见原因：`DATABASE_DSN` 与驱动不匹配、`/data` 卷不可写、端口冲突。

**SQLite 出现 “database is locked” 之类。**一个 SQLite 文件只能对应一个网关实例。多实例请改用 MySQL。

**真实安装里出现了演示数据。**`AI_PANEL_DEMO_SEED` 曾为 `1`。请设为 `0` 并删除示例用户；已写入的演示数据不会自动清除。

**控制台提示有更新，点 Upgrade now 没反应。**Watchtower API 未配置（例如不是通过安装脚本部署）。请手动升级 —— 见[升级](/zh/docs/upgrading/)。

## 仍然解决不了？

收集 `ai-panel version`、`ai-panel status` 与 `ai-panel logs gateway` 的最后 100 行（去掉密钥），然后提交 [issue](https://github.com/ai-dashboad/ai-panel/issues)。
