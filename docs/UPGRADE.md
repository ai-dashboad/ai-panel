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

Installer channels: `--channel latest` (default) runs `latest`; `--channel stable` pins `X.Y` so the updater only applies patch
releases; `--version v0.2.0` pins exactly (the updater then never moves it: a fixed tag does not change, so a check ends in
`unchanged`).

The **updater image** (`ghcr.io/ai-dashboad/ai-panel-updater`, override with `AI_PANEL_UPDATER_IMAGE`) is released with the
same tags as the gateway, but its tag is **not** tied to `AI_PANEL_VERSION`: it defaults to `latest` (set
`AI_PANEL_UPDATER_TAG` to pin it). This matters when migrating an install that is pinned to an older gateway version
(e.g. `AI_PANEL_VERSION=0.4.2`): no updater image exists for that tag. The updater itself is refreshed by `ai-panel upgrade`
or by re-running the installer, never by itself.

## Architecture of upgrades (health gate + automatic rollback)

```
            ┌────────────────────── docker host ───────────────────────┐
 browser ──►│ caddy ──► gateway ◄──(wtapi, internal network)──► updater │──► docker.sock
            └───────────────────────────────────────────────────────────┘      │
   console button → POST /api/v1/admin/system/upgrade ──► POST /v1/upgrade     │ docker compose pull / up -d --no-deps gateway
   progress       → GET  /api/v1/admin/system/upgrade/status ► GET /v1/status  ▼ (project dir mounted at the same path)
```

The **updater** (`backend/cmd/updater`, `Dockerfile.updater`) is a static Go binary on top of the official `docker` CLI image.
It never copies container settings itself: it drives `docker compose` against the install directory, which is mounted into the
updater **at the same absolute path as on the host** (`AI_PANEL_INSTALL_DIR`), so relative paths and `.env` resolve identically.

### What one upgrade does

| # | State | Action |
|---|---|---|
| 1 | `checking` | Record the running gateway container, its image ID and version as the **rollback point**. |
| 2 | `pulling` | `docker compose pull gateway`. If the image ID equals the running one → `unchanged` (nothing is restarted). A pull moves the local tag, so when we do not switch the tag is put back. |
| 3 | `backing_up` | (`AI_PANEL_UPDATE_BACKUP=1`, SQLite volume only) stop the gateway gracefully (in-flight streams drain, `stop_grace_period: 45s`), tar the data volume to `<install dir>/backups/ai-panel-data-<UTC>.tar.gz` (newest 10 kept). **A failed backup aborts the upgrade** and restarts the old gateway. External databases (MySQL/Postgres) are skipped — back them up yourself. |
|   |  | Protect the old image: `docker tag <old-id> <image>:rollback-<ts>` (newest 2 kept). |
| 4 | `switching` | `docker compose up -d --no-deps --pull never gateway`. |
| 5 | `verifying` | **Health gate**, within `AI_PANEL_UPDATE_HEALTH_TIMEOUT` (default 120 s): container running and `healthy`, `GET /healthz` = 200, and the version reported by `/api/v1/system/version` equals the image's `org.opencontainers.image.version` label. A growing `RestartCount` (crash loop), an exited container, `unhealthy`, or `/healthz` answering non-200 for 10 s **fails immediately** — it does not wait for the timeout. Then a stability window (`AI_PANEL_UPDATE_STABLE_SECONDS`, default 15 s) must show the same container, no restart and `/healthz` 200. |
| 6a | `upgraded` | Success. With an explicit version the tag is saved to `.env` (`AI_PANEL_VERSION`). Old rollback tags are pruned. |
| 6b | `rolled_back` | Any gate failure: the failing container's last 30 log lines are captured, the bad image is remembered, the old image ID is re-tagged to the original tag, `compose up -d --no-deps gateway` restores it and the same gate verifies it. The status carries the reason and the log tail. |
| 6c | `failed` | The upgrade could not start (pull/backup/tag error), or **the rollback itself did not come up**. The message says what to run by hand (`AI_PANEL_VERSION=<old> ai-panel upgrade`). |

States: `idle | checking | pulling | backing_up | switching | verifying | upgraded | unchanged | rolled_back | failed`.
The status (including the last result, bad images and the last 200 log lines) is persisted in the `updater_data` volume, so it
survives updater restarts; a run interrupted by an updater crash is reported as `failed` ("outcome unknown").

**Known-bad images.** An image (by ID and digest) that fails verification is remembered. The periodic check pulls it, notices
it is on the list, puts the tag back on the running image and does nothing — so a broken `latest` is not retried every 6 hours.
A manual "Upgrade now" (or `POST /v1/upgrade`) always retries.

### Periodic upgrades

`AI_PANEL_UPDATE_POLICY=auto` (default) checks every `AI_PANEL_UPDATE_INTERVAL` seconds (default 21600 = 6 h) and runs the same
algorithm. A check that finds nothing, or fails before changing anything (registry unreachable), leaves the last visible result
untouched and only logs. `AI_PANEL_UPDATE_POLICY=off` disables the timer; console / API upgrades still work. Fixed version tags
never move, so they never auto-upgrade.

### Environment variables

| Variable | Default | Meaning |
|---|---|---|
| `AI_PANEL_UPDATER_TOKEN` | generated by `install.sh` | Bearer token for the updater API (legacy `WATCHTOWER_HTTP_API_TOKEN` is read as a fallback) |
| `AI_PANEL_UPDATER_URL` | `http://updater:8080` | Set on the gateway ⇒ console "Upgrade now" is enabled; unset ⇒ `501` + manual instructions |
| `AI_PANEL_UPDATER` | `1` | Installer flag (`--no-updater`; legacy `AI_PANEL_WATCHTOWER` is honoured) |
| `AI_PANEL_UPDATER_IMAGE` | `<AI_PANEL_IMAGE>-updater` | Updater image repository |
| `AI_PANEL_INSTALL_DIR` | install dir | Written by the installer; mounted into the updater at the same path |
| `AI_PANEL_UPDATE_INTERVAL` | `21600` | Seconds between automatic checks |
| `AI_PANEL_UPDATE_POLICY` | `auto` | `auto` \| `off` |
| `AI_PANEL_UPDATE_BACKUP` | `1` | Back up the SQLite volume before switching |
| `AI_PANEL_UPDATE_HEALTH_TIMEOUT` | `120` | Seconds to wait for the new version to become healthy |
| `AI_PANEL_UPDATE_STABLE_SECONDS` | `15` | Stability observation after healthy |

### Internal API (updater, `wtapi` network only)

| Call | Result |
|---|---|
| `POST /v1/upgrade` body `{"version":"<tag>"}` (optional) | `202` accepted · `400` invalid tag (`[A-Za-z0-9._-]`, ≤128, starts alphanumeric) · `409` already running · `401` bad token |
| `GET /v1/status` | `state`, `from`/`to` (`version`, `imageId`, `digest`), `startedAt`/`finishedAt`, `error`, `containerLogs`, `backup`, `logs`, `badImages`, `lastCheckAt`/`nextCheckAt` |
| `GET /healthz` | unauthenticated liveness |

Gateway side: `POST /api/v1/admin/system/upgrade` (admin; optional `{"version":"<tag>"}`; `202`/`409`/`400`; `501` when no
updater is configured; `403` in demo mode) and `GET /api/v1/admin/system/upgrade/status` (admin; the updater status).
`GET /api/v1/system/version` (public) adds `upgradeState` (any updater state), `upgradeMessage` (one-line reason for
`rolled_back`/`failed`), `upgradeFrom`/`upgradeTo`, `upgradeStartedAt`/`upgradeFinishedAt` and `upgradeBackend`
(`updater` | `watchtower`). Logs are never exposed on the public endpoint.

- **Update notice**: the gateway asks GitHub `releases/latest` (cached 6 h, 4 s timeout, never blocks a request) and exposes
  the result on `GET /api/v1/system/version`. Admins see a header badge **Update available vX.Y.Z**.
- **Console**: the modal shows the stage (pull → backup → switch → health check), survives the gateway going away during the
  switch, shows **"The new version was rolled back automatically"** with the reason and the failed container's last output, or —
  when even the rollback failed — the manual command. `ai-panel update-status` prints the same on the server.

### Security notes

- The updater API is **not published** to the host. It listens on the compose network `wtapi` (`internal: true`, no internet),
  which only the gateway and the updater join; Caddy is not on it. Every `/v1` call needs the Bearer token (compared in constant
  time). Only an authenticated **admin** session can make the gateway call it. The version tag is validated in the gateway and
  again in the updater, and every subprocess is started with an argument array (no shell); the child environment contains no
  updater secrets. Tokens and `KEY=value` secrets are scrubbed from the status log; the token is never returned.
- The updater mounts **`/var/run/docker.sock`**, i.e. root-equivalent control of the host — exactly the exposure Watchtower had.
  It also mounts the install directory read-write (it reads `.env`, writes `backups/` and, for an explicit version, `AI_PANEL_VERSION`).
  If you cannot accept that, install with `--no-updater` and upgrade manually (`ai-panel upgrade`).
- Pulling `latest` automatically means trusting the release pipeline. Use `--channel stable` or pin `--version` and upgrade
  deliberately if you need change control; set `AI_PANEL_UPDATE_CHECK=0` to stop contacting GitHub.
- Images are pulled from GHCR; the gateway **and** updater packages must be **public** for anonymous installs. Private registries:
  the pull runs through the Docker CLI inside the updater, so credentials must be available in its `DOCKER_CONFIG`.

## Manual upgrade

```bash
ai-panel upgrade             # pull -> backup -> restart -> wait for healthy (no automatic rollback)
ai-panel upgrade --no-backup
```

`ai-panel upgrade` is the original shell flow and is intentionally independent of the updater (it still works when the updater is
down or removed). It does **not** use the health gate: if the new version does not come up, roll back by hand (below).
Re-running `install.sh` also upgrades and additionally refreshes the generated compose file/Caddyfile and the updater.

## Backups

The updater (and `ai-panel upgrade`) take a data backup first (`<dir>/backups/ai-panel-data-<UTC timestamp>.tar.gz`, newest 10
kept; the updater skips it for non-SQLite databases). Backups contain the whole SQLite database (users, keys, provider
credentials) — treat them as secrets.

```bash
ai-panel backup            # stops the gateway for a few seconds for a consistent copy; --hot skips the stop
ai-panel restore /opt/ai-panel/backups/ai-panel-data-20261212-101500.tar.gz
```

MySQL / PostgreSQL installs: back up the database with your own tooling; `ai-panel backup` only covers the SQLite volume.

## Rollback

Automatic: see the health gate above. Manual:

```bash
AI_PANEL_VERSION=v0.1.9 ai-panel upgrade      # pin the previous tag (writes it to .env) and restart
# if the new version migrated the schema and the old one cannot read it:
ai-panel restore /opt/ai-panel/backups/<backup taken before the upgrade>.tar.gz
```

Go back to following releases: `AI_PANEL_VERSION=latest ai-panel upgrade`.

**Schema caveat.** The automatic rollback restores the *program*, not the *data*. Schema changes are additive GORM
`AutoMigrate` steps with no down-migrations. If a new version migrated the schema and *then* failed its health check, the old
version starts on the migrated database; additive changes (new tables/columns) are normally invisible to it, but a destructive or
re-typed migration could make the old version fail too — in that case the rollback ends in `failed` and the pre-upgrade backup
(`backup` field of the status, `backups/` directory) is the recovery path: `ai-panel restore <file>` and
`AI_PANEL_VERSION=<old> ai-panel upgrade`. Release notes must call out non-additive migrations.

## Migrating from Watchtower

Installs created before the updater run Watchtower. They keep working: a new gateway image still talks to Watchtower when only the
legacy `WATCHTOWER_HTTP_API_URL` is configured (the console says so and offers no rollback). To migrate, re-run the installer on
the server (same options are read back from `.env`):

```bash
curl -fsSL https://docs.ai.dtok.io/install.sh | bash
```

It keeps `JWT_SECRET`, the admin account, the data volume and your custom `.env` keys; the existing `WATCHTOWER_HTTP_API_TOKEN`
becomes `AI_PANEL_UPDATER_TOKEN`; `AI_PANEL_WATCHTOWER=0` (installed with `--no-watchtower`) stays disabled; the generated
compose file now contains the `updater` service instead of `watchtower`, and `docker compose up -d --remove-orphans` removes the
old `ai-panel-watchtower` container (the unused `ai-panel_egress` network is removed too). `--no-watchtower` is still accepted as
an alias of `--no-updater`.

## Measured results

Real runs on Docker Desktop (Docker 24.0.5 daemon, compose v2, arm64) with a local registry (`localhost:5055`), the
`ai-panel` and `ai-panel-updater` images built from this tree, the real `install.sh`, a mock upstream and a 200 ms `/healthz`
probe through Caddy. "Outage" = consecutive failed probes (resolution 0.2 s). Healthy-detection waits for Docker's own health
check (15 s interval), so a whole upgrade takes about 32 s although the service answers again after ~1 s.

| # | Scenario | Result | Measured |
|---|---|---|---|
| 1 | no new image | `unchanged`, same container id / start time | ~1 s |
| 2 | good upgrade 0.4.5 ↔ 0.4.6 (no traffic) | `upgraded`, balance / users intact, new version served | outage 0.8-1.1 s, 32 s end to end |
| 3 | good upgrade while a 17 s SSE stream is running | stream finished with `[DONE]` (24 events), hold settled (`held=0`), balance debited | new connections refused while draining: **15.2 s** outage (stop at SIGTERM → drain → start) |
| 4 | crash-looping image (exits on start) | `rolled_back`, reason + last container output shown | outage 1.9 s, 34 s end to end |
| 5a | image that runs but `/healthz` = 500 | `rolled_back` after 10 s of non-200 | outage 11.7 s (incl. rollback), 43 s |
| 5b | image whose `/healthz` is 200 but reports the wrong version | `rolled_back` ("version mismatch") | outage ~1 s + 0.2 s, 48 s |
| 6 | three simultaneous `POST /admin/system/upgrade` | one `202`, two `409`; exactly one run | - |
| 7 | updater killed (`docker kill`) while `verifying` | after restart state `failed` ("outcome unknown"), gateway left running | - |
| 8a | periodic check (30 s interval), new good image | upgraded automatically within one interval, no click | 30 s detection, outage 0.85 s |
| 8b | periodic check, image that fails verification | rolled back; later checks log "skipping automatic upgrade: this image failed verification" and do **not** touch the gateway or loop | outage 9.7 s once, then none |
| 9 | Watchtower install (0.4.2, pinned) → new `install.sh` | watchtower container removed, token carried over, users / data kept; explicit upgrade 0.4.2 → 0.4.5 → 0.4.2 through the updater, 0.4.2 read the data 0.4.5 had opened | - |

Not yet exercised: GHCR images, a Linux host / Docker Engine ≥ 27, PostgreSQL / MySQL schema-forward rollback, private registries.

Behaviour worth knowing:

- Upgrades are **not zero-downtime**: from SIGTERM until the new container answers (≈1 s idle; up to the longest in-flight stream,
  capped at 45 s, when streams are running) new connections fail. The updater does not run two gateways side by side.
- An install pinned to a version that is older than the updater (e.g. `AI_PANEL_VERSION=0.4.2`) keeps running that old gateway
  after migration: the old gateway does not know the updater. Upgrade it once with `AI_PANEL_VERSION=<new> ai-panel upgrade`
  (or POST `{"version":"<new>"}` to the updater's `/v1/upgrade` from inside its container); the updater image itself stays on `:latest`.
- An explicit version (`{"version":"0.4.5"}`) is written to `.env` only after verification and then pins the install; later
  checks report `unchanged` until you set `AI_PANEL_VERSION=latest`.
- Provider catalogue rows (`base_url` of the built-in OpenAI/Anthropic/... presets) are re-synced from the catalogue on **every**
  gateway start, so a base URL edited on a built-in preset is reset by any restart/upgrade. Create a custom provider instead.
- The updater cannot upgrade itself automatically; `ai-panel upgrade` or re-running the installer refreshes it.

## Releasing (maintainers)

1. Move entries from `[Unreleased]` into a new `## [x.y.z] - YYYY-MM-DD` section of `CHANGELOG.md`; commit and push to `main`.
2. `make release VERSION=x.y.z` — validates clean tree/branch/CHANGELOG/tag, creates the annotated tag and pushes it.
3. `.github/workflows/release.yml` runs backend tests + frontend build, builds and pushes the multi-arch gateway image **and the
   updater image `ai-panel-updater`** (same tags, `Dockerfile.updater`), and creates the GitHub Release (CHANGELOG section +
   auto notes, `install.sh` attached).
4. One-time: set the GHCR package visibility of **both** `ai-panel` and `ai-panel-updater` to **public** (GitHub → Packages → Package settings), and publish
   `deploy/install.sh` at `https://docs.ai.dtok.io/install.sh` (or tell users the Release-asset URL).

## Where the version number comes from

The running version is **not** something you pass in by hand. The repo's root `VERSION` file is the single
source of truth: the Dockerfile reads it at build time (Coolify, `docker compose build` and CI all work with
zero build args), and Coolify's `SOURCE_COMMIT` is picked up automatically as the commit id.
To cut a release: `echo X.Y.Z > VERSION`, add a `## [X.Y.Z]` section to `CHANGELOG.md`, commit and push,
then `make release VERSION=X.Y.Z`. `scripts/release.sh` and the release workflow both refuse to run if the
tag and `VERSION` disagree. The in-console "update available" badge compares this version with the latest
GitHub release.
