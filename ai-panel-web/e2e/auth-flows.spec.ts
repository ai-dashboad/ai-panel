import { expect, test } from '@playwright/test'
import { LOGIN_RESULT, fail, fillCredentials, mockApi, ok, seedGuest, seedSession, storedToken } from './auth-helpers'

test.describe('forgot / reset password', () => {
  test.beforeEach(async ({ page }) => {
    await seedGuest(page)
  })

  test('with passwordReset=true the form always shows the generic "if the email exists" message', async ({ page }) => {
    const api = await mockApi(page, {
      config: { passwordReset: true },
      handlers: { 'POST /auth/password/forgot': () => ok({ ok: true }) },
    })
    await page.goto('/login')
    await page.getByTestId('forgot-link').click()
    await expect(page).toHaveURL(/\/forgot-password$/)

    // client-side validation
    await page.getByRole('button', { name: /send reset link/i }).click()
    await expect(page.getByText(/please enter your email/i)).toBeVisible()
    await page.getByLabel(/^email$/i).fill('not-an-email')
    await page.getByRole('button', { name: /send reset link/i }).click()
    await expect(page.getByText(/valid email/i)).toBeVisible()

    await page.getByLabel(/^email$/i).fill('ghost@example.com')
    await page.getByRole('button', { name: /send reset link/i }).click()
    await expect(page.getByTestId('forgot-sent')).toContainText(/if that email exists/i)
    expect(api.of('POST /auth/password/forgot')[0].body).toEqual({ email: 'ghost@example.com' })
    await page.getByRole('link', { name: /back to sign in/i }).click()
    await expect(page).toHaveURL(/\/login$/)
  })

  test('503 (SMTP not configured) is explained', async ({ page }) => {
    await mockApi(page, { config: { passwordReset: true }, handlers: { 'POST /auth/password/forgot': () => fail(503, 'smtp disabled') } })
    await page.goto('/forgot-password')
    await page.getByLabel(/^email$/i).fill('a@example.com')
    await page.getByRole('button', { name: /send reset link/i }).click()
    await expect(page.getByText(/not available on this server/i)).toBeVisible()
  })

  test('429 on forgot shows a countdown', async ({ page }) => {
    await mockApi(page, { config: { passwordReset: true }, handlers: { 'POST /auth/password/forgot': () => fail(429, 'slow down', { retryAfter: 30 }) } })
    await page.goto('/forgot-password')
    await page.getByLabel(/^email$/i).fill('a@example.com')
    await page.getByRole('button', { name: /send reset link/i }).click()
    await expect(page.getByTestId('lock-alert')).toContainText(/try again in (30|29)s/i)
  })

  test('reset page: token required, passwords must match, success returns to /login', async ({ page }) => {
    const api = await mockApi(page, {
      handlers: { 'POST /auth/password/reset': () => ok({ ok: true }) },
    })
    await page.goto('/reset-password')
    await expect(page.getByTestId('reset-missing')).toBeVisible()

    await page.goto('/reset-password?token=tok-abc')
    await page.getByLabel(/^new password$/i).fill('brand-new-pass')
    await page.getByLabel(/confirm new password/i).fill('different-pass')
    await page.getByRole('button', { name: /reset password$/i }).click()
    await expect(page.getByText(/do not match/i)).toBeVisible()
    expect(api.of('POST /auth/password/reset')).toHaveLength(0)

    await page.getByLabel(/confirm new password/i).fill('brand-new-pass')
    await page.getByRole('button', { name: /reset password$/i }).click()
    await page.waitForURL(/\/login$/)
    expect(api.of('POST /auth/password/reset')[0].body).toEqual({ token: 'tok-abc', newPassword: 'brand-new-pass' })
  })

  test('an invalid or expired token (400) is reported', async ({ page }) => {
    await mockApi(page, { handlers: { 'POST /auth/password/reset': () => fail(400, 'invalid token') } })
    await page.goto('/reset-password?token=old')
    await page.getByLabel(/^new password$/i).fill('brand-new-pass')
    await page.getByLabel(/confirm new password/i).fill('brand-new-pass')
    await page.getByRole('button', { name: /reset password$/i }).click()
    await expect(page.getByTestId('reset-error')).toContainText(/invalid or has expired/i)
    await expect(page).toHaveURL(/\/reset-password/)
  })
})

test.describe('QR login panel', () => {
  test.beforeEach(async ({ page }) => {
    await seedGuest(page)
  })

  const future = () => new Date(Date.now() + 120_000).toISOString()

  test('pending -> scanned -> approved logs in (polls every 2s)', async ({ page }) => {
    let polls = 0
    const api = await mockApi(page, {
      config: { qr: true },
      handlers: {
        'POST /auth/qr/create': () =>
          ok({ code: 'code-1', pollToken: 'poll-1', qrUrl: 'http://127.0.0.1:5173/qr-login?code=code-1', expiresAt: future() }),
        'GET /auth/qr/status': () => {
          polls++
          if (polls === 1) return ok({ state: 'pending' })
          if (polls === 2) return ok({ state: 'scanned', device: { browser: 'Chrome', os: 'macOS', ip: '1.1.1.1' } })
          return ok({ state: 'approved', ...LOGIN_RESULT })
        },
      },
    })
    await page.goto('/login')
    const panel = page.getByTestId('qr-panel')
    await expect(panel).toHaveAttribute('data-state', 'pending')
    await expect(page.getByTestId('qr-svg')).toBeVisible()
    await expect(panel.getByText(/scan this code/i)).toBeVisible()

    await expect(panel).toHaveAttribute('data-state', 'scanned', { timeout: 6000 })
    await expect(panel.getByText(/confirm the sign-in on your phone/i)).toBeVisible()
    await expect(page.getByTestId('qr-svg')).toHaveCount(0)

    await page.waitForURL(/\/dashboard/, { timeout: 8000 })
    expect(await storedToken(page)).toBe('jwt-e2e-token')
    const statusCalls = api.of('GET /auth/qr/status')
    expect(statusCalls).toHaveLength(3)
    expect(statusCalls[0].query).toEqual({ code: 'code-1', pollToken: 'poll-1' })
    expect(api.of('POST /auth/qr/create')).toHaveLength(1)
  })

  test('the QR image encodes the qrUrl', async ({ page }) => {
    await mockApi(page, {
      config: { qr: true },
      handlers: {
        'POST /auth/qr/create': () => ok({ code: 'c', pollToken: 'p', qrUrl: 'https://ai.example.com/qr-login?code=c', expiresAt: future() }),
        'GET /auth/qr/status': () => ok({ state: 'pending' }),
      },
    })
    await page.goto('/login')
    const svg = page.getByTestId('qr-svg')
    await expect(svg).toBeVisible()
    // A real QR (version >= 2 for this payload): a square grid with many dark modules.
    const info = await svg.evaluate((el) => {
      const vb = (el.getAttribute('viewBox') || '').split(' ').map(Number)
      const d = el.querySelector('path')!.getAttribute('d')!
      return { size: vb[2], modules: (d.match(/M/g) || []).length }
    })
    expect(info.size).toBeGreaterThanOrEqual(29)
    expect(info.modules).toBeGreaterThan(200)
  })

  test('denied/expired show a refresh button that creates a new code', async ({ page }) => {
    let creates = 0
    const api = await mockApi(page, {
      config: { qr: true },
      handlers: {
        'POST /auth/qr/create': () => {
          creates++
          return ok({ code: `code-${creates}`, pollToken: `poll-${creates}`, qrUrl: `http://127.0.0.1:5173/qr-login?code=code-${creates}`, expiresAt: future() })
        },
        'GET /auth/qr/status': (c) => ok({ state: c.query.code === 'code-1' ? 'denied' : 'pending' }),
      },
    })
    await page.goto('/login')
    const panel = page.getByTestId('qr-panel')
    await expect(panel).toHaveAttribute('data-state', 'denied', { timeout: 6000 })
    await expect(panel.getByText(/request was denied/i)).toBeVisible()
    await page.getByTestId('qr-refresh').click()
    await expect(panel).toHaveAttribute('data-state', 'pending')
    expect(api.of('POST /auth/qr/create')).toHaveLength(2)
    // polling the old code stopped
    expect(api.of('GET /auth/qr/status').filter((c) => c.query.code === 'code-1')).toHaveLength(1)
  })

  test('an expired code state is shown', async ({ page }) => {
    await mockApi(page, {
      config: { qr: true },
      handlers: {
        'POST /auth/qr/create': () => ok({ code: 'c', pollToken: 'p', qrUrl: 'http://x/qr-login?code=c', expiresAt: future() }),
        'GET /auth/qr/status': () => ok({ state: 'expired' }),
      },
    })
    await page.goto('/login')
    await expect(page.getByTestId('qr-panel')).toHaveAttribute('data-state', 'expired', { timeout: 6000 })
    await expect(page.getByText(/has expired/i)).toBeVisible()
  })

  test('a failed create shows an error and a retry', async ({ page }) => {
    await mockApi(page, {
      config: { qr: true },
      handlers: { 'POST /auth/qr/create': () => fail(500, 'boom') },
    })
    await page.goto('/login')
    await expect(page.getByTestId('qr-panel')).toHaveAttribute('data-state', 'error')
    await expect(page.getByTestId('qr-refresh')).toBeVisible()
    // The password form keeps working.
    await expect(page.getByLabel(/username or email/i)).toBeVisible()
  })
})

test.describe('/qr-login approval page', () => {
  const device = { browser: 'Firefox 130', os: 'Windows 11', ip: '203.0.113.9', createdAt: '2026-12-12T10:00:00Z' }

  test('shows the requesting device; Approve posts the code', async ({ page }) => {
    await seedSession(page)
    const api = await mockApi(page, {
      handlers: {
        'POST /auth/qr/scan': () => ok({ device }),
        'POST /auth/qr/approve': () => ok({}),
      },
    })
    await page.goto('/qr-login?code=code-77')
    // the device block describes the *requesting* screen, not the user's own device
    await expect(page.getByRole('heading', { name: /device requesting sign-in/i })).toBeVisible()
    await expect(page.getByText(/another device is asking to sign in/i)).toBeVisible()
    const info = page.getByTestId('qr-device')
    await expect(info).toContainText('Firefox 130')
    await expect(info).toContainText('Windows 11')
    await expect(info).toContainText('203.0.113.9')
    expect(api.of('POST /auth/qr/scan')[0].body).toEqual({ code: 'code-77' })

    await page.getByTestId('qr-approve').click()
    await expect(page.getByTestId('qr-approved')).toBeVisible()
    expect(api.of('POST /auth/qr/approve')[0].body).toEqual({ code: 'code-77' })
    expect(api.of('POST /auth/qr/deny')).toHaveLength(0)
  })

  test('Deny posts to /deny', async ({ page }) => {
    await seedSession(page)
    const api = await mockApi(page, {
      handlers: { 'POST /auth/qr/scan': () => ok({ device }), 'POST /auth/qr/deny': () => ok({}) },
    })
    await page.goto('/qr-login?code=code-78')
    await page.getByTestId('qr-deny').click()
    await expect(page.getByTestId('qr-denied')).toBeVisible()
    expect(api.of('POST /auth/qr/deny')[0].body).toEqual({ code: 'code-78' })
    expect(api.of('POST /auth/qr/approve')).toHaveLength(0)
  })

  test('an invalid or expired code is reported', async ({ page }) => {
    await seedSession(page)
    await mockApi(page, { handlers: { 'POST /auth/qr/scan': () => fail(400, 'invalid code') } })
    await page.goto('/qr-login?code=dead')
    await expect(page.getByTestId('qr-invalid')).toBeVisible()
    await expect(page.getByTestId('qr-approve')).toHaveCount(0)
  })

  test('without a session: sign in first, then come back to the same request', async ({ page }) => {
    await seedGuest(page)
    const api = await mockApi(page, {
      handlers: {
        'POST /auth/login': () => ok(LOGIN_RESULT),
        'POST /auth/qr/scan': () => ok({ device }),
      },
    })
    await page.goto('/qr-login?code=code-99')
    await expect(page).toHaveURL(/\/login$/)
    expect(api.of('POST /auth/qr/scan')).toHaveLength(0)
    await fillCredentials(page)
    await page.getByRole('button', { name: /sign in$/i }).click()
    await page.waitForURL(/\/qr-login\?code=code-99$/)
    await expect(page.getByTestId('qr-device')).toContainText('Firefox 130')
    expect(api.of('POST /auth/qr/scan')[0].body).toEqual({ code: 'code-99' })
  })
})
