---
title: Backup & restore
description: Back up and restore the SQLite data volume, and what else to keep safe.
---

By default everything — users, Panel keys, provider keys, catalog, usage, orders — is in one SQLite file inside the `/data` volume. Back that up and you can rebuild the rest.

## With the helper command

```bash
ai-panel backup          # brief gateway stop for a consistent copy, then restart
ai-panel backup --hot    # no stop (copy while running)
ls /opt/ai-panel/backups
```

Backups are written to `/opt/ai-panel/backups/ai-panel-data-<timestamp>.tar.gz` (mode `600`). The newest ten are kept. `ai-panel upgrade` takes one automatically.

Restore (replaces **all** current data):

```bash
ai-panel restore /opt/ai-panel/backups/ai-panel-data-20261212-081500.tar.gz
```

It stops the gateway, replaces the contents of the volume, fixes ownership, starts it again and waits for it to be healthy.

## Schedule it

```text
# /etc/cron.d/ai-panel-backup — nightly at 03:15, then copy off-site
15 3 * * * root /usr/local/bin/ai-panel backup >/dev/null 2>&1 && rclone copy /opt/ai-panel/backups remote:ai-panel-backups
```

A backup that only lives on the same disk is not a backup. Copy it off the server.

## Manual (no helper)

```bash
docker compose stop gateway
docker run --rm -v ai-panel_gateway_data:/data:ro -v "$PWD":/backup alpine \
  tar czf /backup/ai-panel-data.tar.gz -C /data .
docker compose start gateway
```

The volume name is `<compose project>_gateway_data` (`docker volume ls` to confirm).

## What else to keep

- **`.env`** — especially `JWT_SECRET`. If it is lost, all console logins are invalidated (users sign in again). It never needs to be shared.
- **Treat backups as secrets.** They contain upstream provider keys and user data.
- **Caddy certificates** (`caddy_data` volume) are re-issued automatically if lost.

## MySQL installs

Use your normal database tooling (`mysqldump`, snapshots). The `/data` volume then holds little of value.

## Test your restore

Restore a backup onto a scratch machine once, before you need it.
