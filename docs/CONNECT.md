# Connect (一键接入)

The **Connect** page (`/connect`, menu "Connect / 接入 Connect") turns "I have an AI Panel API key" into
ready-to-paste (or one-click importable) configuration for CLI and IDE clients. The idea is borrowed from
[CC Switch](https://github.com/farion1231/cc-switch): don't make users hand-edit config files.

- Backend: `GET /api/v1/connect/meta` — `backend/app/connect/service`
- Frontend: `ai-panel-web/src/pages/connect/`, generators in `src/lib/connect.ts`, CC Switch link in `src/lib/ccswitch.ts`
- Tests: `go test ./app/connect/...`, `ai-panel-web/e2e/connect.spec.ts`

## Security model (read this first)

| Fact | Detail |
|------|--------|
| Keys are hashed server-side | The plaintext key only exists at creation time, so Connect cannot look it up. |
| Config text is generated in the browser | `src/lib/connect.ts` is pure string building. No network calls. |
| The panel never receives the key from this page | The only request Connect makes to the panel is `GET /api/v1/connect/meta[?keyId=<non-secret id>]`. |
| The key is never persisted by Connect | Held in React state. A key handed over from the API Keys page travels in React Router **in-memory navigation state**; the page replaces the history entry (`state: null`) right after reading it, so it does not stay in `history.state`. Nothing goes to `localStorage` / `sessionStorage` / cookies. |
| The only exception: "Test connection" | On explicit click the browser sends one tiny non-stream request with the key **directly to your gateway** (`<base>/v1/chat/completions` or `/v1/messages`). It is the same request a real client would send. |
| No server-side test endpoint | A `POST /api/v1/connect/test` taking the key in the body was considered and **rejected**: it would put a plaintext key into the panel's request path (tracing, error capture, access logs, reverse-proxy logs) and test a different path than a real client uses. The browser test is the safer design. |
| Demo mode | Uses the placeholder `sk-demo-placeholder-not-a-real-key`, shows a read-only notice, hides the paste box, disables Test and CC Switch import. |
| "Hide key in preview" | Masks the key in the on-screen preview only; Copy still copies the real text. |

Residual risks (be honest with users):

- Generated snippets contain the key in clear text by design (env exports, `settings.json`, CC Switch link). Anything the user copies is as sensitive as the key itself.
- The CC Switch deep link embeds the key in a `ccswitch://` URL; it is handed to the OS protocol handler, never fetched over the network.
- Test connection spends a few tokens of quota and is subject to CORS (see below).
- Unrelated to Connect, but worth knowing: the existing API Keys page caches full keys in `sessionStorage` (`ai-panel.api-key-fulls`). Connect does not read from or write to that cache.

## `GET /api/v1/connect/meta`

Auth: JWT like the other user endpoints (`401` without a token). Optional query `keyId` (the non-secret key id, e.g. `abc123…`) — must belong to the caller, otherwise business code `404`. When the key has an `allowed_models` list, only those models are returned and `keyRestricted=true`.

Response `data` (envelope `{code:200,…}`):

```jsonc
{
  "baseUrl": "https://ai.example.com",
  "baseUrlSource": "env | forwarded | request",
  "openaiBase": "https://ai.example.com/v1",      // OpenAI-compatible base
  "anthropicBase": "https://ai.example.com",      // Claude Code / Anthropic SDK append /v1/messages themselves
  "endpoints": { "chatCompletions": "…/v1/chat/completions", "responses": "…/v1/responses",
                 "messages": "…/v1/messages", "models": "…/v1/models" },
  "keyId": "abc123", "keyRestricted": false,
  "families": [ { "family": "claude|openai|gemini|other", "recommended": "claude-sonnet-4-5",
                  "models": [ { "id", "displayName", "provider", "protocols", "anthropicCompatible", "groupCode", "contextWindow" } ] } ],
  "claudeTiers": { "opus": "…", "sonnet": "…", "haiku": "…" },   // for ANTHROPIC_DEFAULT_*_MODEL
  "geminiNative": false
}
```

- **Base URL**: `AI_PANEL_PUBLIC_URL` (http/https, optional path prefix, trailing `/` trimmed) wins. Otherwise `X-Forwarded-Proto` / `X-Forwarded-Host` (first value of a list; proto must be `http|https`; host restricted to hostname/IP/port characters so a spoofed header cannot inject paths or credentials), otherwise the request's TLS state and `Host`. Behind a reverse proxy that does not forward these headers, **set `AI_PANEL_PUBLIC_URL`**.
- **Anthropic base has no `/v1`**: gateway routes are `POST /v1/messages` and `POST /api/v1/messages` (`backend/app/dispatch/service/proxy.go`), and Claude Code / the Anthropic SDKs append `/v1/messages` to `ANTHROPIC_BASE_URL`.
- **Models**: enabled, non-deprecated, non-deleted, `CHAT` models only (embedding / image / video excluded). `groupCode` is the model's lowest-sort-order enabled group. `anthropicCompatible` = the model's `protocols` include `anthropic`.
- **Families / defaults**: provider `anthropic` or id containing `claude` → claude; provider `google` or `gemini` → gemini; provider `openai`, `gpt-*`, `o1/o3/o4…`, `chatgpt*`, `codex*` → openai; the rest → other. Recommended = first available of a fixed preference list (claude-sonnet-4-5, gpt-4.1, gemini-2.0-flash, deepseek-chat …), else (for `other`) the first Anthropic-compatible model, else the first id alphabetically.
- **`geminiNative: false`**: the gateway has no Gemini-native (`/v1beta/…`) routes (searched `backend/**/*.go`).

## What each client config does

> "Verified" below means the variable / file / format was checked against the vendor's documentation on 2026-12-12 (fetched from the vendor repos/sites). **None of the client flows were executed end-to-end against a real Claude Code / Codex / Gemini CLI / OpenCode / GUI install** — see the status table at the bottom.

### Claude Code

| Item | Detail |
|------|--------|
| Variables | `ANTHROPIC_BASE_URL=<base>` (no `/v1`), `ANTHROPIC_AUTH_TOKEN=<key>` (sent as `Authorization: Bearer`). Optional: `ANTHROPIC_MODEL`, `ANTHROPIC_DEFAULT_OPUS_MODEL`, `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_DEFAULT_HAIKU_MODEL`. |
| File | `~/.claude/settings.json` → top-level `"env": { … }` block (Windows: `%USERPROFILE%\.claude\settings.json`). Merge into an existing file. |
| Why not `ANTHROPIC_API_KEY` | That sends `x-api-key`; older panel builds only read `Authorization: Bearer`. |
| Source | code.claude.com env-vars + settings docs (variable names and `~/.claude/settings.json` verified). |

### Codex CLI

`~/.codex/config.toml` (Windows `%USERPROFILE%\.codex\config.toml`):

```toml
model = "gpt-4.1"
model_provider = "aipanel"

[model_providers.aipanel]
name = "AI Panel"
base_url = "https://ai.example.com/v1"
wire_api = "responses"
env_key = "AI_PANEL_API_KEY"
```

plus `export AI_PANEL_API_KEY=<key>` (PowerShell: `$env:AI_PANEL_API_KEY = "<key>"`). The key is read from the environment, not written into the TOML. Verified against developers.openai.com Codex config docs: custom `[model_providers.<id>]` with `base_url` / `env_key`; `wire_api` documented as `responses` only. The gateway serves `POST /v1/responses`.

### Gemini CLI — **not usable with this gateway today**

Variables (verified in the official `google-gemini-cli` configuration doc): `GEMINI_API_KEY`, `GOOGLE_GEMINI_BASE_URL` (HTTPS required unless localhost), `GEMINI_MODEL`. Gemini CLI speaks the **Gemini-native** API; AI Panel has **no** `/v1beta` routes, so these variables point the CLI at an API the gateway does not implement. The page shows the variables (for gateways that front a native Gemini API) with a prominent warning and disables the CC Switch Gemini import. Gemini *models* are still reachable through the OpenAI-compatible endpoint from any OpenAI-compatible client.

### OpenCode

`~/.config/opencode/opencode.json`. Two schemas are offered:

- **Current** (as documented on opencode.ai/docs/providers on 2026-12-12): `providers.<id>` with `package: "@opencode/ai/providers/openai-compatible"`, `settings.baseURL`, `env: ["AI_PANEL_API_KEY"]`, `models`.
- **Older releases**: `provider.<id>` with `npm: "@ai-sdk/openai-compatible"` and `options.{baseURL,apiKey}` (`apiKey` as `{env:AI_PANEL_API_KEY}`) — written from prior knowledge of older releases, **not** re-verified against current docs.

### GUI clients (Cursor, Cline, Roo Code, Cherry Studio, Chatbox, Open WebUI)

Field-by-field cards: Base URL = `<base>/v1`, API Key, Model. Menu names and whether the client appends `/v1` itself vary by version; these cards are **not verified** against each product's current UI (the page says so: if you get a 404, drop `/v1`).

### SDK / curl

curl, Python (`openai`, `anthropic`), Node (`openai`, `@anthropic-ai/sdk`). Anthropic SDKs use `auth_token` / `authToken` so they send `Authorization: Bearer` (the Python/Node option names are from the SDKs' public API; not executed here).

### Import to CC Switch (deep link)

Format verified from CC Switch's official site-integration guide
(`docs/guides/deeplink-site-integration-guide-en.md`, applies to CC Switch ≥ v4.0.10) and user manual (`5.3-deeplink.md`):

```
ccswitch://v1/import?resource=provider&app=<claude|codex|gemini>&name=…&endpoint=…&apiKey=…
                    [&apiFormat=anthropic|openai_chat|openai_responses|gemini_native]
                    [&model=…&haikuModel=…&sonnetModel=…&opusModel=…][&homepage=…]
```

| App | endpoint | apiFormat | Notes |
|-----|----------|-----------|-------|
| `claude` | `<base>` (no `/v1`) | `anthropic` | model + opus/sonnet/haiku from `claudeTiers` |
| `codex` | `<base>/v1` | `openai_responses` | model = recommended OpenAI model |
| `gemini` | `<base>` | `gemini_native` (the only value CC Switch allows for Gemini) | **button disabled** while `geminiNative=false` |

Values are URL-encoded; no base64 parameters are used. The user must click (browsers block automatic redirects to custom schemes) and confirms in CC Switch's own dialog. Clicking twice imports two copies (CC Switch behaviour). **Not tested against a running CC Switch app** (cannot launch it here); the format itself is as documented.

### Test connection

Browser → `POST <base>/v1/chat/completions` (OpenAI) or `<base>/v1/messages` (Anthropic) with `Authorization: Bearer <key>`, `{"max_tokens":8,"stream":false}`. Shows latency, HTTP status, the model's reply, or a classified error (network/CORS, HTTP, gateway business error, timeout). Notes:

- The gateway's CORS middleware allows `Authorization` and `Content-Type` only (not `x-api-key` / `anthropic-version`), which is why the test sends neither. When the panel UI and the public URL share an origin there is no CORS at all. If `AI_PANEL_PUBLIC_URL` points at a different origin, `Access-Control-Allow-Origin: *` still allows this request.
- Terminal clients are not subject to CORS; if the browser test fails with a network error, use the curl snippet.
- A `402 insufficient_quota` result means the key is valid and reached the gateway.

## Verification status

| Area | Status |
|------|--------|
| `GET /api/v1/connect/meta` (auth, key scoping, families, defaults, base-URL derivation incl. spoofed headers) | **Verified** — Go unit tests; also exercised with `curl` against a locally built gateway with a seeded DB (401 without token; forwarded headers → `https://ai.example.com`). |
| Snippet generation, copy, OS variants, masked preview | **Verified** in Chromium via Playwright (mocked panel API, plus a real local gateway for the page load / test call). |
| Key never sent to the panel API; not in storage / history state | **Verified** by Playwright network capture (only the explicit Test request carries the key, to `/v1/chat/completions`). |
| Test connection against a real gateway | **Verified up to authentication**: a real key reached the local gateway and got `402 insufficient_quota` (no upstream provider key / quota configured), rendered correctly. A successful completion against a live upstream was **not** exercised. |
| Dark / light theme, en / zh-CN / ja key parity (109 keys each) | Light + dark screenshots reviewed; key parity checked by script. Japanese and Chinese copy was not reviewed by a native speaker. |
| Claude Code / Codex / OpenCode variable and file names | **Verified from vendor docs**, not executed against the real tools. |
| Gemini CLI variable names | **Verified from docs**; the client **cannot** work with this gateway (no native routes). |
| OpenCode older-release schema, GUI client field labels | **Unverified** (from prior knowledge). |
| CC Switch deep link format | **Verified from official docs**; **not** exercised with the app. |
| Claude Code through `/v1/messages` end-to-end (streaming, tools) | **Not tested.** That path belongs to `backend/app/dispatch`, which was being modified concurrently; at the time the page was written the Anthropic handler buffered whole responses. Re-verify with a real Claude Code session after dispatch changes land. |

## Operations

- Set `AI_PANEL_PUBLIC_URL=https://your.domain` (no trailing path needed) whenever the panel runs behind a proxy that doesn't send `X-Forwarded-Proto` / `X-Forwarded-Host`.
- No new tables, migrations or secrets.
