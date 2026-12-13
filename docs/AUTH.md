# Sign-in security (operator guide)

How the password sign-in hardening works and how to configure it: brute-force lock-out, captcha, TOTP two-factor
authentication with recovery codes, "forgot password" by e-mail and new-device alerts. The API contract for clients is
[AUTH_API.md](AUTH_API.md). Passkeys, QR sign-in and OAuth are described there too.

Nothing here is required. With **no configuration** you get: lock-out after failed passwords, TOTP for users who enable
it, login history. Captcha, password reset and e-mail alerts stay off until you configure Turnstile / SMTP.

## Environment variables

| Variable | Default | Meaning |
|---|---|---|
| `AI_PANEL_PUBLIC_URL` | unset | External base URL, e.g. `https://ai.example.com`. **Required for password reset** (it is the only source for the link in the e-mail; the `Host` header is never used, which prevents reset-link poisoning). Also used by passkeys / OAuth. |
| `AI_PANEL_SMTP_HOST` / `_PORT` / `_USER` / `_PASSWORD` / `_FROM` | unset | Outgoing mail. Host and `FROM` (`noreply@example.com` or `AI Panel <noreply@example.com>`) enable the mail features. Port defaults to 587 (465 for `tls`). |
| `AI_PANEL_SMTP_TLS` | `starttls` | `starttls` (refuses to continue without STARTTLS), `tls` (implicit TLS, port 465) or `none` (only for a trusted local relay; credentials are then only sent to localhost). Every step has a timeout (10 s per step, 30 s per mail). |
| `AI_PANEL_TURNSTILE_SITE_KEY` / `_SECRET` | unset | Cloudflare Turnstile. Both needed. The site key is public and is reported by `GET /api/v1/auth/config`. |
| `AI_PANEL_LOGIN_MAX_FAILS` | `5` | Failed attempts per account before it is locked. |
| `AI_PANEL_LOGIN_LOCK_SECONDS` | `900` | Lock length, and also the counting window (fixed window that starts with the first failure). |
| `AI_PANEL_LOGIN_CAPTCHA_AFTER` | `3` | Failures (per account or per IP) after which a captcha is demanded, **only if Turnstile is configured**. |
| `AI_PANEL_LOGIN_IP_MAX_FAILS` | `4 x MAX_FAILS` | Failed attempts per client IP before that IP is locked. Higher than the account limit on purpose: offices and schools share one address. |
| `AI_PANEL_LOGIN_IP_RPM` | `120` | Hard cap of password / MFA / reset attempts per minute per IP (cheap protection against bcrypt CPU exhaustion). |
| `AI_PANEL_TRUSTED_PROXY_HOPS` | `1` | How many reverse proxies in front of the gateway append to `X-Forwarded-For` (see *Client IP*). |
| `AI_PANEL_SECRET_KEY` (or `JWT_SECRET`) | - | Key material that seals TOTP secrets at rest (AES-256-GCM, `pkg/secretbox`). **Set one of them**: without key material the secret is stored unencrypted (the same behaviour as every other sealed secret in the panel). |

## Password sign-in: lock-out and captcha

`POST /api/v1/auth/login`

* Failures are counted **per lower-cased account string** (what was typed) and **per client IP**. Unknown accounts are
  counted exactly like existing ones, so lock-out does not reveal which accounts exist.
* At `MAX_FAILS` the account is locked for `LOCK_SECONDS`; the answer is `code 429` with `data.retryAfter` (seconds) and a
  `Retry-After` header. **A correct password is refused while locked.** Requests refused because of the lock are *not*
  counted, so hammering a victim's account cannot extend its lock.
* Unknown user and wrong password return the same `401 Invalid credentials` and cost the same single bcrypt comparison
  (a dummy hash is compared for unknown accounts), so neither the body nor the timing tells them apart.
* With Turnstile configured, after `CAPTCHA_AFTER` failures for the account or the IP the answer is `code 4301` with
  `data.captchaRequired: true` (also returned right when the failing attempt crosses the threshold); the client repeats
  the request with `captchaToken`. A Turnstile outage fails closed (4301 keeps being returned).
* A successful sign-in clears the account counters (not the IP counter). The login that is only half done because TOTP is
  pending does **not** clear them.
* Disabled accounts get `403` (only after the correct password, nothing is revealed otherwise).

Where the counters live: table `t_login_throttle` in the application database, so every node sharing the database shares
the lock (SQLite single node, or PostgreSQL multi node). The `pkg/ratelimit` limiter (Redis-backed when
`AI_PANEL_REDIS_URL` is set, see [CLUSTER_STATE.md](CLUSTER_STATE.md)) additionally caps raw attempts per minute per IP.
That limiter's window is a fixed 60 s, which is why the minutes-long lock itself needs durable counters. If Redis is down
with `AI_PANEL_REDIS_FAILMODE=closed`, these endpoints answer `503`.

Trade-off to know: anyone can lock a *known* account by failing `MAX_FAILS` times (the usual cost of account lock-out). The
lock lasts `LOCK_SECONDS` and the real owner can still reset the password by e-mail, which also lifts the lock. Lower
`MAX_FAILS` is stricter, a higher one is friendlier.

### Client IP

IP counters need the real client address. `X-Forwarded-For` / `X-Real-IP` are honoured **only when the TCP peer is a
private or loopback address** (your own reverse proxy), and the entry `AI_PANEL_TRUSTED_PROXY_HOPS` positions from the
right is used (everything left of it is client-controlled and spoofable). One proxy (Coolify/Traefik, nginx, Caddy):
leave the default `1`. Cloudflare in front of a proxy: set `2`. A peer with a public address is never allowed to override
its address by header. If you expose the gateway directly, nothing needs to be set.

## Two-factor authentication (TOTP)

* Standard RFC 6238 (HMAC-SHA1, 6 digits, 30 s step, +-1 step tolerance), compatible with Google Authenticator, 1Password,
  Authy, Aegis... Implemented with the standard library (no new dependency).
* Setup (Security settings): `POST /users/me/2fa/totp/setup {password}` returns the secret and an `otpauth://` URL, which
  stays *pending* until `POST /users/me/2fa/totp/enable {code}` succeeds; only then 2FA is active and **10 recovery codes**
  are returned. They are shown once and stored as SHA-256 hashes; each works exactly once.
* A code is single use: the time step that was accepted is remembered, so an observed code cannot be replayed.
* Sign-in with 2FA: password OK -> `{mfaRequired:true, mfaToken, methods}` (no session yet) -> `POST /auth/mfa/verify`.
  The `mfaToken` is a signed token valid for **5 minutes** with purpose `mfa`; it is **not** accepted as a session by any
  other endpoint (the session parser rejects scoped tokens; there is a test for `/users/me`).
* Wrong codes use the same throttle as passwords (same account counter, plus the IP counter) and lock the same way. Logging
  in again with the correct password does not reset that counter.
* Disabling 2FA or regenerating recovery codes needs the password **and** a current code (or a recovery code). Wrong
  passwords/codes on these settings endpoints are throttled on their own counter (so a stolen session token cannot be used
  to guess the password, and cannot lock the owner out of signing in).
* Accounts without a password (created through OAuth) cannot be asked for one: for them the logged-in session is the
  proof when starting setup, and a TOTP/recovery code is required to disable.
* Lost device **and** recovery codes: there is no self-service path (by design). An operator with database access can
  delete the user's rows from `t_user_totp` and `t_recovery_code`.
* A password reset by e-mail does **not** turn 2FA off.

## Forgot / reset password

Available only when SMTP is configured **and** `AI_PANEL_PUBLIC_URL` is set (`GET /auth/config` -> `passwordReset`);
otherwise `POST /auth/password/forgot` answers `503`.

* `POST /auth/password/forgot {email}` always returns `{ok:true}` for a well-formed address, whether or not an account
  exists. The lookup, token creation and mail delivery happen in the background so response time does not leak existence.
* Limits (independent of whether the account exists): 10 requests/min per IP and 3/min per address (`429`); after
  `CAPTCHA_AFTER` requests within an hour for the same IP or address a captcha is demanded (when Turnstile is configured);
  at most 5 reset mails per account per hour (the rest are silently dropped).
* The link is `${AI_PANEL_PUBLIC_URL}/reset-password?token=...`. The token is 32 random bytes, stored only as SHA-256,
  valid 30 minutes and single use. Using it also invalidates the account's other outstanding reset links and lifts failed
  login locks. The owner gets a "password changed" notice.
* `POST /auth/password/reset {token, newPassword}`: 6-72 bytes (same minimum as registration; 72 is bcrypt's limit).
  Invalid, expired or used tokens all answer `400`.
* **Limitation: sessions are stateless JWTs and are not revoked.** A reset (or a normal password change) does not log out
  tokens that were already issued; they stay valid until they expire (72 h, fixed in code). If you suspect a
  compromise, rotate `JWT_SECRET` (which signs everyone out). Revocation would need a token-version column and a check on
  every request and is not part of this release.

## Locked out / forgot the password (recovery loop)

Whatever the setup, a user who cannot sign in has a way back, and every way lifts the failed-login lock:

| Situation | What to do |
|---|---|
| E-mail reset configured | "Forgot password?" on the login page (above). |
| No e-mail reset, ordinary user | The login page still shows "Forgot password?"; it explains that an administrator resets the password. **Console -> Users -> Reset password** generates a random one-time password (shown once, `Cache-Control: no-store`), sets `must_change_password`, lifts the account's login lock, voids pending reset links and, if ticked, turns two-factor off (lost authenticator). The user signs in and the console asks for a new password (banner linking to Settings -> Security); keeping the temporary one is refused. Administrators cannot reset themselves here. Every reset is logged as `admin_password_reset` (who, whom; never the password). |
| The administrator is locked out / lost the password | On the server: `ai-panel passwd [user] [--reset-mfa]` (`gateway admin-reset-password --user U [--reset-mfa]`). Lifts that account's lock and the force-change flag; `--reset-mfa` removes 2FA. |

The "must change" prompt is a **soft prompt**: sessions are stateless JWTs, so the console nags but the API does not refuse
other calls until the password is changed, and a reset does not sign out sessions that already exist (see the limitation above).

## Login history and new-device alerts

Every successful sign-in (any method: password, mfa, passkey, qr, oauth) and every failed password/code attempt against an
existing account is stored in `t_login_event` (time, method, IP, User-Agent, new-device flag; 180 days kept). Users see the
last 20 under `GET /users/me/security/events`.

A device is "new" when no earlier successful sign-in of that user had the same **browser family + OS** (no version
numbers, so browser updates do not count) and the same **network** (IPv4 /24, IPv6 /64). On a new device with SMTP
configured the user gets an e-mail (English or Chinese, by their language setting). The very first sign-in of an account
is never alerted. Mail errors are logged (without addresses or bodies) and never block the sign-in. Not recorded in demo mode.

## Secrets and logging

Passwords, recovery codes and reset tokens are only stored hashed; TOTP secrets sealed. None of them, nor captcha tokens or
SMTP credentials, are written to logs or error messages. Anonymous endpoints added here: `GET /auth/config`,
`POST /auth/mfa/verify`, `POST /auth/password/forgot`, `POST /auth/password/reset` (all in the route-audit allow list).

## Demo instances

`AI_PANEL_MODE=demo` blocks every new write endpoint (403, same as all other writes) and does not record login events.

## Database

Migration v2 creates `t_login_event`, `t_login_throttle`, `t_account_recovery_token`, `t_user_totp`, `t_recovery_code`
(portable on SQLite and PostgreSQL). **Rolling the binary back restores the program, not the data**: the tables stay; an
older binary ignores them. Back up before upgrading as for any release with a migration ([DATABASE.md](DATABASE.md)).

## Known limits

* Account lock-out can be used to lock a known account for `LOCK_SECONDS` (see above).
* The throttle fails *open* if the counter table cannot be read or written (a database outage would stop sign-in anyway).
* Counters are per typed identifier: an attacker can alternate username and e-mail for one account and get `MAX_FAILS`
  tries for each; the per-IP counter bounds that.
* The `mfaToken` is not single use (it expires after 5 minutes, and every code/recovery code that could complete it is).
* Tested on SQLite and PostgreSQL 17 (`go test`), not on MySQL. Turnstile and SMTP are tested against local fakes, not
  against Cloudflare or a real mail provider.
