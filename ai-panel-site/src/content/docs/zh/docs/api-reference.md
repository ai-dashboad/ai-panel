---
title: API 参考（概览）
description: 网关端点、控制台 API 分组、鉴权方式与响应信封。
---

这是一张路线图，不是完整的 OpenAPI 规范。以 `backend/app/*/service` 中的路由注册为准。

## 两种凭据

| 接口面 | 凭据 | 使用者 |
| --- | --- | --- |
| 网关 `/v1/*` | `Authorization: Bearer` 中的 **Panel API 密钥** `sk-…` | Claude Code、Cursor、各 SDK、你的应用 |
| 控制台 API `/api/v1/*` | 来自 `POST /api/v1/auth/login` 的 **JWT**，以 `Authorization: Bearer <jwt>` 发送 | Web 控制台与管理脚本 |

## 响应信封

控制台 API 响应（以及网关错误）使用：

```json
{ "code": 200, "message": "Success", "data": {}, "timestamp": 0, "requestId": "" }
```

`code: 200` 表示成功。部分控制台接口会以 HTTP `200` 加非 200 的 `code` 报告失败，请始终检查 `code`。`/v1/*` 的成功响应则原样返回服务商风格的响应体。

## 网关（Panel 密钥）

| 方法与路径 | 作用 |
| --- | --- |
| `POST /v1/chat/completions` | OpenAI chat completions（支持流式） |
| `POST /v1/responses` | OpenAI Responses API |
| `POST /v1/completions` | 旧版 completions |
| `POST /v1/messages` | Anthropic Messages |
| `POST /v1/messages/count_tokens` | Anthropic token 计数 |
| `POST /v1/embeddings` | Embeddings |
| `POST /v1/images/generations` | 图像生成 |
| `POST /v1/wand/{path…}` | 使用 WAND 协议的图像 / 视频模型 |
| `GET /v1/models` | 已启用的模型 |
| `GET /healthz` | 存活检查（`ok`） |

同样的处理器也挂载在 `/api/v1/…` 下（例如 `/api/v1/chat/completions`）。

## 控制台 API 分组

| 前缀 | 内容 |
| --- | --- |
| `/api/v1/auth/*` | `login`、`logout`、`register` |
| `/api/v1/users/me`、`/api/v1/users/me/password` | 个人资料与密码 |
| `/api/v1/keys` | 列表、创建、更新、重新生成、删除 Panel 密钥 |
| `/api/v1/models`、`/api/v1/model-groups` | 目录与分组（价格倍率） |
| `/api/v1/providers`、`/api/v1/providers/keys` | 渠道、密钥池、预设、发现模型、健康状态 |
| `/api/v1/routing/mode` | 读取 / 设置路由模式 |
| `/api/v1/billing/*` | 余额、记录、用量汇总 |
| `/api/v1/recharge/*` | 充值 SKU 与订单 |
| `/api/v1/payment/*` | 在线支付订单与服务商回调（配置适配器后） |
| `/api/v1/mcp`、`/skills`、`/prompts`、`/sessions` | MCP、Skills、Prompts、会话 |
| `/api/v1/admin/users` | 用户列表 / 创建；`PUT …/{id}/role`、`…/status`、`…/billing-rate` |
| `/api/v1/admin/pool`、`/admin/quota/*` | 模型池、充值、划拨、流水 |
| `/api/v1/admin/alerts` | 告警配置、事件、立即检查 |
| `/api/v1/admin/platforms`、`/admin/skus`、`/admin/orders` | 履约流程 |
| `/api/v1/system/version` | 当前版本与更新信息 |

## 业务码

`200` 成功 · `400` 参数错误 · `401` 未授权 · `403` 禁止 · `404` 不存在 · `409` 冲突 · `500` 内部错误 · `503` 不可用 · `4001` 模型不存在 · `4002` 模型不可用 · `4101` 密钥数量达上限 · `4102` 密钥无效 · `4201` 额度不足。

## 示例：登录并列出密钥

```bash
TOKEN=$(curl -s https://YOUR_HOST/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"usernameOrEmail":"admin","password":"YOUR_PASSWORD"}' | jq -r .data.token)

curl -s https://YOUR_HOST/api/v1/keys -H "Authorization: Bearer $TOKEN"
```

:::note
控制台 API 的字段名可能随版本演进。日常操作请优先使用控制台界面；若要对 `/api/v1/*` 写脚本，请固定版本。
:::
