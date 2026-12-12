# Sign-in with passkeys, QR codes and OAuth (operator guide)

AI Panel can offer three sign-in methods in addition to username + password. Each one only appears on the login page
when it is configured; `GET /api/v1/auth/config` reports what is on. API contract: [AUTH_API.md](AUTH_API.md).

| Method | Needs | Off when |
|---|---|---|
| Passkey (WebAuthn) | `AI_PANEL_PUBLIC_URL` with `https://` (or `http://localhost`) | URL unset, plain `http` on a real domain |
| QR code login | nothing (uses the public URL for the link when set) | demo mode |
| OAuth: GitHub / Google / Discord | client id **and** secret per provider (+ the public URL, see below) | a provider with only one of the two |

All of them end in the same place as a password login: the account's normal session, one login event in
`/users/me/security/events` and the new-device alert e-mail (when SMTP is configured). **No sign-in method ever bypasses
a disabled account.** Demo instances (`AI_PANEL_MODE=demo`) keep all three off.

## Environment variables

| Variable | Meaning |
|---|---|
| `AI_PANEL_PUBLIC_URL` | External base URL, e.g. `https://ai.example.com` (no path). Passkey RP ID/origin, OAuth redirect URIs, QR links. |
| `AI_PANEL_OAUTH_GITHUB_CLIENT_ID` / `_CLIENT_SECRET` | GitHub OAuth app |
| `AI_PANEL_OAUTH_GOOGLE_CLIENT_ID` / `_CLIENT_SECRET` | Google OAuth client |
| `AI_PANEL_OAUTH_DISCORD_CLIENT_ID` / `_CLIENT_SECRET` | Discord application |

Secrets live only in the environment (never in the database, logs or API responses). `JWT_SECRET` /
`AI_PANEL_SECRET_KEY` must be identical on every node: it signs the OAuth state cookie and derives the passkey decoys.

## OAuth

For every provider the **redirect / callback URL** you register is

```
${AI_PANEL_PUBLIC_URL}/api/v1/auth/oauth/<provider>/callback
# e.g. https://ai.example.com/api/v1/auth/oauth/github/callback
```

The flow is the authorization-code grant with PKCE (S256). Without `AI_PANEL_PUBLIC_URL` the request's own origin is
used for the redirect URI, which is fine for local development (`http://localhost:5173`, proxied to the API) but
should not be relied on in production: set the public URL.

### GitHub
1. GitHub → Settings → Developer settings → **OAuth Apps** → *New OAuth App*.
2. *Homepage URL*: your public URL. *Authorization callback URL*: `…/api/v1/auth/oauth/github/callback`.
3. Generate a client secret. Set `AI_PANEL_OAUTH_GITHUB_CLIENT_ID` / `_CLIENT_SECRET`.
4. Scopes requested: `read:user user:email`. The e-mail is read from `/user/emails` and only the **primary, verified**
   address is accepted (the public profile e-mail is ignored).

### Google
1. Google Cloud Console → *APIs & Services* → **Credentials** → *Create credentials* → *OAuth client ID* → *Web application*
   (configure the consent screen first).
2. *Authorized redirect URIs*: `…/api/v1/auth/oauth/google/callback`.
3. Set `AI_PANEL_OAUTH_GOOGLE_CLIENT_ID` / `_CLIENT_SECRET`. Scopes: `openid email profile`; `email_verified` must be true.

### Discord
1. Discord Developer Portal → *Applications* → *New Application* → **OAuth2**.
2. *Redirects*: add `…/api/v1/auth/oauth/discord/callback`. Copy the client id and reset/copy the client secret.
3. Set `AI_PANEL_OAUTH_DISCORD_CLIENT_ID` / `_CLIENT_SECRET`. Scopes: `identify email`; the account's `verified` flag must be true.

### What happens at sign-in
- **Known identity** (provider + provider user id already linked): signs in as that user. A changed e-mail at the provider
  does not matter. If the account has TOTP 2FA enabled the browser is sent to the MFA step first (no session before it).
- **New identity**: only when the provider says the e-mail is verified *and* no local account uses that e-mail. A user is
  created (role `employee`, unusable random password, username from the provider handle made unique with `-2`, `-3`…),
  plus the billing account, exactly like registration.
- **E-mail already used by a local account**: **never auto-linked** (that would let anyone who controls a matching
  provider account take over the local one). The user lands on `/login?error=oauth_email_exists` and must sign in with
  the password first and link the provider under *Settings → Security*.
- Errors reach the login page as `/login?error=` `oauth_denied` | `oauth_failed` | `oauth_email_unverified` |
  `oauth_email_exists` | `oauth_disabled`. The JWT is delivered in the URL **fragment**
  (`/login/callback#token=…`) so it never reaches server logs, proxies or the `Referer` header.
- The post-login `redirect` is accepted only as a same-site absolute path (`/dashboard?tab=x`); anything with a scheme,
  host, `//`, backslash, space or control character is replaced by `/`.
- Unlinking a provider (Settings) is refused when it is the account's only way to sign in.

Security properties: a one-time server-side state (10 min) plus an HttpOnly, SameSite=Lax, signed cookie must match the
`state` parameter (login CSRF protection); the PKCE verifier never leaves the server; client secrets, authorization codes
and access tokens are never logged or put in error messages.

## Passkeys (WebAuthn)

- WebAuthn binds credentials to a **relying-party ID = the host name of `AI_PANEL_PUBLIC_URL`** and to its exact origin
  (scheme + host + port). Browsers only allow it on **HTTPS** (or `localhost`). So: set `AI_PANEL_PUBLIC_URL=https://ai.example.com`
  and terminate TLS in front of the gateway (Coolify/Caddy/nginx). With plain `http` on a real domain the option is hidden.
- **Changing the domain makes existing passkeys unusable** (they stay in the database but the browser will not offer
  them). Plan the domain before asking users to register passkeys. Users can always fall back to password / OAuth.
- Only one origin is supported (no apex + www at the same time, no related origins).
- Passkeys require user verification (PIN or biometrics), so a passkey sign-in counts as two factors and **skips TOTP**.
  Discoverable (username-less) sign-in works with synced passkeys (iCloud Keychain, Google Password Manager, 1Password…);
  security keys that cannot store resident credentials must use the username field.
- Challenges are stored server-side (table `t_auth_challenge`): 5 minutes, deleted when used (single use, safe with
  several nodes). A signature counter that does not increase (cloned authenticator) is rejected and not stored.
  Authenticators that always report counter 0 (most synced passkeys) are accepted.
- Entering a username that does not exist gives the same-looking challenge as a real one, so the endpoint cannot be used
  to enumerate accounts.
- Removing a passkey needs the account password (or a TOTP/recovery code for password-less OAuth accounts that enabled
  TOTP) and is refused when it is the last sign-in method.
- Attestation is not requested (`none`); the server does not restrict authenticator models.

## QR code login

A person at a *new* screen (the login page) shows a QR code; a device that is already signed in approves it.

1. New screen: `POST /auth/qr/create` → `{code, pollToken, qrUrl}`; shows `qrUrl` as a QR code and polls
   `GET /auth/qr/status?code=…&pollToken=…` every 2 s.
2. Signed-in phone opens `qrUrl` (`/qr-login?code=…`, signs in first if needed): `POST /auth/qr/scan` returns the
   requesting device's browser, OS and IP; the user presses **Approve** or **Deny**.
3. The new screen receives a normal session for the **approving user**, exactly once. The approver's own token is never
   exposed; the new session is logged as method `qr` (with the new screen's IP / user agent) and triggers the new-device
   alert like any login. TOTP is not asked again (the approver is already authenticated).

State machine: `pending → scanned → approved | denied`, `expired` after 2 minutes (an approved code stays collectable for
30 s more), and a collected code is consumed.

Security notes:
- `code` (in the QR) and `pollToken` (only the requesting screen) are 256-bit random values and stored hashed. Knowing
  the code lets you *scan* a request, never *read the result*.
- `approve`/`deny` only work for the same user that scanned (so nobody can approve a code they never looked at), and a
  code can only be scanned by one user.
- **QR phishing ("QRLJacking") remains the inherent risk of this method**: an attacker can show *their* code to a victim and
  hope they press Approve. The approval page therefore shows the requesting browser/OS/IP and must be read, the code
  lives only 2 minutes and the victim receives the new-device e-mail. If your threat model does not accept that, keep
  QR login enabled only for trusted users or put it behind your own policy (it cannot currently be switched off
  independently from the UI; reverse-proxy block `/api/v1/auth/qr/` to disable it).
- `create` is limited to 10 per minute per IP and polling to 240 per minute per IP (shared `pkg/ratelimit`, so
  Redis-backed in clusters). The client IP honours `X-Forwarded-For`/`X-Real-IP` only when the TCP peer is a private
  address (your reverse proxy).

## Database

Migration v3 creates `t_passkey_credential`, `t_auth_challenge`, `t_qr_login`, `t_oauth_identity`, `t_oauth_state`
(SQLite and PostgreSQL). Rolling back to an older binary leaves them in place and unused. Passkey public keys and OAuth
identities are in the database backup; nothing secret is stored in clear (QR codes/poll tokens/challenge ids are SHA-256
digests; OAuth client secrets are never stored).

## Troubleshooting

| Symptom | Cause |
|---|---|
| Passkey button missing | `AI_PANEL_PUBLIC_URL` unset, or `http://` on a non-localhost host |
| "The operation is not allowed / RP ID invalid" in the browser | the page is served from a different host than `AI_PANEL_PUBLIC_URL` |
| `redirect_uri_mismatch` at the provider | callback URL registered at the provider differs from `${PUBLIC_URL}/api/v1/auth/oauth/<provider>/callback` (scheme, host, port, path) |
| `oauth_failed` right after returning from the provider | state cookie lost (callback opened in another browser, cookie blocked, public URL host differs from the one the user started on), or wrong client secret |
| `oauth_email_unverified` | provider account has no verified primary e-mail (GitHub: set/verify a primary e-mail) |
| Provider not listed | only `…_CLIENT_ID` or only `…_CLIENT_SECRET` set |

## Known limits

- Real provider integrations (GitHub/Google/Discord) are covered by tests against a local fake provider only; verify
  your OAuth app once after configuring it.
- JWTs are stateless: approving a QR login or signing in with any method cannot be revoked server-side before expiry.
- One linked account per provider per user; one external account can belong to one local user.
