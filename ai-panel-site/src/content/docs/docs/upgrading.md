---
title: Upgrading
description: Automatic upgrades with Watchtower and the console update notice, or manual docker compose pull.
---

AI Panel upgrades by pulling a newer container image. Your data lives in the `/data` volume, so upgrading the container does not touch it.

:::tip
Take a [backup](/docs/backup-restore/) before upgrading. `ai-panel upgrade` does this for you.
:::

## Automatic (installer default)

A default installer run adds **Watchtower**, scoped to the gateway container only (it acts on containers labelled `com.centurylinklabs.watchtower.enable=true`).

- It checks for a newer image on an interval (default every 6 hours, `AI_PANEL_UPDATE_INTERVAL` seconds in `/opt/ai-panel/.env`) and recreates the gateway when one is found.
- The console shows an **update notice** when a newer GitHub release exists. Admins can click **Upgrade now** to trigger Watchtower immediately. (The Watchtower API is only reachable on an internal Docker network and is protected by a generated token.)
- Opt out with `--no-watchtower` at install time, or set `AI_PANEL_WATCHTOWER=0` and re-run the installer.
- Disable just the release lookup with `AI_PANEL_UPDATE_CHECK=0`.

### Channels

| Channel | What it follows |
| --- | --- |
| `latest` (default) | Every new release. |
| `stable` | The current `X.Y` line — patch releases only. Pick with `--channel stable`. |

Pin an exact version with `--version v0.2.0`.

## Helper command

```bash
ai-panel upgrade             # pull newest image for your tag, back up data, restart
ai-panel upgrade --no-backup
ai-panel version             # running version
```

Roll back or pin:

```bash
AI_PANEL_VERSION=v0.2.0 ai-panel upgrade
```

## Manual (any compose setup)

```bash
cd /opt/ai-panel            # or wherever your compose file lives
docker compose pull
docker compose up -d
docker image prune -f       # optional cleanup
curl -fsS https://YOUR_HOST/healthz
```

Database migrations run automatically when the new version starts.

## Coolify and other platforms

Redeploy from the platform. The console's **Upgrade now** button depends on Watchtower and won't be available there.

## Release notes

New versions are announced on [GitHub Releases](https://github.com/ai-dashboad/ai-panel/releases). The in-console update notice relies on those releases existing.
