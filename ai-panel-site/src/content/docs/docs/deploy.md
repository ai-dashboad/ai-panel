---
title: Deploy
description: One-click VPS installer, hand-written Docker Compose, Caddy or nginx in front, Coolify, and building from source.
---

AI Panel is one container: a Go gateway that also serves the built React console. State lives in SQLite under `/data` (MySQL is optional). Port **8080**, health check `GET /healthz`.

| Option | Best for | HTTPS | Auto-upgrade |
| --- | --- | --- | --- |
| [A. Installer](#option-a-one-click-installer) | A fresh VPS, fastest path | Caddy + Let's Encrypt | Watchtower (optional) |
| [B. Your own Compose](#option-b-your-own-docker-compose) | You already run a reverse proxy | Yours | Yours |
| [C. Reverse proxy snippets](#option-c-reverse-proxy-in-front) | Caddy / nginx you manage | Yours | Yours |
| [D. Coolify](#option-d-coolify) | You use Coolify | Coolify | Coolify |
| [E. Build from source](#option-e-build-from-source) | Hacking on it | Yours | Manual |

## Requirements

- Linux on `amd64` or `arm64` with Docker Engine and the compose plugin (the installer can install Docker for you).
- Ports **80** and **443** open for the installer's HTTPS setup; DNS `A`/`AAAA` for your domain already pointing at the server.
- A small VPS is a reasonable starting point. The gateway is a single Go process; size it to your traffic and keep an eye on disk for the SQLite file.

## Option A: one-click installer

```bash
curl -fsSL https://docs.ai.dtok.io/install.sh | bash -s -- \
  --domain ai.example.com --email you@example.com
```

| Flag | Meaning |
| --- | --- |
| `--domain <host>` | Enable HTTPS (Caddy + Let's Encrypt). Without it you get plain HTTP on `--port` (default 80). |
| `--email <addr>` | ACME contact email. |
| `--dir <path>` | Install directory (default `/opt/ai-panel`). |
| `--channel latest\|stable` | `latest` follows the newest release; `stable` stays on the current `X.Y` line (patch updates only). |
| `--version <tag>` | Pin an exact image tag. Overrides `--channel`. |
| `--port <n>` | HTTP port when no domain is given. |
| `--no-watchtower` | Do not install automatic upgrades. |
| `--dry-run` | Print everything, change nothing. |
| `--uninstall [--purge]` | Remove containers (and with `--purge`, the database and install dir). |

Re-running the installer upgrades or reconfigures in place. It never overwrites an existing secret in `.env` and never touches the data volume.

What you get in `/opt/ai-panel`:

```text
.env                  # secrets and settings (chmod 600)
docker-compose.yml    # gateway + caddy (+ watchtower)
Caddyfile
backups/              # written by `ai-panel backup`
```

Put your own changes in `docker-compose.override.yml`; edits to the generated `docker-compose.yml` are overwritten on re-run.

The helper command:

```bash
ai-panel status | logs [service] | version | upgrade | backup | restore <file> | restart | passwd [user] | uninstall
```

## Option B: your own Docker Compose

```yaml title="docker-compose.yml"
name: ai-panel
services:
  gateway:
    image: ghcr.io/ai-dashboad/ai-panel:latest
    container_name: ai-panel-gateway
    restart: unless-stopped
    ports:
      - "127.0.0.1:8080:8080"   # expose only to your reverse proxy
    environment:
      HTTP_ADDR: ":8080"
      JWT_SECRET: ${JWT_SECRET:?set JWT_SECRET in .env}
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
JWT_SECRET=<output of: openssl rand -base64 48>
AI_PANEL_ADMIN_PASSWORD=<a strong first-boot admin password>
```

```bash
docker compose up -d
curl -fsS http://127.0.0.1:8080/healthz   # -> ok
```

:::caution
`DATABASE_DSN` without `DATABASE_DRIVER` is interpreted as **MySQL**. Always set `DATABASE_DRIVER=sqlite` together with a SQLite DSN.
:::

## Option C: reverse proxy in front

Whatever proxy you use must **not buffer streaming responses** (server-sent events for chat completions) and should allow long requests.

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
        proxy_buffering off;          # SSE / streaming
        proxy_read_timeout 300s;
    }
}
```

## Option D: Coolify

1. **New resource → Application** from this repository.
2. Build pack **Dockerfile** (repo root `Dockerfile`), or use `docker-compose.coolify.yml` as a Compose application.
3. Exposed port **8080**; add a **persistent storage** volume mounted at `/data`.
4. Domain: your console domain. Coolify terminates TLS.
5. Environment variables — set at least:
   - `JWT_SECRET` (a long random value)
   - `AI_PANEL_ADMIN_PASSWORD` (first boot only)
   - `DATABASE_DRIVER=sqlite`, `DATABASE_DSN=file:/data/ai_panel.db?cache=shared&_fk=1`
   - **`AI_PANEL_DEMO_SEED=0` and `AI_PANEL_DEMO_CHAT=0`**
6. Deploy and check `https://YOUR_HOST/healthz`.

:::caution[Demo flags]
`docker-compose.coolify.yml` historically defaulted the two `AI_PANEL_DEMO_*` flags to `1` for the public demo host. On a real install set both to `0` explicitly. See the [security checklist](/docs/security/).
:::

Upgrade by redeploying from Coolify. The console's **Upgrade now** button needs the Watchtower setup the installer creates.

## Option E: build from source

```bash
git clone https://github.com/ai-dashboad/ai-panel.git && cd ai-panel
cp .env.example .env      # set JWT_SECRET (>= 32 random bytes) and the other values
docker compose -f docker-compose.prod.yml up -d --build
# optional MySQL: docker compose -f docker-compose.prod.yml --profile mysql up -d
```

Local development without Docker:

```bash
make run-backend                  # API + console on :8080
cd ai-panel-web && npm run dev    # Vite dev server, proxies /api -> :8080
```

## Verify

```bash
curl -fsS https://ai.example.com/healthz      # ok
curl -s https://ai.example.com/v1/models       # enabled models
```

Then follow [Quick start](/docs/quick-start/#2-sign-in-and-add-an-upstream-key) to add an upstream key.
