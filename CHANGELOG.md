# Changelog

All notable changes to AI Panel are documented here.
Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) · Versioning: [SemVer](https://semver.org/).

Releases are automatic: a commit to `main` that changes `VERSION` is tagged and published
(see [docs/RELEASING.md](docs/RELEASING.md)); the `## [x.y.z]` section below becomes the GitHub Release body.

## [Unreleased]

### Changed
- READMEs (EN / zh): one-line value proposition, demo GIF above the fold, a single live-demo
  badge to demo.ai.dtok.io, Quick start moved up, and a new-api / one-api comparison. Tech
  badges sit under the tech stack. Dofollow "Featured on" directory badges sit above the license.
- Demo seed looks production-real: Chinese team roster (`lumenlab.io`), 12-hex key IDs,
  Feishu webhook, CN channel/SKU/order/alert copy — no textbook `alice@acme` fixtures.
- Public positioning: README (EN/zh), docs site description, and console titles/footers describe AI Panel as an open-source turnkey token relay store. README links [LINUX DO](https://linux.do) and points deploy/integration help to GitHub Issues, with a placeholder for a later contact channel.
- Providers page: Discord-style channel header / card chrome, and real vendor logos
  (OpenAI, Anthropic, Gemini, DeepSeek, Moonshot, Qwen, …) instead of letter tiles.

### Added
- Featured-on footer lists Okei AI Tools, AiHeron, T0 AI Tools Directory, and AIMonstr as plain dofollow links (console public pages and the marketing site).
- `SECURITY.md`: private vulnerability reports via GitHub Security Advisories. Supported
  versions are the latest minor.
- Marketing site footer (`ai-panel-site`) and the console public pages (`ai-panel-web`,
  including the raw `index.html` served at `/`) list the same Featured-on badges and
  dofollow directory links.
- Product loop closures (non-payment): subscription **plan catalog UI** + required `planCode` so
  approve credits USD; **JWT `token_version`** revoke on password change/reset, MFA disable, admin
  reset; system settings **registration mode** (open/invite/closed) + **QR toggle** + **invite codes**;
  Connect **model-mapping-aware** catalog + **MCP → mcp.json** export; Delivery
  `delivery_fulfilled` / `delivery_failed` notifications; Setup live go-live checks.
  **Migration v10** (`t_user.token_version`, `t_invite_code`) — rollback restores the previous program,
  not session/invite rows.
- Operator **system settings** in the console (`/admin/system`): SMTP, public base URL, Turnstile,
  OAuth (GitHub/Google/Discord), login throttle, **gateway rate-limit defaults**, hold/health/proxy
  runtime knobs. Values live in `t_system_setting` (secretbox for secrets) and override Coolify/env
  when set; empty DB keeps today’s env behaviour. Support “public base URL” / SMTP readiness
  deep-link here; admin banner when public URL is missing. Admin APIs: `GET/PUT /api/v1/admin/system/settings`,
  `POST …/smtp/test`.
  **Migration v9** — rollback restores the previous program, not rows already written to
  `t_system_setting`.
- Easier one-click deploy: `install.sh` generates `AI_PANEL_SECRET_KEY` and sets
  `AI_PANEL_PUBLIC_URL=https://$DOMAIN` when a domain is chosen; Coolify/Docker omit
  `JWT_SECRET`/`AI_PANEL_SECRET_KEY` to auto-create them under `/data/secrets/` on first boot.
  Coolify compose is stripped to volume + SQLite + domain-derived public URL (`SERVICE_URL_GATEWAY`);
  SMTP/OAuth/limits stay in Console → System settings (not Coolify env).
- Admin dashboard shows relay business metrics for the selected window: revenue (customer charges),
  gross margin vs upstream cost basis, customer count and active payers — alongside request volume.
  Admin no longer sees a personal “balance is zero” go-live banner (pool/upstream tips only when needed).
- Mapping editor ↔ upstream caps: lookup card, sync catalog MaxOut, client output-budget tip; Connect page
  “Output budget” section. See `docs/GATEWAY_CAPS.md`.
- Discord customer notifications (bind via OAuth or code, DM priority over Telegram/email) and in-process
  Discord ↔ Chatwoot relay; call-issue events (`call_quota` / `call_unsupported` / `call_context` /
  `call_upstream`) with rate limits. See `docs/SUPPORT.md` §4.6 / §10.
  **Migration v8** (`t_support_channel_thread`) — rollback restores the previous program, not thread-map data.
- System dictionary (`t_sys_dict_*`) and upstream capability table (`t_upstream_model_cap`), seeded on install;
  admin UI at `/admin/dict` (aliases, context policy, param profiles, caps resync). See `docs/GATEWAY_CAPS.md`.
  **Migration v7** — rollback restores the previous program, not admin-edited dict/caps data.
- Gateway capability gate (vision / tools / JSON), same-protocol param stripping, optional `fail_closed` context
  policy, client model aliases, and optional per-key Base URL for multi-endpoint pools.

### Changed
- Console polish pass: System settings section cards (SMTP / public+Turnstile / login throttle /
  signup / limits / runtime), Alerts delivery vs thresholds cards, Settings profile/password/
  preferences cards, Connect GUI client brand headers.
- Admin Payment / Support and account Notifications: brand-mark card headers (icons + status) aligned
  with System OAuth polish.
- System settings → Login providers: Discord-style provider cards with brand icons, status tags, and
  copyable callback URLs (GitHub / Google / Discord).

### Fixed
- Admin users (and other) tables: opaque row-hover so sticky 「操作」 columns no longer show balance/rate
  text bleeding through on hover.
- Card headers with long titles no longer collide with enable switches (Skills / Prompts / MCP / Recharge /
  Notifications / Payment / Support channel order); Models cards use the same provider logos as Providers.
- Console flow gaps: dashboard “recent calls” no longer links as literal `/usage`; admins opening Usage see
  site-wide records; MCP/Sessions are admin-only (nav + route); Skills/Prompts hide write controls for
  employees; delivery platform webhooks use `AI_PANEL_PUBLIC_URL` / request host instead of hard-coded
  `ai.dtok.io`.
- Console chrome: delivery **Platforms** is in the admin nav (was a hidden route; header fell back to “Console”);
  admin badge shows model-pool remaining instead of a misleading personal `$0.00`; removed duplicate admin
  “Settings” item that pointed at the same account page; settings security title/highlight prefers the longer path.
- Admin model-pool stat cards no longer split `$` onto its own line for mid-size amounts (e.g. `$2,056.38`).
- Gateway fits `max_tokens` to catalog `maxOutputTokens`, upstream caps (DB then embed, keyed by the **mapped**
  model), provider fallbacks (e.g. Groq 16384), and remaining context when input size is known — so Claude Code /
  Cursor-style clients with oversized budgets still work on Groq/Qwen and similar. Prepaid holds use the same fit.
  Refresh embed with `bash scripts/sync-model-caps.sh`; resync seed rows from System dict.
- API keys now persist `expiresAt` and enforce `allowedModels` on buffered proxy routes and `/v1/models` (LLM paths already enforced).
- Admin → Payments no longer crashes on the public demo (it answered a masked placeholder the page did not expect);
  it now explains that payment settings are hidden there.
- Model mapping names accept a leading `@` so Cloudflare Workers AI ids (`@cf/...`, `@hf/...`) can be configured.

### Added
- Cross-protocol: preserve Anthropic thinking, pass `response_format`, reject silent `n>1` conversion to non-chat upstreams.
- Local Docker verification harness: MySQL hold matrix (`scripts/verify-mysql-holds.sh`), install verify, long-stream opt-in; `make verify-local-docker`.
- Marketplace delivery webhook + auto-fulfill (API key + quota + template); subscription plan catalog with approve-time credit (migration v6).
- Redis multi-replica verification script (`scripts/verify-redis-cluster.sh`); DELIVERY aligned with CLUSTER_STATE (Redis backend already shipped).
- Stripe test-mode payment smoke (`scripts/smoke-payment-stripe.sh`); DELIVERY marks Stripe live-verified, other channels still not.
- Real-upstream smoke script (`scripts/smoke-real-upstream.sh`) exercised against free channels: NVIDIA NIM, Groq, Cloudflare Workers AI, local Ollama; see DELIVERY.
- Capability-matrix smoke (`scripts/smoke-upstream-capabilities.sh`): live chat/messages/responses + tools + JSON object across free upstreams; see DELIVERY.

## [0.9.0] - 2026-12-13

### Added
- **Locked out / forgot password now always has a way back.** The login page always shows "Forgot password?"; on servers
  without e-mail reset it explains the options instead of a form that cannot work. Administrators get **Users -> Reset
  password**: a random one-time password shown once (optionally also turning off two-factor for a user who lost their
  authenticator); it lifts the failed-login lock, voids pending reset links, and the user is asked to choose a new
  password after signing in. `ai-panel passwd` (server) now also lifts the lock and accepts `--reset-mfa`. See
  [docs/AUTH.md](docs/AUTH.md#locked-out--forgot-the-password-recovery-loop).
- New database column `t_user.must_change_password` (additive migration v5). **Back up the database before upgrading**;
  rolling back restores the program, not the data.

## [0.8.1] - 2026-12-13

### Fixed
- Release 0.8.0 was never published: a time-of-day dependent demo-data test failed the release build. 0.8.1
  contains everything announced under 0.8.0 below (offline install). No 0.8.0 images exist; use 0.8.1.

## [0.8.0] - 2026-12-13

### Added
- **Offline / intranet install** for servers without internet access: `install.sh --offline` installs from a bundle
  (`ai-panel-offline-<version>-<amd64|arm64>.tar.gz`, attached to every release; build your own with
  `scripts/make-offline-bundle.sh`). No registry, GitHub, Docker download or Let's Encrypt access is needed; upgrades
  are done by unpacking a newer bundle (data is backed up first). HTTPS with your own certificate: `--cert/--key`
  (also works online). See [docs/DEPLOY.md](docs/DEPLOY.md#5-offline--intranet-install).

## [0.7.1] - 2026-12-13

### Added
- _Nothing yet._

### Changed
- The console now bundles its fonts (Figtree, Sora, JetBrains Mono) instead of loading them from Google Fonts, so it
  renders correctly and without delay on networks without internet access.

### Security
- **Privacy:** browser tracing is now off by default. Previous self-hosted images sent page-load / API-call traces
  from users' browsers to the project's telemetry server (`otel.dtok.io`). Nothing is sent unless the image is built
  with `VITE_OTEL_ENDPOINT`. Upgrade to stop it.

## [0.7.0] - 2026-12-13

### Added
- **Customer communication** (admin → Support & Notifications, see [docs/SUPPORT.md](docs/SUPPORT.md)):
  - Chatwoot live-chat widget in the console, with signed visitor identity (HMAC) so agents see who is talking;
    optional contact-attribute sync (balance tier only) and a customer-360 Dashboard App page.
  - Top-up received and low-balance notifications over Telegram, e-mail and a signed generic webhook
    (Slack/Feishu/DingTalk compatible), with per-user event switches and a delivery log.
  - Link Telegram from Settings → Notifications with a one-time code; `/stop` and `/resume` in the bot.
- Database migration v4 (additive: five `t_support_*`/`t_contact_*`/`t_notification_*` tables). Back up the database
  before upgrading; rolling back restores the program, not the data.


## [0.6.7] - 2026-12-13

### Added
- _Nothing yet._

### Changed
- Admin and delivery pages (Users, Model pool, Alerts, Orders, SKUs, Platforms, Subscription requests) now share the
  same Discord-style page header, subtitle, filter bar and section titles as the other console pages.

## [0.6.6] - 2026-12-13

### Added
- _Nothing yet._

### Changed
- Console UI now follows the same Discord-style look as the sign-in page: the 404 page and the first-run setup page
  use the illustrated background, the console logo is the new brand mark, empty tables/charts show an illustrated
  "no data" state, and modals, drawers, tooltips, tables and primary buttons share the refined styling.
- The public layout (pricing / docs navigation and footer) is now translated (English, 简体中文, 日本語).

### Fixed
- Light theme: code chips, the dashboard donut and a few muted/positive texts used hard-coded dark-theme colors and
  were hard to read; they now follow the theme.

## [0.6.5] - 2026-12-13

### Changed
- The provider cards in the sign-in page background now show your real enabled providers and how many enabled models
  each has (from the public model catalog), instead of fixed example names. The fake "online" status is gone; if the
  catalog is empty or unavailable no cards are shown.

## [0.6.4] - 2026-12-13

### Fixed
- After an upgrade the browser could keep showing the previous UI release: the gateway sent no cache headers for the
  app shell, so browsers applied heuristic caching. `index.html` (and client-side routes) are now served with
  `Cache-Control: no-cache` so every load revalidates, and the content-hashed files under `/assets/` are cacheable
  for a year (`immutable`). One hard refresh (Ctrl/Cmd+Shift+R) is needed once on browsers that cached the old page.

## [0.6.3] - 2026-12-13

### Changed
- Sign-in, registration and password-reset pages now have an illustrated background (floating crystal islands, a
  gateway portal, clouds, stars and a village skyline) in both dark and light themes. Animations respect the
  reduced-motion setting. No API or configuration changes.

## [0.6.2] - 2026-12-13

### Changed
- Sign-in, registration and password-reset pages get a richer Discord-style look: frosted glass card with a brand
  accent line, a top bar with logo, Pricing and Docs links, a decorative backdrop of model providers connected to the
  gateway (hidden on small screens), and a tagline in English, Simplified Chinese and Japanese. The registration page
  now uses the same layout and inputs as sign-in. No API or configuration changes.

## [0.6.1] - 2026-12-13

### Changed
- Refreshed visual design of the sign-in pages and the public Pricing and Docs pages (Discord-style): new logo, layered
  background, larger inputs and buttons, bigger QR panel, card-based docs with a highlighted table of contents.
  Both light and dark themes are supported; the public pages no longer break in the light theme. No API or
  configuration changes.

## [0.6.0] - 2026-12-13

### Added
- **New sign-in experience** (Discord-style, dark and light): the login page is driven by `GET /api/v1/auth/config` and
  shows only what the server has enabled. Password sign-in with brute-force lock-out (429 countdown) and optional
  Cloudflare Turnstile; two-factor sign-in with TOTP and recovery codes; forgot / reset password by e-mail; passkeys
  (WebAuthn, user verification required); QR sign-in (approve from a signed-in device at `/qr-login`); OAuth sign-in
  and account linking (GitHub, Google, Discord). Available in English, Simplified Chinese and Japanese.
- **Account security page** (Settings > Security): set up / disable TOTP, regenerate recovery codes, manage passkeys,
  link or unlink OAuth accounts, and review recent sign-in events. Removing the last sign-in method is refused.
- New optional environment variables for the above: `AI_PANEL_PUBLIC_URL` (required for password reset, passkeys and
  OAuth), `AI_PANEL_SMTP_*`, `AI_PANEL_TURNSTILE_SITE_KEY` / `_SECRET`, `AI_PANEL_LOGIN_*`,
  `AI_PANEL_TRUSTED_PROXY_HOPS`, `AI_PANEL_OAUTH_<GITHUB|GOOGLE|DISCORD>_CLIENT_ID` / `_CLIENT_SECRET`. Nothing is
  required: with no configuration you get password sign-in, lock-out, optional TOTP and a login history. See
  docs/AUTH.md and docs/AUTH_PROVIDERS.md.
- **Schema migrations 2 and 3** (additive): login events, recovery tokens, TOTP, recovery codes, passkeys, QR sign-in
  and OAuth identities. Back up the database before upgrading; **rolling back restores the program, not the data.**

### Fixed
- The console's "latest version" no longer stays on the previous release for up to 6 h after the gateway itself is
  upgraded: a cached latest older than the running build is re-checked (at most every 10 min).

## [0.5.1] - 2026-12-12

### Changed
- Release pipeline verification build: first release cut by the automatic release workflow
  (docs/RELEASING.md). No runtime behaviour change.

## [0.5.0] - 2026-12-12

Shared-state foundation for multi-node deployments, PostgreSQL support, and an upgrade path with health gate and
automatic rollback. Controller/edge-node mode is **not** in this release (design: docs/CLUSTER.md, planned 0.6.0).

### Added
- **Redis shared state** (`AI_PANEL_REDIS_URL`): rate limits (RPM/TPM/concurrency, atomic multi-subject Lua script,
  concurrency leases with TTL) and upstream key-pool state (cooldown, circuit breaker, daily quota) are shared across
  gateway processes. Circuit breaker around Redis; default fail-open to local memory, `closed` mode answers 503
  `rate_limiter_unavailable`. See docs/CLUSTER_STATE.md.
- **PostgreSQL support** (`DATABASE_DRIVER=postgres`) next to SQLite; money paths (holds, settlement, wallet credit,
  balance allocation) made race-safe on PostgreSQL with concurrency tests. MySQL is accepted but untested.
- **Versioned schema migrations** with an advisory lock, so several nodes starting at once migrate exactly once.
  `gateway migrate status|up`; existing SQLite installs are adopted on first start. See docs/DATABASE.md.
- **`cmd/migrate sqlite-to-postgres`**: verified data copy (`--dry-run`, `--replace`, row-count verification).
- **Updater service** replacing Watchtower: pulls the new image, drains the gateway (up to 45 s for streams), backs
  up SQLite, switches, then requires healthy container + `/healthz` 200 + matching version for a stable window;
  otherwise **rolls back automatically**. Periodic auto-upgrade remembers failed images and does not retry them.
  Console upgrade button, `ai-panel update-status`; Watchtower installs are migrated by `install.sh`.
  Measured behaviour and limits: docs/UPGRADE.md.
- `ai-panel-updater` image published by the release workflow.

### Changed
- Docker installs run an `updater` container (holds the docker socket, internal network only) instead of Watchtower.
- Updater image tag defaults to `latest` (override with `AI_PANEL_UPDATER_TAG`).

### Known limitations
- Rollback restores the program, not the data: a release with a destructive schema change cannot be rolled back
  automatically; restore the pre-upgrade backup. Verified only with additive schema changes on SQLite.
- Upgrades are not zero-downtime (short gap while the container is replaced; up to 45 s with long streams).
- Redis Cluster is not supported (single Redis / Sentinel-less); key-pool timing assumes node clocks are in sync.
- PgBouncer must use session mode (advisory locks).
- SQLite stores timestamps with the host's offset; use UTC hosts or PostgreSQL.
- Installs pinned to an old version keep that gateway after the Watchtower migration; run
  `AI_PANEL_VERSION=<new> ai-panel upgrade` once.
- The updater does not upgrade itself; private registries, GHCR pulls and Docker Engine 27+ were not tested.
- Built-in provider presets reset their `base_url` on every start (pre-existing).

## [0.4.0] - 2026-12-12

Channel pool, model mapping, rate limits, prepaid holds, and a **security release**. Verified against the
bundled mock upstream only; not yet exercised against real vendors (see docs/DELIVERY.md).

### Security (upgrade promptly)
- **Fixed unauthenticated access** present in 0.3.0 and earlier: `/api/v1/sessions` (chat transcripts),
  `/api/v1/mcp` (may hold env secrets), `/api/v1/providers*` (upstream URLs, key list and **write** endpoints),
  `/api/v1/routing/mode` (write), prompts/skills (write), `POST /api/v1/billing/usage` (anyone could debit any user's
  balance), `/models/cache/refresh`, `/providers/reload`, and `GET /api/v1/users/{id}`.
  Sessions/MCP/provider/usage/key-validation endpoints are now admin-only; prompts, skills and routing are readable
  by logged-in users and writable by admins; user records are readable by the user themself or an admin.
- New regression test `internal/routeaudit` fails the build if any route outside an explicit public allow-list
  answers an anonymous request.
- Upstream provider keys are encrypted at rest (AES-GCM, `enc:v1:`), keyed by `AI_PANEL_SECRET_KEY` (preferred)
  or `JWT_SECRET`. Existing values are encrypted on first start. Decryption falls back to `JWT_SECRET`, so adding
  `AI_PANEL_SECRET_KEY` later does not strand existing secrets. **Back up `AI_PANEL_SECRET_KEY`; losing it makes
  stored upstream keys and payment credentials unreadable.**
- API key expiry and the per-key model allow-list are now enforced by the gateway (previously stored but ignored).

### Added
- **Upstream key pool**: several keys per provider with priority/weight, cooldown and circuit breaker on 429/5xx,
  daily quota, per-key RPM, optional active health checks (`AI_PANEL_HEALTH_INTERVAL`), per-key test button.
- **Model mapping** (alias -> upstream model, wildcard support, visibility by user role).
- **Rate limiting**: RPM / TPM / concurrency per API key and per user with native 429 + `Retry-After` +
  `x-ratelimit-*` headers; defaults via `AI_PANEL_DEFAULT_RPM/_TPM/_CONCURRENCY`; editable per key in the console.
- **Prepaid holds**: a request reserves an estimated cost before dispatch and settles actual usage afterwards, so
  concurrent requests can no longer overspend a balance; orphaned holds are released by a janitor.
- Admin stats endpoint `GET /api/v1/admin/system/stats`.

### Known limitations
- Limiter, key pool state and holds are single-process (in-memory); no Redis backend yet.
- Embeddings/images/etc. proxy endpoints have no holds and no model allow-list.
- Editing a key's limits replaces its overrides wholesale.
- Changing `AI_PANEL_SECRET_KEY` (and then `JWT_SECRET`) makes encrypted secrets undecryptable.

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
