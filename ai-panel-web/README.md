# React + TypeScript + Vite

This template provides a minimal setup to get React working in Vite with HMR and some Oxlint rules.

Currently, two official plugins are available:

- [@vitejs/plugin-react](https://github.com/vitejs/vite-plugin-react/blob/main/packages/plugin-react) uses [Oxc](https://oxc.rs)
- [@vitejs/plugin-react-swc](https://github.com/vitejs/vite-plugin-react/blob/main/packages/plugin-react-swc) uses [SWC](https://swc.rs/)

## React Compiler

The React Compiler is not enabled on this template because of its impact on dev & build performances. To add it, see [this documentation](https://react.dev/learn/react-compiler/installation).

## Expanding the Oxlint configuration

If you are developing a production application, we recommend enabling type-aware lint rules by installing `tsrs` and editing `.oxlintrc.json`:

```json
{
  "$schema": "./node_modules/oxlint/configuration_schema.json",
  "plugins": ["react", "typescript", "oxc"],
  "options": {
    "typeAware": true
  },
  "rules": {
    "react/rules-of-hooks": "error",
    "react/only-export-components": ["warn", { "allowConstantExport": true }]
  }
}
```

See the [Oxlint rules documentation](https://oxc.rs/docs/guide/usage/linter/rules) for the full list of rules and categories.

## Login & account security (frontend)

Contract: `docs/AUTH_API.md`. The login page renders only what `GET /api/v1/auth/config` reports (a failing or
empty config means plain password login).

- Pages: `/login` (password, MFA step, passkey, QR panel, OAuth buttons), `/forgot-password`,
  `/reset-password?token=`, `/login/callback` (OAuth fragment), `/qr-login?code=` (approve a QR sign-in),
  `/settings/security` (2FA, passkeys, linked accounts, recent sign-ins).
- Code: `src/api/auth.ts` (API), `src/lib/webauthn.ts` (base64url <-> ArrayBuffer, pure and unit tested),
  `src/lib/turnstile.ts` (script loaded lazily from the config `siteKey`), `src/components/QrCode.tsx`.
- Auth calls never trigger the global 401 logout (a 401 there means "wrong credentials"); errors carry
  `code`/`data` via `ApiError` in `src/api/request.ts`.
- Tests: `npm run test:e2e` runs `e2e/auth-*.spec.ts`, which mock the whole contract with `page.route` (no
  backend needed). `auth-*.unit.spec.ts` are Node-side unit tests (WebAuthn encoding, i18n key parity).
  Login screenshots are written to `/tmp` (override with `AUTH_SHOT_DIR`).
