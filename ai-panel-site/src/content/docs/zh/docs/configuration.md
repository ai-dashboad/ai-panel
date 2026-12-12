---
title: 配置
description: AI Panel 网关的环境变量、端口、数据卷与数据库选项。
---

网关通过环境变量配置。渠道密钥、模型、分组、用户和支付设置**不是**环境变量，它们存放在数据库中，通过控制台管理。

## 核心

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `JWT_SECRET` | 开发占位值 | **生产环境必须设置。**用于签发控制台登录令牌。至少 32 个随机字节（`openssl rand -base64 48`）。内置的回退值是公开的，切勿在未设置时运行。 |
| `HTTP_ADDR` | `:8080` | 监听地址。 |
| `WEB_ROOT` | `/app/web` | 构建好的控制台 UI 目录（镜像里已设置）。 |
| `DATABASE_DRIVER` | `sqlite`（镜像） | `sqlite` 或 `mysql`。 |
| `DATABASE_DSN` | `file:/data/ai_panel.db?cache=shared&_fk=1`（镜像） | MySQL：`user:pass@tcp(host:3306)/ai_panel?charset=utf8mb4&parseTime=True&loc=Local`。 |

:::caution
设置了 `DATABASE_DSN` 却没设置 `DATABASE_DRIVER` 时，网关会假定为 **MySQL**。请两个都设置。
:::

## 首次启动与管理员账号

| 变量 | 说明 |
| --- | --- |
| `AI_PANEL_ADMIN_PASSWORD` | 种子管理员 `admin` 的密码，**仅在数据库为空时读取**。未设置时会使用公开的默认密码并打印醒目警告 —— 请务必设置。安装脚本会生成该值，并在首次成功启动后从 `.env` 中移除。 |
| `AI_PANEL_NEW_PASSWORD` | 供 `gateway admin-reset-password`（以及 `ai-panel passwd`）使用，指定新密码而不是随机生成。 |

在运行中的容器里重置密码：

```bash
docker exec -u 10001 ai-panel-gateway /app/gateway admin-reset-password --user admin
# 随机密码只打印一次；也可设置 AI_PANEL_NEW_PASSWORD 自行指定
```

## 演示开关（生产环境请保持关闭）

| 变量 | 镜像默认值 | 说明 |
| --- | --- | --- |
| `AI_PANEL_DEMO_SEED` | `0` | `1` 会写入示例数据（宣传用的演示数据）。仅限公开演示站。 |
| `AI_PANEL_DEMO_CHAT` | `0` | `1` 时没有上游密钥也会返回预置回复。真实环境切勿开启。 |
| `AI_PANEL_MODE` | 未设置 | `demo` 会把实例变成只读、自动重置的展示站，并禁用控制台升级。托管演示站使用。 |
| `AI_PANEL_DEMO_RESET_HOURS` | `6` | 仅演示模式。两次重新写入示例数据的间隔（小时），`0` 关闭定时。 |

## 更新

| 变量 | 说明 |
| --- | --- |
| `AI_PANEL_UPDATE_CHECK` | `0` / `false` 关闭 GitHub 发布版本检查（同时也就没有控制台内的更新提示）。 |
| `AI_PANEL_UPDATE_REPO` | 要检查的 `owner/repo`，默认 `ai-dashboad/ai-panel`。 |
| `WATCHTOWER_HTTP_API_URL`、`WATCHTOWER_HTTP_API_TOKEN` | 指向 Watchtower 的 HTTP API，以启用控制台的 **Upgrade now** 按钮。由安装脚本自动设置。 |

参见[升级](/zh/docs/upgrading/)。

## 支付

支付渠道在控制台（管理员支付设置）里配置，不使用环境变量。网关位于多层代理之后时，可选设置：

| 变量 | 说明 |
| --- | --- |
| `PAYMENT_PUBLIC_BASE_URL`（或 `PUBLIC_BASE_URL`） | 对外可达的源地址，用于生成回调与返回地址（无法从请求头推断时使用）。 |

参见[充值与支付](/zh/docs/payments/)。

## 可观测性（可选）

未设置端点时不会导出 OpenTelemetry。

| 变量 | 说明 |
| --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | OTLP 采集器地址。 |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | 例如 `grpc`。 |
| `OTEL_SERVICE_NAME` | 服务名。 |
| `OTEL_TRACES_SAMPLER_ARG` | 链路采样比例，例如 `0.15`。 |
| `OTEL_DEPLOYMENT_ENVIRONMENT` | 资源属性。 |

## 安装脚本管理的变量

安装脚本会写入 `/opt/ai-panel/.env`，它们配置的是 compose 栈本身，而非网关：

`AI_PANEL_IMAGE`、`AI_PANEL_VERSION`、`AI_PANEL_CHANNEL`、`AI_PANEL_DOMAIN`、`AI_PANEL_ACME_EMAIL`、`AI_PANEL_HTTP_PORT`、`AI_PANEL_WATCHTOWER`、`AI_PANEL_UPDATE_INTERVAL`（秒，默认 `21600`）。

## 端口、数据卷与健康检查

- **端口** `8080`（API + 控制台）。
- **数据卷** `/data` —— SQLite 数据库，请备份（[备份与恢复](/zh/docs/backup-restore/)）。
- **健康检查** `GET /healthz` 返回 `ok`。
- 镜像以非特权用户（uid `10001`）运行网关。
- **版本**：`docker exec ai-panel-gateway /app/gateway version`。

## MySQL（可选）

```bash
DATABASE_DRIVER=mysql
DATABASE_DSN='ai:secret@tcp(mysql:3306)/ai_panel?charset=utf8mb4&parseTime=True&loc=Local'
```

仓库里的 `docker-compose.prod.yml` 带有可选的 `mysql` profile。SQLite 是默认且经过最充分验证的路径。

:::note
仓库的 `.env.example` 还列出了 `OPENAI_API_KEY`、`ANTHROPIC_API_KEY` 等变量，网关并不会读取它们；上游密钥请在 **Providers** 中添加。
:::
