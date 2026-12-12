---
title: 部署
description: 一键 VPS 安装脚本、手写 Docker Compose、前置 Caddy 或 nginx、Coolify 以及源码构建。
---

AI Panel 是单个容器：Go 网关同时托管构建好的 React 控制台。状态默认存放在 `/data` 下的 SQLite（可选 MySQL）。端口 **8080**，健康检查 `GET /healthz`。

| 方式 | 适合 | HTTPS | 自动升级 |
| --- | --- | --- | --- |
| [A. 安装脚本](#方式-a一键安装脚本) | 全新 VPS，最快 | Caddy + Let's Encrypt | Watchtower（可选） |
| [B. 自己的 Compose](#方式-b自己写-docker-compose) | 已有反向代理 | 自行处理 | 自行处理 |
| [C. 反向代理片段](#方式-c前置反向代理) | 自己维护 Caddy / nginx | 自行处理 | 自行处理 |
| [D. Coolify](#方式-dcoolify) | 使用 Coolify | Coolify | Coolify |
| [E. 源码构建](#方式-e源码构建) | 二次开发 | 自行处理 | 手动 |

## 环境要求

- `amd64` 或 `arm64` 的 Linux，带 Docker Engine 与 compose 插件（安装脚本可代为安装 Docker）。
- 使用安装脚本的 HTTPS 方案需开放 **80** 与 **443** 端口，并已把域名的 `A`/`AAAA` 记录指向服务器。
- 小型 VPS 即可起步。网关是单个 Go 进程，请按流量配置资源，并留意 SQLite 文件所在磁盘。

## 方式 A：一键安装脚本

```bash
curl -fsSL https://docs.ai.dtok.io/install.sh | bash -s -- \
  --domain ai.example.com --email you@example.com
```

| 参数 | 含义 |
| --- | --- |
| `--domain <host>` | 启用 HTTPS（Caddy + Let's Encrypt）。不指定则在 `--port`（默认 80）上提供 HTTP。 |
| `--email <addr>` | ACME 联系邮箱。 |
| `--dir <path>` | 安装目录（默认 `/opt/ai-panel`）。 |
| `--channel latest\|stable` | `latest` 跟随最新发布；`stable` 固定在当前 `X.Y` 版本线（只升补丁）。 |
| `--version <tag>` | 固定到某个镜像标签，优先于 `--channel`。 |
| `--port <n>` | 未指定域名时的 HTTP 端口。 |
| `--no-watchtower` | 不安装自动升级。 |
| `--dry-run` | 只打印动作，不做更改。 |
| `--uninstall [--purge]` | 移除容器（加 `--purge` 同时删除数据库与安装目录）。 |

重复运行安装脚本会原地升级或重新配置，不会覆盖 `.env` 中已有的密钥，也不会动数据卷。

`/opt/ai-panel` 下的内容：

```text
.env                  # 密钥与设置（chmod 600）
docker-compose.yml    # gateway + caddy（+ watchtower）
Caddyfile
backups/              # 由 `ai-panel backup` 写入
```

自定义内容请放在 `docker-compose.override.yml`；直接改生成的 `docker-compose.yml` 会在重跑时被覆盖。

辅助命令：

```bash
ai-panel status | logs [service] | version | upgrade | backup | restore <file> | restart | passwd [user] | uninstall
```

## 方式 B：自己写 Docker Compose

```yaml title="docker-compose.yml"
name: ai-panel
services:
  gateway:
    image: ghcr.io/ai-dashboad/ai-panel:latest
    container_name: ai-panel-gateway
    restart: unless-stopped
    ports:
      - "127.0.0.1:8080:8080"   # 仅暴露给你的反向代理
    environment:
      HTTP_ADDR: ":8080"
      JWT_SECRET: ${JWT_SECRET:?请在 .env 中设置 JWT_SECRET}
      AI_PANEL_ADMIN_PASSWORD: ${AI_PANEL_ADMIN_PASSWORD:-}
      DATABASE_DRIVER: sqlite
      DATABASE_DSN: file:/data/ai_panel.db?cache=shared&_fk=1
      AI_PANEL_DEMO_SEED: "0"
      AI_PANEL_DEMO_CHAT: "0"
    volumes:
      - gateway_data:/data
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/healthz"]
      interval: 15s
      timeout: 5s
      retries: 5
volumes:
  gateway_data:
```

```bash title=".env"
JWT_SECRET=<openssl rand -base64 48 的输出>
AI_PANEL_ADMIN_PASSWORD=<首次启动用的强管理员密码>
```

```bash
docker compose up -d
curl -fsS http://127.0.0.1:8080/healthz   # -> ok
```

:::caution
只设置 `DATABASE_DSN` 而不设置 `DATABASE_DRIVER` 时，会被当作 **MySQL**。使用 SQLite DSN 时请同时设置 `DATABASE_DRIVER=sqlite`。
:::

## 方式 C：前置反向代理

无论用哪种代理，都**不能缓冲流式响应**（对话补全使用 SSE），并要允许较长的请求。

**Caddy**

```text title="Caddyfile"
ai.example.com {
	reverse_proxy 127.0.0.1:8080 {
		flush_interval -1
	}
}
```

**nginx**

```nginx title="/etc/nginx/conf.d/ai-panel.conf"
server {
    listen 443 ssl http2;
    server_name ai.example.com;
    # ssl_certificate ...; ssl_certificate_key ...;

    client_max_body_size 20m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;          # SSE / 流式
        proxy_read_timeout 300s;
    }
}
```

## 方式 D：Coolify

1. **New resource → Application**，选择本仓库。
2. 构建方式选 **Dockerfile**（仓库根目录的 `Dockerfile`），或把 `docker-compose.coolify.yml` 当作 Compose 应用。
3. 暴露端口 **8080**，并添加挂载到 `/data` 的**持久化存储**。
4. 域名填控制台域名，由 Coolify 终止 TLS。
5. 环境变量至少设置：
   - `JWT_SECRET`（足够长的随机值）
   - `AI_PANEL_ADMIN_PASSWORD`（仅首次启动读取）
   - `DATABASE_DRIVER=sqlite`、`DATABASE_DSN=file:/data/ai_panel.db?cache=shared&_fk=1`
   - **`AI_PANEL_DEMO_SEED=0` 与 `AI_PANEL_DEMO_CHAT=0`**
6. 部署后检查 `https://YOUR_HOST/healthz`。

:::caution[演示开关]
`docker-compose.coolify.yml` 过去为公开演示站把两个 `AI_PANEL_DEMO_*` 默认设为 `1`。真实环境请显式设为 `0`，参见[安全加固清单](/zh/docs/security/)。
:::

通过 Coolify 重新部署来升级。控制台的 **Upgrade now** 按钮依赖安装脚本创建的 Watchtower 环境。

## 方式 E：源码构建

```bash
git clone https://github.com/ai-dashboad/ai-panel.git && cd ai-panel
cp .env.example .env      # 设置 JWT_SECRET（至少 32 字节随机值）等
docker compose -f docker-compose.prod.yml up -d --build
# 可选 MySQL：docker compose -f docker-compose.prod.yml --profile mysql up -d
```

不使用 Docker 的本地开发：

```bash
make run-backend                  # API + 控制台，:8080
cd ai-panel-web && npm run dev    # Vite 开发服务器，/api 代理到 :8080
```

## 验证

```bash
curl -fsS https://ai.example.com/healthz      # ok
curl -s https://ai.example.com/v1/models       # 已启用的模型
```

然后按[快速上手](/zh/docs/quick-start/#2-登录并添加上游密钥)添加上游密钥。
