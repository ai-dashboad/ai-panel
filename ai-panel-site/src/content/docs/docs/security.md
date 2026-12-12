---
title: Security hardening checklist
description: What to change and verify before real traffic reaches your AI Panel.
---

A gateway sees every prompt and holds your upstream keys. Work through this list before inviting users.

## Before first use

- [ ] **Set a strong admin password.** Use `AI_PANEL_ADMIN_PASSWORD` on first boot, or reset with `ai-panel passwd`. If you started without it, the seeded `admin` account uses a publicly known default — change it immediately.
- [ ] **Set `JWT_SECRET`** to at least 32 random bytes (`openssl rand -base64 48`). Never run with the built-in fallback.
- [ ] **Serve over HTTPS only.** The installer does this with `--domain`. Behind your own proxy, redirect HTTP to HTTPS and consider HSTS.
- [ ] **Demo switches off.** `AI_PANEL_DEMO_SEED=0` and `AI_PANEL_DEMO_CHAT=0` (and `AI_PANEL_MODE` unset). The demo seed adds sample accounts and demo chat returns canned replies without calling any upstream.
- [ ] **Remove sample accounts.** If the instance was seeded with the default admin password, a demo `employee` account with a publicly known password may exist. Disable or delete it under **Users**. In demo mode, a public `demo` account exists by design — never use demo mode for real data.

## Network

- [ ] Publish only ports 80/443 (and SSH). Bind the gateway's `8080` to `127.0.0.1` when you use your own proxy.
- [ ] Keep the Docker socket mount confined to Watchtower; nothing else needs it. Skip Watchtower (`--no-watchtower`) if you don't want a container with the socket.
- [ ] Rate-limit `/api/v1/auth/login` and, if exposed to the internet, `/v1/*` at your proxy.
- [ ] The API sends permissive CORS headers by default. If you serve only first-party browsers, restrict origins at your proxy.

## Secrets and data

- [ ] `.env` is `chmod 600` and owned by root. Don't commit it.
- [ ] Treat database backups as secrets (they contain provider keys).
- [ ] Give each tool or person its own Panel key so one leak is a one-key revocation.
- [ ] Use group multipliers, billing rates and per-user quota to cap exposure. Set low-balance and pool alerts with a webhook.
- [ ] Use upstream provider keys with their own spend limits where the provider supports it.

## Operations

- [ ] Keep it updated — see [Upgrading](/docs/upgrading/). Subscribe to GitHub releases.
- [ ] Schedule and test [backups](/docs/backup-restore/).
- [ ] Watch `docker logs ai-panel-gateway` for startup warnings (for example the default-password warning).
- [ ] Optionally export OpenTelemetry traces/metrics — see [Configuration](/docs/configuration/#observability-optional).

## Reporting a vulnerability

Open a private security advisory on [GitHub](https://github.com/ai-dashboad/ai-panel/security) rather than a public issue.
