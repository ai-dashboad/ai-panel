# Changelog

All notable changes to AI Panel are documented here.
Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) · Versioning: [SemVer](https://semver.org/).

Releases are cut with `make release VERSION=x.y.z` (see [docs/UPGRADE.md](docs/UPGRADE.md)); the
`## [x.y.z]` section below becomes the GitHub Release body.

## [Unreleased]

### Added
- _Nothing yet._

## [0.3.0] - 2026-12-12

Gateway forwarding core and one-click client setup. **Verified against the bundled mock upstream only;
not yet exercised against real OpenAI / Anthropic endpoints** (see docs/DELIVERY.md).

### Added
- **True SSE streaming** on `/v1/chat/completions`, `/v1/messages` and `/v1/responses` (previously the whole
  upstream response was buffered and long replies hit a 120 s timeout). Usage is extracted from the stream and
  billed once at the end, including when the client disconnects or the upstream cuts the stream.
- **Cross-protocol conversion** between OpenAI chat, Anthropic messages and OpenAI responses (all 9 client x upstream
  combinations, streaming and non-streaming, tools, images, stop reasons, usage, errors).
- **Failover classification**: only network errors, timeouts, 408, 429 (honours `Retry-After`), 5xx and upstream
  401/403 move to the next provider, and only before the first byte is sent. 400/404/422 are returned as-is.
  LLM endpoints now return protocol-native error JSON with real HTTP status codes.
- **Mock upstream** (`make mock-upstream`, `docs/MOCK_UPSTREAM.md`) emulating the three protocols with failure injection.
- **Connect page** (`/connect`): copy-ready configuration for Claude Code, Codex CLI, Gemini CLI, OpenCode, Cursor,
  Cline, Cherry Studio and SDKs, a connection test, and a CC Switch import link. Configs are generated in the browser;
  the key is never sent to the panel. `GET /api/v1/connect/meta`.

### Changed
- API Keys page keeps freshly created plaintext keys in memory only (no longer in `sessionStorage`).
- CORS allows `x-api-key`, `anthropic-version`, `anthropic-beta`; `cmd/apiserver` no longer applies a total request timeout.

### Known limitations
- Cross-protocol conversion drops Responses built-in tools, `previous_response_id`, reasoning, Anthropic `thinking`
  and `cache_control`. Gemini-native (`/v1beta`) clients are not supported yet. Each provider still uses a single key.

## [0.2.2] - 2026-12-12

### Security
- **Critical: authentication bypass fixed.** The API trusted a client-supplied `X-User-ID` header, so an
  unauthenticated request with `X-User-ID: 1` was treated as that user (including the admin account).
  Identity is now derived only from a verified JWT; the header is ignored (regression tests added).
  All deployments running 0.2.0 or 0.2.1 should upgrade immediately and rotate the admin password
  (`ai-panel passwd`), because the bypass may have been exploited.

## [0.2.1] - 2026-12-12

Payment security hardening.

### Security
- **WeChat Pay v3 notify**: callbacks are now verified against the WeChat platform certificate
  (RSA-SHA256 over `timestamp\nnonce\nbody\n`, 5-minute timestamp window, certificates fetched via signed
  `GET /v3/certificates` and decrypted with the APIv3 key). Verification fails closed; `mchid` must match.
- **Alipay**: the `alipay.trade.precreate` synchronous response signature is verified before the QR code is trusted;
  async notifies now require a strict `app_id` match, a non-empty `out_trade_no` and a parseable `total_amount`.
- **Secrets at rest**: payment credentials are encrypted with AES-256-GCM (`enc:v1:`), key derived from
  `AI_PANEL_SECRET_KEY` (falls back to `JWT_SECRET`); existing plaintext rows are migrated on startup.
  Set `AI_PANEL_SECRET_KEY` explicitly so rotating `JWT_SECRET` does not invalidate stored credentials.

## [0.2.0] - 2026-12-12

First release of the Go/Kratos rewrite with a turnkey self-hosting story.

### Added
- **One-click VPS install**: `deploy/install.sh` (Docker + Caddy automatic HTTPS + Watchtower), idempotent
  re-runs, `--domain/--email/--dir/--channel/--port/--no-watchtower/--dry-run/--uninstall`, and an
  `ai-panel` helper CLI (`status`, `logs`, `upgrade`, `version`, `backup`, `restore`, `restart`, `passwd`, `uninstall`).
- **Versioning & auto-upgrade**: build metadata (`version`/`commit`/`buildDate`) injected via ldflags;
  `GET /api/v1/system/version` with GitHub-release update check (cached 6h, `AI_PANEL_UPDATE_CHECK=0` disables);
  admin-only `POST /api/v1/admin/system/upgrade` that triggers Watchtower; console update badge, release notes
  and "Upgrade now" flow with restart polling; "About / Version" tab in Settings.
- `AI_PANEL_ADMIN_PASSWORD` for the first-run admin account (a loud warning is logged when the public
  default `password123` is used) and `gateway admin-reset-password` / `ai-panel passwd`.
- Multi-arch (linux/amd64, linux/arm64) images on GHCR built by `.github/workflows/release.yml`; CI workflow
  (`.github/workflows/ci.yml`) for backend, frontend and installer scripts.
- OCI image labels; `gateway version` subcommand.
- Console: dark/light theme, English / 简体中文 / 日本語 (i18next namespaces), OTEL browser telemetry.
- Online payment providers (Stripe, Epay, Alipay, WeChat Native, USDT-TRC20) — code complete, see
  [docs/DELIVERY.md](docs/DELIVERY.md) for what is live-verified (nothing yet).
- Demo mode (`AI_PANEL_MODE=demo`) for the public demo host.

### Changed
- Docker image runs as an unprivileged user (uid 10001); the entrypoint fixes ownership of pre-existing
  root-owned `/data` volumes before dropping privileges.
- Image defaults are production-safe: `AI_PANEL_DEMO_SEED=0`, `AI_PANEL_DEMO_CHAT=0`
  (set them or `AI_PANEL_MODE=demo` explicitly on demo hosts, e.g. Coolify `ai.dtok.io`).
- Installs with `AI_PANEL_ADMIN_PASSWORD` set no longer seed the public `employee` / `password123` account
  (unless demo seeding is enabled).

### Removed
- Java Spring Cloud modules and Cloudflare Workers (see [docs/JAVA_REMOVED.md](docs/JAVA_REMOVED.md)).

### Security
- Watchtower's HTTP API is reachable only on an internal-only Docker network shared with the gateway.

[Unreleased]: https://github.com/ai-dashboad/ai-panel/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/ai-dashboad/ai-panel/releases/tag/v0.2.0
