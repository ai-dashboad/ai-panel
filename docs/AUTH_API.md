# Auth API contract (login upgrade)

Single source of truth for the login upgrade (forgot password, TOTP 2FA, passkeys, QR login, OAuth, throttling +
captcha, Discord-style UI). Backend and frontend work in parallel against this file. Additive changes only; if a
contract must change, edit this file in the same change and say so in your report.

Envelope for every endpoint: `{code, message, data, timestamp, requestId}`. Application errors keep the repo
convention (`response.WriteFail(w, 200, bizerr.X, msg)` => HTTP 200 + `code != 200`). Add these codes to
`backend/pkg/errors`: `TooManyRequests = 429`, `CaptchaRequired = 4301`, `MFARequired` is NOT an error (see login).
Frontend decides by `code` + `data`, never by message text. All user-facing strings live in the frontend i18n
(en, zh-CN, ja); backend messages are English and for logs/debug.

`LoginResult` = `{ token, expiresAt, user }` (unchanged shape; every successful login method returns exactly this).

## Capability discovery (public)

`GET /api/v1/auth/config` ->
```json
{ "registration": true,
  "passwordReset": false,              // true only when SMTP is configured
  "passkey": true,                     // true when AI_PANEL_PUBLIC_URL is set (needs a stable origin)
  "qr": true,
  "totp": true,
  "oauth": [ {"id":"github","name":"GitHub"}, {"id":"google","name":"Google"}, {"id":"discord","name":"Discord"} ],
  "captcha": { "provider": "turnstile", "siteKey": "..." } }   // null when not configured
```
The login page shows only what this reports. Providers appear in `oauth` only when their client id+secret are set.

## Configuration (env, all optional)

| Var | Meaning |
|---|---|
| `AI_PANEL_PUBLIC_URL` | external base URL (`https://ai.example.com`); WebAuthn RP ID/origin, OAuth redirect URIs, email links, QR payload |
| `AI_PANEL_SMTP_HOST/PORT/USER/PASSWORD/FROM`, `AI_PANEL_SMTP_TLS=starttls\|tls\|none` | outgoing mail; enables password reset + new-login alerts |
| `AI_PANEL_TURNSTILE_SITE_KEY/_SECRET` | Cloudflare Turnstile captcha |
| `AI_PANEL_OAUTH_{GITHUB,GOOGLE,DISCORD}_CLIENT_ID/_CLIENT_SECRET` | OAuth apps; redirect URI `${PUBLIC_URL}/api/v1/auth/oauth/{provider}/callback` |
| `AI_PANEL_LOGIN_MAX_FAILS` (5), `AI_PANEL_LOGIN_LOCK_SECONDS` (900), `AI_PANEL_LOGIN_CAPTCHA_AFTER` (3) | throttling |

## Password login, throttling, captcha, MFA

`POST /api/v1/auth/login` body `{usernameOrEmail, password, captchaToken?}`:
- success, no MFA: `LoginResult`.
- success, TOTP enabled: `data = {mfaRequired:true, mfaToken, methods:["totp","recovery"]}` (+`"passkey"` is NOT offered here).
  `mfaToken` = 5-minute signed token bound to the user and purpose `mfa`; no session is issued yet.
- wrong credentials: `code 401`, message "Invalid credentials" (identical for unknown user and wrong password).
  After `LOGIN_CAPTCHA_AFTER` failures for this account or IP and captcha configured: `code 4301`,
  `data:{captchaRequired:true}`; the client retries with `captchaToken`.
- locked (>= `MAX_FAILS` within the window): `code 429`, `data:{retryAfter:<seconds>}`; correct passwords are also
  refused while locked. Counters are per lower-cased account and per IP; use the shared limiter backend
  (`pkg/ratelimit`, Redis when configured) so multi-node setups share state. Disabled account: `code 403`.
  (Clarifications from auth-core: errors stay HTTP 200 + envelope `code`; a `Retry-After` header accompanies `429`. The IP counter
  locks at `AI_PANEL_LOGIN_IP_MAX_FAILS`, default 4x `MAX_FAILS`, because many users can share one address; `AI_PANEL_LOGIN_IP_RPM`
  and `AI_PANEL_TRUSTED_PROXY_HOPS` are additional optional vars. Operator details: docs/AUTH.md.)

`POST /api/v1/auth/mfa/verify` `{mfaToken, code?, recoveryCode?}` -> `LoginResult`. Wrong code: `401` (counts toward
the same throttle). A recovery code is single use.

Authenticated (JWT) management, all under `/api/v1/users/me`:
- `GET /security` -> `{hasPassword, totpEnabled, recoveryCodesRemaining, passkeys:[{id,name,createdAt,lastUsedAt}], oauth:[{provider,displayName,linkedAt}]}`
- `POST /2fa/totp/setup` `{password}` -> `{secret, otpauthUrl}` (pending until enabled; RFC 6238, SHA1, 6 digits, 30 s, +-1 step)
- `POST /2fa/totp/enable` `{code}` -> `{recoveryCodes:[10 strings]}` (shown once, stored hashed)
- `POST /2fa/totp/disable` `{password, code}`; `POST /2fa/recovery-codes/regenerate` `{password, code}` -> `{recoveryCodes}`
- Accounts with no usable password (`hasPassword:false`, e.g. OAuth-created) omit `password` in setup/disable/regenerate; the session is the proof. Wrong password/code there: `401`, repeated: `429` (own counter).
- `GET /security/events` -> `data` is an array of the last 20 `{at, method, ip, userAgent, newDevice, success}` (newest first; failed password/code attempts against the account included with `success:false`)

TOTP secrets are encrypted at rest with `pkg/secretbox`. Passwords/recovery codes/reset tokens are only stored hashed.

## Password reset

- `POST /api/v1/auth/password/forgot` `{email, captchaToken?}` -> always `{ok:true}` (no account enumeration; rate limited per IP and per email). Sends a link `${PUBLIC_URL}/reset-password?token=...` (token: 32 random bytes, stored as SHA-256, 30 min, single use). Only available when SMTP **and** `AI_PANEL_PUBLIC_URL` are configured (otherwise `code 503`; `/auth/config` `passwordReset` is true only then). Rate limited: `code 429`; with a captcha configured and many requests, `code 4301`.
- `POST /api/v1/auth/password/reset` `{token, newPassword}` -> `{ok:true}`. Min length as register. Invalid/expired: `code 400`.
- Limitation to document: JWTs are stateless; a reset does not revoke already-issued tokens (note in docs).

### Administrator reset (recovery without e-mail)

- `POST /api/v1/admin/users/{id}/reset-password` (admin only) `{resetMfa?: boolean}` -> `{password, mustChange: true, mfaReset, username}`. `password` is a random 16-character one-time password, returned **once** (`Cache-Control: no-store`). Sets `t_user.must_change_password`, lifts the target's login throttle (keys by username and e-mail), voids pending reset tokens, and with `resetMfa` deletes the TOTP enrolment and recovery codes. Refuses the caller's own id. Does not revoke existing JWTs.
- The user object (`/auth/login` result `user`, `GET /users/me`) carries `mustChangePassword`. `POST /users/me/password` clears it and, while it is set, rejects a new password equal to the old (temporary) one. A normal e-mail reset clears it too.

## Passkeys (WebAuthn, library `github.com/go-webauthn/webauthn`)

- `POST /api/v1/auth/passkey/login/begin` `{usernameOrEmail?}` (omit for discoverable/usernameless) -> `{sessionId, options}` (`options` = WebAuthn `PublicKeyCredentialRequestOptions` JSON)
- `POST /api/v1/auth/passkey/login/finish` `{sessionId, credential}` -> `LoginResult` (passkey is already multi-factor; skips TOTP)
- `POST /api/v1/users/me/passkeys/register/begin` `{name?}` -> `{sessionId, options}`; `.../register/finish` `{sessionId, name, credential}` -> `{id}`
- `DELETE /api/v1/users/me/passkeys/{id}` `{password}` (or TOTP when no password)
Challenge sessions: server side, 5 min, single use (in `pkg/cluster`-aware storage: DB table is fine).

## QR login (logged-in device approves a login on another screen)

- `POST /api/v1/auth/qr/create` -> `{code, pollToken, qrUrl, expiresAt}`; `qrUrl = ${PUBLIC_URL or request origin}/qr-login?code=<code>`; code expires in 2 min.
- `GET /api/v1/auth/qr/status?code=&pollToken=` -> `{state: pending|scanned|approved|denied|expired, device?:{browser,os,ip}}`; on `approved` it returns the `LoginResult` fields in the same `data` ONCE (then the code is consumed). Poll interval 2 s.
- `POST /api/v1/auth/qr/scan` `{code}` (JWT) -> `{device:{browser,os,ip,createdAt}}` marks scanned (shows who is asking).
- `POST /api/v1/auth/qr/approve` `{code}` / `.../deny` (JWT). Approving never reveals the approver's token; it mints a new session for the same user. The approving user's own TOTP is not re-asked (they are already logged in); the new session is recorded as method `qr`.
- Frontend route `/qr-login?code=` (requires login) shows device info + Approve/Deny.

## OAuth (authorization code + PKCE where supported; providers: github, google, discord)

- `GET /api/v1/auth/oauth/{provider}/start?redirect=/dashboard` -> 302 to provider; signed state cookie (HttpOnly, SameSite=Lax, 10 min); `redirect` must be a same-site path.
- `GET /api/v1/auth/oauth/{provider}/callback` -> 302 to the SPA:
  - ok: `/login/callback#token=<jwt>&expiresAt=<rfc3339>&redirect=<path>` (fragment, never in query/logs)
  - MFA needed (only when the account has TOTP): `/login/callback#mfaToken=<t>&redirect=<path>`
  - error: `/login?error=<code>`, codes: `oauth_denied`, `oauth_failed`, `oauth_email_unverified`, `oauth_email_exists` (an existing local account has this email and is not linked: do NOT auto-link; ask the user to sign in and link from settings), `oauth_disabled`.
- First login with an unlinked identity whose provider email is verified and unused creates a user (`Role employee`, random unusable password hash, username from provider login, made unique) and a billing account, like `register`.
- Link/unlink while logged in: `POST /api/v1/users/me/oauth/{provider}/link/start` -> `{url}` (same flow with a link state), `DELETE /api/v1/users/me/oauth/{provider}` (refused when it is the only login method).

### Alternative-login details (auth-alt, additive clarifications)

- Rate-limited anonymous alt endpoints (`passkey/login/*`, `qr/create`, `qr/status`) answer `code 429` with `data:{retryAfter:<seconds>}` and a `Retry-After` header (same shape as login lockout). In demo mode they answer `code 403`.
- Passkeys: user verification is required (PIN/biometric), so passkey login is multi-factor. `usernameOrEmail` for an unknown user (or a user without passkeys) returns decoy options of the same shape (anti enumeration); its `finish` fails with `401`. Challenge reuse/expiry/unknown session: `code 400`. Verification failure or signature-counter rollback (cloned authenticator): `code 401`. `DELETE .../passkeys/{id}` body `{password?, code?}`: accounts with a password must send it (`401` otherwise); password-less accounts send a TOTP/recovery `code` when TOTP is enabled; removing the account's last sign-in method is `409`. `id` is the numeric id returned by `register/finish` and listed in `/users/me/security`.
- QR: `scan` binds the approver; only that same user can `approve`/`deny` (else `403`); a second user scanning an in-use code gets `409`; unknown/expired code `404`. `status` with a wrong `code`/`pollToken` is indistinguishable from `expired` (`{state:"expired"}`). `status.device` is the requesting screen's own browser/os/ip (never the approver's). When approved the response is `{state:"approved", token, expiresAt, user}`; later polls return `expired`. An approved code stays collectable for at least 30 s.
- OAuth additions: error code `oauth_already_linked` (link mode: the external account is linked to another user, or this user already has that provider). In link mode the callback redirects to the `redirect` path given to `link/start` (body `{redirect?}`, default `/settings`) with `?oauth_linked=<provider>` on success or `?oauth_error=<code>` on failure (no token is issued). `oauth_disabled` is also used when the matched account is disabled. The state cookie is `ai_panel_oauth_state` (path `/api/v1/auth/oauth`), cleared by the callback; the state is single use. `redirect` is validated server side (same-site absolute path only, else `/`).
- OAuth-created accounts store the password hash `!unusable$<random>` (`hasUsablePassword()` is false), so password login can never succeed for them until a password is set through the reset flow.

## Login events / new device alert

Every `finishLogin` writes a login event (method, IP, user agent hash, new-device flag by (user, UA-family+IP /24) never seen before). When SMTP is configured and the device is new, email the user ("new sign-in"). Never block on mail errors.

## Security notes shared by all

- Every new anonymous route must be added to `internal/routeaudit` `publicRoutes` with a comment; authenticated ones are `mw.UserOnly(...)`.
- Demo mode (`pkg/demo`): the demo instance is read-only; make sure new mutating routes are blocked or harmless there.
- No secrets, tokens, codes or passwords in logs. Constant-time comparisons. All tokens high-entropy `crypto/rand`.
- DB: portable across sqlite and postgres (see docs/DATABASE.md); new tables only via migrations v2 (auth core) and v3 (auth alt) declared in `internal/data/auth_core_models.go` / `auth_alt_models.go`.
