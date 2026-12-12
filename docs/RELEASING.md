# Releasing

**A release is a commit to `main` that changes `VERSION`.** Everything after that is automatic.

```
write CHANGELOG [Unreleased]  ->  scripts/bump-version.sh patch|minor|major  ->  commit "release: x.y.z"  ->  push main
                                                                                          |
        .github/workflows/auto-release.yml: validates, tags vX.Y.Z, starts release.yml  <-+
                                                                                          |
        .github/workflows/release.yml: backend tests, frontend build, installer test,     <-+
        multi-arch images ghcr.io/<owner>/ai-panel + ai-panel-updater, GitHub Release (CHANGELOG section as body)
```

Pushing to `main` also deploys the hosted instance (`coolify-deploy.yml`), so `main` is production: CI must be green
before a release commit is pushed.

## When to release

| Change | Bump |
|---|---|
| Security fix, bug fix, docs that ship in the image, dependency bump | `patch` |
| New user-visible feature, new env var, additive schema migration | `minor` |
| Breaking: removed/renamed env var or API, destructive migration, changed defaults that need operator action | `major` (while `0.x`, use `minor` and say **BREAKING** in the changelog) |
| Refactors, tests, CI, internal docs only | no release (leave `[Unreleased]` alone) |

Security fixes are released immediately and on their own, with a `### Security` entry.

## Steps

1. Put user-facing changes under `## [Unreleased]` in `CHANGELOG.md` (`Added / Changed / Fixed / Security / Known limitations`).
   Write for operators, not for developers; state what they must do (env vars, backups, manual steps).
2. `scripts/bump-version.sh patch` (or `minor`, `major`, or an explicit `x.y.z`). It moves `[Unreleased]` into a dated
   `[x.y.z]` section, resets `[Unreleased]`, and writes `VERSION`. It refuses an empty `[Unreleased]`.
3. Before pushing, run the same checks the release will run:
   `cd backend && gofmt -l . && go vet ./... && go test ./...`, `bash deploy/test-install.sh`,
   `cd ai-panel-web && npx tsc --noEmit && npm run build`.
4. `git add VERSION CHANGELOG.md && git commit -m "release: x.y.z" && git push origin main`
   (stage by path; never `git add -A` blindly).
5. Watch **Auto Release** then **Release** in the Actions tab (about 20 min for the multi-arch images). Both packages
   on GHCR are public, so a new install can pull `latest` as soon as Release is green.
6. Verify: `curl https://<your host>/api/v1/system/version` reports the new version; installed gateways upgrade
   through the updater (docs/UPGRADE.md).

## Guard rails (enforced by `auto-release.yml`)

- `VERSION` must be semver, the tag must not exist, `CHANGELOG.md` must contain `## [x.y.z]`, and a stable version
  must be higher than the latest stable tag. Otherwise the workflow fails and nothing is tagged.
- A tag that already exists is skipped, so re-running or pushing a tag by hand never double-publishes.
- `release.yml` re-checks that `VERSION` equals the tag and runs the full test suite before any image is pushed.

## Before releasing a schema change

Migrations are forward-only (rollback restores the program, not the data). Say so in the changelog, make the
migration additive when possible, and for a hosted instance copy the database first (SQLite: `cp -p /data/ai_panel.db`;
PostgreSQL: `pg_dump`).

## If a release is bad

Do not delete the tag. Fix forward with the next patch release. Installed gateways that fail their health check
after an upgrade roll back to the previous image automatically; the updater remembers the bad image and will not
retry it. To pin a gateway: `AI_PANEL_VERSION=x.y.z ai-panel upgrade`.

## Manual fallback

`make release VERSION=x.y.z` (`scripts/release.sh`) tags and pushes by hand when the automation is unavailable.
