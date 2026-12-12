import type { Page, Route } from '@playwright/test'

/**
 * Backend mock for the auth contract (docs/AUTH_API.md). Everything goes through `page.route`, so these
 * specs need no backend. Application errors use HTTP 200 + `code != 200`, exactly like the real API.
 */

export const ok = (data: unknown = {}) => ({ code: 200, message: 'Success', data, timestamp: Date.now(), requestId: 'e2e' })
export const fail = (code: number, message: string, data: unknown = null) => ({
  code,
  message,
  data,
  timestamp: Date.now(),
  requestId: 'e2e',
})

export const USER = { id: 1, username: 'alice', email: 'alice@example.com', role: 'employee', status: 1, language: 'en', createdAt: '2026-01-01T00:00:00Z' }
export const LOGIN_RESULT = { token: 'jwt-e2e-token', expiresAt: '2030-01-01T00:00:00Z', user: USER }

export const FULL_CONFIG = {
  registration: false,
  passwordReset: true,
  passkey: true,
  qr: true,
  totp: true,
  oauth: [
    { id: 'github', name: 'GitHub' },
    { id: 'google', name: 'Google' },
    { id: 'discord', name: 'Discord' },
  ],
  captcha: { provider: 'turnstile', siteKey: 'test-site-key' },
}

export interface Call {
  method: string
  path: string
  query: Record<string, string>
  body: any
}

export type Handler = (call: Call, route: Route) => unknown | Promise<unknown>

export interface Mock {
  calls: Call[]
  /** All recorded calls for `METHOD /path`. */
  of: (key: string) => Call[]
}

/**
 * `handlers` keys look like `POST /auth/login` (path relative to /api/v1). A handler returns the envelope
 * (use ok()/fail()). `config === 'fail'` makes GET /auth/config answer HTTP 500.
 */
export async function mockApi(
  page: Page,
  opts: { config?: object | 'fail'; handlers?: Record<string, Handler> } = {},
): Promise<Mock> {
  const calls: Call[] = []
  await page.route('**/api/v1/**', async (route) => {
    const req = route.request()
    const url = new URL(req.url())
    const path = url.pathname.replace(/^\/api\/v1/, '')
    let body: any = undefined
    try {
      body = req.postData() ? JSON.parse(req.postData()!) : undefined
    } catch {
      body = req.postData()
    }
    const call: Call = { method: req.method(), path, query: Object.fromEntries(url.searchParams), body }
    calls.push(call)
    const key = `${req.method()} ${path}`

    const custom = opts.handlers?.[key]
    if (custom) {
      const out = await custom(call, route)
      if (out === undefined) return // handler fulfilled the route itself
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(out) })
    }
    const json = (data: unknown) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(data) })
    if (key === 'GET /system/mode') return json(ok({ mode: 'production' }))
    if (key === 'GET /auth/config') {
      if (opts.config === 'fail') return route.fulfill({ status: 500, contentType: 'text/plain', body: 'boom' })
      return json(ok(opts.config ?? {}))
    }
    if (key === 'GET /users/me') return json(ok(USER))
    if (key === 'GET /system/version') return json(ok({ version: '0.0.0', updateAvailable: false }))
    return json(ok({ list: [], total: 0 }))
  })
  return { calls, of: (key) => calls.filter((c) => `${c.method} ${c.path}` === key) }
}

/** Pre-seed a logged-in session + finished setup wizard. */
export async function seedSession(page: Page, extra: { theme?: 'dark' | 'light' } = {}) {
  await page.addInitScript(
    ({ user, theme }) => {
      localStorage.setItem(
        'ai-panel-user',
        JSON.stringify({
          state: { token: 'jwt-e2e-token', language: 'en', languageExplicit: true, theme, userInfo: user },
          version: 0,
        }),
      )
      localStorage.setItem('setupComplete', '1')
    },
    { user: USER, theme: extra.theme ?? 'dark' },
  )
}

/** Guest with English UI and the setup wizard marked done. */
export async function seedGuest(page: Page, extra: { theme?: 'dark' | 'light' } = {}) {
  await page.addInitScript(
    ({ theme }) => {
      localStorage.setItem(
        'ai-panel-user',
        JSON.stringify({ state: { token: '', language: 'en', languageExplicit: true, theme }, version: 0 }),
      )
      localStorage.setItem('setupComplete', '1')
    },
    { theme: extra.theme ?? 'dark' },
  )
}

export async function storedToken(page: Page): Promise<string> {
  return page.evaluate(() => JSON.parse(localStorage.getItem('ai-panel-user') || '{}').state?.token ?? '')
}

export async function fillCredentials(page: Page, user = 'alice', pass = 'secret-pass') {
  await page.getByLabel(/username or email/i).fill(user)
  await page.getByLabel(/^password$/i).fill(pass)
}
