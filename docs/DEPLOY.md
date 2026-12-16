# Deploying AI Panel

Four supported paths:

| Path | Best for | HTTPS | Auto-upgrade |
|---|---|---|---|
| [**VPS one-click** (`install.sh`)](#1-vps-one-click) | a fresh Linux VPS | automatic (Caddy + Let's Encrypt) | AI Panel updater (health gate + auto rollback) + console button |
| [**Offline / intranet** (`install.sh --offline`)](#5-offline--intranet-install) | servers with no internet access | your own certificate (`--cert/--key`) or plain HTTP | unpack a newer bundle, re-run (data backed up first) |
| [**Coolify**](#3-coolify) | you already run Coolify | Coolify / Traefik | Coolify redeploy |
| [Docker Compose (build from source)](#4-docker-compose-from-source) | hacking / air-gapped | bring your own proxy | manual |

Kubernetes is **not covered** (no Helm chart / manifests are shipped).

> What is verified and what is only generated: see the deployment rows in [DELIVERY.md](DELIVERY.md).

---

## 1. VPS one-click

Requirements: Linux (Debian/Ubuntu/CentOS/Alpine; amd64 or arm64), root or sudo, ports **80** (and **443** with a
domain) free and reachable, outbound access to `ghcr.io`, `get.docker.com` (only if Docker is missing) and `api.github.com`.

```bash
# plain HTTP on :80 (evaluate first, add a domain later)
curl -fsSL https://docs.ai.dtok.io/install.sh | bash

# production: automatic HTTPS
curl -fsSL https://docs.ai.dtok.io/install.sh | bash -s -- --domain panel.example.com --email you@example.com
```

Equivalent from a downloaded copy (also attached to every GitHub Release):

```bash
bash install.sh --domain panel.example.com --email you@example.com --dir /opt/ai-panel --channel stable
bash install.sh --dry-run --domain panel.example.com      # print every action, change nothing
```

### What it does

1. Detects OS/arch (macOS is accepted with a warning — evaluation only) and requires root or `sudo`.
2. Installs Docker Engine + compose plugin via `get.docker.com` (`apk` on Alpine) if missing.
3. Creates the install dir (default `/opt/ai-panel`) with `.env` (mode 600), `docker-compose.yml`, `Caddyfile`, `backups/`.
4. Generates a strong random `JWT_SECRET`, `AI_PANEL_SECRET_KEY`, updater API token and a **random initial admin password**;
   with a domain, also writes `AI_PANEL_PUBLIC_URL=https://$DOMAIN`.
5. `docker compose pull && up -d`, waits for the gateway health check, installs the `ai-panel` helper CLI.
6. Prints URL + credentials **once**. The first-boot password line is then removed from `.env`; lose it with
   `ai-panel passwd` (random new password) or `AI_PANEL_NEW_PASSWORD=... ai-panel passwd`. It also lifts the account's failed-login lock; add `--reset-mfa` if two-factor was lost. Other users: an admin uses Console -> Users -> Reset password.

Services (compose project `ai-panel`):

| Service | Image | Role |
|---|---|---|
| `gateway` | `ghcr.io/ai-dashboad/ai-panel:<tag>` | API + console, volume `gateway_data:/data` (SQLite), runs as uid 10001 |
| `caddy` | `caddy:2-alpine` | reverse proxy, automatic HTTPS (domain mode) or plain `:80` |
| `updater` | `ghcr.io/ai-dashboad/ai-panel-updater:<tag>` | pulls new gateway images, backs up SQLite, switches the gateway, verifies health and **rolls back** on failure; also serves the console "Upgrade now" button over an internal network (omit with `--no-updater`). See [UPGRADE.md](UPGRADE.md) |

Only Caddy publishes ports (80, plus 443/udp+tcp with a domain). The gateway and the updater publish nothing. The updater controls Docker through the host socket (it can start containers),
so it has no published port, no internet-facing network and requires a 16+ character bearer token from the gateway.
Watchtower is no longer used; re-running the installer on an older install removes it.

### Installer options

| Flag | Meaning |
|---|---|
| `--domain <host>` | enable automatic HTTPS for this DNS name (A/AAAA must already point at the server) |
| `--email <addr>` | ACME contact email |
| `--dir <path>` | install directory (default `/opt/ai-panel`; `~/ai-panel` on macOS) |
| `--channel latest\|stable` | `latest` (default) follows every release (image tag `latest`). `stable` pins to the current `X.Y` line (receives patch releases only) |
| `--version <tag>` | pin an exact image tag (e.g. `v0.2.0`); overrides `--channel` |
| `--port <n>` | HTTP port when **no** domain is given (default 80) |
| `--no-updater` (alias `--no-watchtower`) | no auto-upgrade, console shows the manual command instead |
| `--image <repo>` | image repository (forks / private registry) |
| `--no-docker-install` | fail instead of installing Docker |
| `--dry-run` | print actions, change nothing |
| `--uninstall [--purge] [-y]` | remove containers + helper CLI; `--purge` also deletes volumes and the install dir |

Re-running the installer is safe: existing secrets, domain, channel/pin, intervals and any custom `.env` keys are
kept; `docker-compose.yml`/`Caddyfile` are regenerated (a `.bak` of the previous version is kept). Put compose
customisations in `docker-compose.override.yml` — it is merged automatically and never overwritten.

### Helper CLI (`/usr/local/bin/ai-panel`)

| Command | Does |
|---|---|
| `ai-panel status` | containers, health, running version |
| `ai-panel logs [service]` | follow logs |
| `ai-panel version` | running gateway version/commit |
| `ai-panel upgrade [--no-backup]` | pull, back up data, restart (`AI_PANEL_VERSION=v0.2.0 ai-panel upgrade` pins/rolls back) |
| `ai-panel backup [--hot]` | tar the data volume to `<dir>/backups/` (gateway stopped for a few seconds unless `--hot`; keeps newest 10) |
| `ai-panel restore <file> [--yes]` | replace data with a backup |
| `ai-panel restart` | restart the gateway |
| `ai-panel passwd [user] [--reset-mfa]` | reset a console password (default `admin`), lift its login lock; `--reset-mfa` also turns 2FA off |
| `ai-panel uninstall [--purge]` | remove |

### Domain / TLS

- Point an A/AAAA record at the server, open 80 and 443 (and UDP 443 for HTTP/3), then run the installer with `--domain`.
- Caddy obtains and renews the certificate automatically; the first request can take ~1 minute. Certificates live in the
  `caddy_data` volume — do not delete it casually (Let's Encrypt rate limits).
- Switching from IP/HTTP to a domain later: re-run `install.sh --domain ... --email ...`.
- Behind Cloudflare: use "DNS only" until the first certificate is issued, or SSL mode *Full (strict)*.
- Already have a reverse proxy on 80/443? Install with `--port 8081` (HTTP only), then proxy to it; or use the
  [build-from-source compose](#4-docker-compose-from-source).

### Environment variables

Set these in `<install dir>/.env` (then `ai-panel upgrade` or `docker compose up -d` to apply).

| Variable | Default | Purpose |
|---|---|---|
| `JWT_SECRET` | generated | Signs console sessions. **Must be strong and stable**; rotating it logs everyone out. Coolify/Docker: omit to auto-create under `/data/secrets/jwt` |
| `AI_PANEL_SECRET_KEY` | generated | Encrypts payment/SMTP/TOTP secrets at rest (prefer over relying on `JWT_SECRET`). Installer generates; Coolify auto-creates `/data/secrets/secret_key` when unset |
| `AI_PANEL_PUBLIC_URL` | from domain | External origin for reset links / Passkeys / OAuth. Installer sets `https://$DOMAIN` when a domain is chosen; console System settings can override |
| `AI_PANEL_ADMIN_PASSWORD` | generated (first boot only) | Password of the seeded `admin`. Only read while the DB is empty. Unset ⇒ legacy public default `password123` + loud log warning |
| `AI_PANEL_NEW_PASSWORD` | – | Read by `gateway admin-reset-password` / `ai-panel passwd` |
| `AI_PANEL_VERSION` | `latest` | Image tag. Pin for reproducible installs / rollback |
| `AI_PANEL_IMAGE` | `ghcr.io/ai-dashboad/ai-panel` | Image repository |
| `AI_PANEL_CHANNEL` | `latest` | Recorded channel (`latest`/`stable`) |
| `AI_PANEL_DOMAIN`, `AI_PANEL_ACME_EMAIL` | empty | Written by the installer; drive Caddy |
| `AI_PANEL_HTTP_PORT` | `80` | Host port in no-domain mode |
| `AI_PANEL_DEMO_SEED` | `0` | `1` fills demo data. **Never on a real install** |
| `AI_PANEL_DEMO_CHAT` | `0` | `1` fakes chat replies without upstream keys. **Never in production** |
| `AI_PANEL_MODE` | unset | `demo` = public read-only demo host; also disables the upgrade endpoint |
| `AI_PANEL_UPDATE_CHECK` | `1` | `0` disables GitHub release lookups (air-gapped; `--offline` sets it) |
| `AI_PANEL_OFFLINE` | unset | `1` = offline install (written by `install.sh --offline`; re-runs stay offline until `--online`) |
| `AI_PANEL_UPDATE_REPO` | `ai-dashboad/ai-panel` | `owner/repo` queried for releases (forks) |
| `AI_PANEL_UPDATE_API_BASE` | `https://api.github.com` | GitHub API base (Enterprise / mirror) |
| `AI_PANEL_UPDATE_INTERVAL` | `21600` | updater check interval, seconds (6 h). More knobs (`AI_PANEL_UPDATE_POLICY`, `_BACKUP`, `_HEALTH_TIMEOUT`, `_STABLE_SECONDS`): [UPGRADE.md](UPGRADE.md) |
| `AI_PANEL_UPDATER` | `1` | Installer flag (re-runs keep it; older `AI_PANEL_WATCHTOWER` is read as its value) |
| `AI_PANEL_UPDATER_TOKEN` | generated | Bearer token the gateway uses to call the updater (an old `WATCHTOWER_HTTP_API_TOKEN` is carried over) |
| `AI_PANEL_UPDATER_URL` | `http://updater:8080` | Set ⇒ console "Upgrade now" is enabled. Absent ⇒ shows manual instructions |
| `HTTP_ADDR` | `:8080` | Gateway listen address inside the container |
| `WEB_ROOT` | `/app/web` | Static UI directory |
| `DATABASE_DRIVER`, `DATABASE_DSN` | `sqlite`, `file:/data/ai_panel.db?...` | `mysql` + DSN for an external MySQL |
| `OTEL_*` | unset | OpenTelemetry export (see `deploy/coolify/README.md`) |

### Firewall

Allow `80/tcp`, and with a domain `443/tcp` + `443/udp`. Nothing else needs to be exposed (the gateway listens on
8080 only inside the Docker network).

### Uninstall

```bash
ai-panel uninstall            # remove containers + CLI, keep data
ai-panel uninstall --purge    # also delete the database volume and ./backups
# or: bash install.sh --uninstall [--purge --yes]
```

---

## 2. First steps after install

1. Sign in as `admin` (password printed by the installer).
2. **Providers** → add at least one upstream API key (the software ships; model capacity is yours).
3. **Users & Quota** → allocate balance; **API Keys** → create a Panel key and use the Claude/Cursor config download.
4. Go through the checklist in [DELIVERY.md](DELIVERY.md).

---

## 3. Coolify

Use [`docker-compose.coolify.yml`](../docker-compose.coolify.yml) — **minimal env by design**:

1. Assign a domain to the `gateway` service → Coolify sets `SERVICE_URL_GATEWAY` → `AI_PANEL_PUBLIC_URL`.
2. Persist `/data` (compose volume `gateway_data`). JWT / secret key auto-create under `/data/secrets/` when unset.
3. Deploy → sign in as `admin` → change password → **System settings** for SMTP/OAuth/limits; **Providers** for upstream keys.

Do **not** put SMTP, OAuth, Turnstile, or rate limits in Coolify env — those live in the console. Optional ops-only knobs
(Redis, external DB, OTEL for the hosted SigNoz stack): [`deploy/coolify/README.md`](../deploy/coolify/README.md).

Notes:

- Demo host: set `AI_PANEL_MODE=demo` (and demo seed/chat) only on the public demo resource.
- Coolify source builds show version `dev` (`SOURCE_COMMIT`); upgrades = Coolify **Redeploy** (console one-click upgrade
  needs the installer updater / `AI_PANEL_UPDATER_URL`).
- Alternative: Docker image `ghcr.io/ai-dashboad/ai-panel:latest` + Coolify auto-update webhook.
- Deploy trigger: `.github/workflows/coolify-deploy.yml`.

## 4. Docker Compose from source

`docker-compose.prod.yml` builds the image locally (SQLite by default, optional MySQL profile):

```bash
export JWT_SECRET=$(openssl rand -hex 32) AI_PANEL_ADMIN_PASSWORD=$(openssl rand -base64 18 | tr -d '=+/')
docker compose -f docker-compose.prod.yml up -d --build
# add MySQL:  docker compose -f docker-compose.prod.yml --profile mysql up -d   (set MYSQL_PASSWORD, DATABASE_* )
```

It publishes `:8080` plain HTTP — put your own TLS proxy in front. See also [UPGRADE.md](UPGRADE.md).

---

## 5. Offline / intranet install

For companies that do not allow servers to reach the internet. The server needs **no** access to `ghcr.io`,
`get.docker.com`, `api.github.com`, Google Fonts or Let's Encrypt. You prepare a bundle on a machine that *does* have
access, copy it over (USB, jump host, internal file share) and install from it.

**What you need on the isolated server:** Linux (amd64 or arm64), root/`sudo`, and **Docker Engine with the compose
plugin already installed** (from your own package mirror — the installer never downloads Docker in offline mode).

### 1. Get the bundle (on a connected machine)

Every GitHub Release carries `ai-panel-offline-<version>-amd64.tar.gz` and `…-arm64.tar.gz` (≈ 45 MB each) plus a
`.sha256` file. Check the hash after copying. Or build one yourself (also from a private registry / mirror):

```bash
scripts/make-offline-bundle.sh --arch amd64                      # newest VERSION
scripts/make-offline-bundle.sh --version 0.7.1 --arch arm64 --image registry.corp/ai-panel
```

### 2. Install (on the isolated server)

```bash
tar xzf ai-panel-offline-0.7.1-amd64.tar.gz
cd ai-panel-offline-0.7.1-amd64
sudo bash install.sh --offline                                   # plain HTTP on :80
sudo bash install.sh --offline --port 8080                       # another port, e.g. behind your own proxy
sudo bash install.sh --offline --domain panel.corp.example \
     --cert /path/server.crt --key /path/server.key              # HTTPS with your own / internal-CA certificate
```

`--offline` means: images are loaded from the bundle (`docker load`), nothing is pulled, no GitHub/Let's Encrypt call
is made, the auto-upgrade service is not installed and the console's GitHub update check is off. `--domain` offline
requires `--cert/--key` (Let's Encrypt cannot work); the certificate should include the host name in its SAN and its CA must
be trusted by the users' browsers. Rotate it by re-running with new files. The first-boot admin password is printed once, as usual.

### 3. Upgrade

Copy the newer bundle, unpack it and run `sudo bash install.sh --offline` from its directory (or `--bundle <file>`).
The installer verifies checksums, loads the new images, **backs up the data volume**, switches the version and keeps
your secrets, domain and certificate. `ai-panel upgrade` on an offline install tells you this instead of trying to
reach a registry. Roll back by installing the previous bundle; the data backup is in `<install dir>/backups`.
`--online` turns an offline install back into a normal one.

### What still talks to the outside (and how to avoid it)

- **Browser:** the console loads no external fonts, scripts or telemetry (verified by an end-to-end test that fails on any request
  to another host). The "docs" and "GitHub" links in the UI only open when clicked.
- **Gateway:** only the endpoints *you* configure — upstream model providers, payment providers, SMTP, Telegram/Chatwoot/webhooks.
  For a fully closed network point providers at internal model servers ([self-hosted-models.md](self-hosted-models.md)) and leave
  external integrations unconfigured. Optional login features that need the internet (OAuth, Cloudflare Turnstile) are off until configured.
- **Image sources:** the bundle contains the gateway and the `caddy:2-alpine` reverse proxy for one CPU architecture.

