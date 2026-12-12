# Upgrades, channels and rollback

## Versioning

- SemVer tags `vMAJOR.MINOR.PATCH` (pre-releases like `v0.3.0-rc.1` are published but never offered as "latest").
- The binary carries `version`, `commit`, `buildDate` (ldflags). Check with `ai-panel version`,
  `docker exec ai-panel-gateway /app/gateway version`, `GET /api/v1/system/version`, or **Settings → About / Version**.
- Source/dev builds report `dev` and never claim an update is available.
- Release notes: [CHANGELOG.md](../CHANGELOG.md) (also the GitHub Release body).

## Image tags (GHCR `ghcr.io/ai-dashboad/ai-panel`)

| Tag | Moves? | Published for |
|---|---|---|
| `X.Y.Z` and `vX.Y.Z` | never | every tag |
| `X.Y` | on each patch release of that line | stable tags only |
| `latest` | on each stable release | stable tags only |

Installer channels: `--channel latest` (default) runs `latest`; `--channel stable` pins `X.Y` so Watchtower only applies
patch releases; `--version v0.2.0` pins exactly (Watchtower then never moves it).

## Architecture of auto-upgrade

```
            ┌───────────── docker host ─────────────┐
 browser ──►│ caddy ──► gateway ◄──(wtapi, internal)──► watchtower ──► docker.sock
            └───────────────────────────────────────┘                 │
                                                            pulls ghcr.io image, recreates
                                                            ONLY containers labelled
                                                            com.centurylinklabs.watchtower.enable=true
```

- **Watchtower** (`nickfedor/watchtower`, the maintained fork of containrrr/watchtower) polls the registry every
  `AI_PANEL_UPDATE_INTERVAL` seconds (default 6 h). If the tag the container runs (`latest`, `0.2`, …) has a new digest it
  pulls, restarts the gateway (rolling restart) and removes the old image. Only the gateway carries the opt-in label.
- **Update notice**: the gateway asks GitHub `releases/latest` (cached 6 h, 4 s timeout, never blocks a request) and exposes
  the result on `GET /api/v1/system/version`. Admins see a header badge **Update available vX.Y.Z**.
- **Console button**: the modal shows current vs latest + release notes. **Upgrade now** calls the admin-only
  `POST /api/v1/admin/system/upgrade`, which forwards to Watchtower's `POST /v1/update` (Bearer token) and returns `202`.
  The browser then polls `/healthz` and `/api/v1/system/version` through the restart until the new version answers and reloads
  the page. If Watchtower finds nothing newer (e.g. pinned tag) the gateway reports `upgradeState=unchanged` and the UI says so.
  Without `WATCHTOWER_HTTP_API_URL` (Coolify, `--no-watchtower`) the endpoint answers `501` and the modal shows the manual command.
  The endpoint is refused with `403` when `AI_PANEL_MODE=demo`.

### Security notes

- Watchtower's HTTP API is **not published** to the host. It listens on the compose network `wtapi` (`internal: true`),
  which only the gateway and Watchtower join; Caddy is not on it. It additionally requires `WATCHTOWER_HTTP_API_TOKEN`.
  Only an authenticated **admin** session can make the gateway call it.
- Watchtower needs `/var/run/docker.sock`, i.e. root-equivalent control of the host. If you cannot accept that, install with
  `--no-watchtower` and upgrade manually (`ai-panel upgrade`).
- Pulling `latest` automatically means trusting the release pipeline. Use `--channel stable` or pin `--version` and upgrade
  deliberately if you need change control; set `AI_PANEL_UPDATE_CHECK=0` to stop contacting GitHub.
- Images are pulled from GHCR; the package must be **public** for anonymous installs.

## Manual upgrade

```bash
ai-panel upgrade             # pull -> backup -> restart -> health check
ai-panel upgrade --no-backup
```

Re-running `install.sh` also upgrades and additionally refreshes the generated compose file/Caddyfile.

## Backups

`ai-panel upgrade` takes a data backup first (`<dir>/backups/ai-panel-data-<UTC timestamp>.tar.gz`, newest 10 kept). Watchtower /
console upgrades do **not** back up — run `ai-panel backup` beforehand if you need a restore point. Backups contain the whole SQLite
database (users, keys, provider credentials) — treat them as secrets.

```bash
ai-panel backup            # stops the gateway for a few seconds for a consistent copy; --hot skips the stop
ai-panel restore /opt/ai-panel/backups/ai-panel-data-20261212-101500.tar.gz
```

MySQL installs: back up the database with your own tooling; `ai-panel backup` only covers the SQLite volume.

## Rollback

```bash
AI_PANEL_VERSION=v0.1.9 ai-panel upgrade      # pin the previous tag (writes it to .env) and restart
# if the new version migrated the schema and the old one cannot read it:
ai-panel restore /opt/ai-panel/backups/<backup taken before the upgrade>.tar.gz
```

Go back to following releases: `AI_PANEL_VERSION=latest ai-panel upgrade`.
Schema migrations are GORM `AutoMigrate` (additive); there are no automated down-migrations, so restore the pre-upgrade backup
for a hard rollback.

## Releasing (maintainers)

1. Move entries from `[Unreleased]` into a new `## [x.y.z] - YYYY-MM-DD` section of `CHANGELOG.md`; commit and push to `main`.
2. `make release VERSION=x.y.z` — validates clean tree/branch/CHANGELOG/tag, creates the annotated tag and pushes it.
3. `.github/workflows/release.yml` runs backend tests + frontend build, builds and pushes the multi-arch image
   (tags above), and creates the GitHub Release (CHANGELOG section + auto notes, `install.sh` attached).
4. One-time: set the GHCR package visibility to **public** (GitHub → Packages → ai-panel → Package settings), and publish
   `deploy/install.sh` at `https://docs.ai.dtok.io/install.sh` (or tell users the Release-asset URL).

## Where the version number comes from

The running version is **not** something you pass in by hand. The repo's root `VERSION` file is the single
source of truth: the Dockerfile reads it at build time (Coolify, `docker compose build` and CI all work with
zero build args), and Coolify's `SOURCE_COMMIT` is picked up automatically as the commit id.
To cut a release: `echo X.Y.Z > VERSION`, add a `## [X.Y.Z]` section to `CHANGELOG.md`, commit and push,
then `make release VERSION=X.Y.Z`. `scripts/release.sh` and the release workflow both refuse to run if the
tag and `VERSION` disagree. The in-console "update available" badge compares this version with the latest
GitHub release.
