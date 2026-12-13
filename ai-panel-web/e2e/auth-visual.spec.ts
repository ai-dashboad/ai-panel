import { expect, test, type Page } from '@playwright/test'
import { FULL_CONFIG, USER, mockApi, ok, seedGuest, seedSession } from './auth-helpers'

/**
 * Smoke checks for the Discord-style login page in both themes and on narrow screens.
 * Screenshots go to /tmp (never into the repo).
 */

const SHOT_DIR = process.env.AUTH_SHOT_DIR || '/tmp'

async function mockLoginApi(page: Page, config: object = FULL_CONFIG) {
  await mockApi(page, {
    config,
    handlers: {
      'POST /auth/qr/create': () =>
        ok({ code: 'c1', pollToken: 'p1', qrUrl: 'https://ai.example.com/qr-login?code=c1', expiresAt: new Date(Date.now() + 120_000).toISOString() }),
      'GET /auth/qr/status': () => ok({ state: 'pending' }),
    },
  })
}

const MODELS = [
  ...Array.from({ length: 3 }, (_, i) => ({ id: `gpt-${i}`, displayName: `GPT ${i}`, provider: 'openai', enabled: true })),
  ...Array.from({ length: 2 }, (_, i) => ({ id: `claude-${i}`, displayName: `Claude ${i}`, provider: 'anthropic', enabled: true })),
  { id: 'qwen-1', displayName: 'Qwen 1', provider: 'qwen', enabled: true },
  { id: 'hidden-1', displayName: 'Off', provider: 'secretco', enabled: false },
]

const rgb = (page: Page, sel: string, prop = 'backgroundColor') =>
  page.locator(sel).first().evaluate((el, p) => getComputedStyle(el)[p as 'color'], prop)

test.describe('login page visuals', () => {
  test('dark desktop: two columns, QR on the right', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await seedGuest(page, { theme: 'dark' })
    await mockLoginApi(page)
    await page.goto('/login')
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
    await expect(page.getByTestId('qr-svg')).toBeVisible()
    await expect(page.getByTestId('oauth-github')).toBeVisible()

    const form = await page.locator('.auth-main').boundingBox()
    const qr = await page.getByTestId('qr-panel').boundingBox()
    expect(form && qr && qr.x >= form.x + form.width - 1).toBeTruthy() // QR is to the right of the form
    expect(await rgb(page, '.auth-shell')).toBe('rgba(43, 45, 49, 0.78)') // translucent dark glass card
    await page.screenshot({ path: `${SHOT_DIR}/ai-panel-login-dark-desktop.png` })
  })

  test('light theme is readable', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await seedGuest(page, { theme: 'light' })
    await mockLoginApi(page)
    await page.goto('/login')
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
    await expect(page.getByTestId('qr-svg')).toBeVisible()
    expect(await rgb(page, '.auth-shell')).toBe('rgba(255, 255, 255, 0.82)')
    expect(await rgb(page, '.auth-title', 'color')).toBe('rgb(6, 6, 7)')
    // the page background is light too (no dark gradient behind a white card)
    const bg = await page.locator('.auth-page').first().evaluate((el) => getComputedStyle(el).backgroundImage)
    expect(bg).toContain('rgb(230, 233, 255)')
    await page.screenshot({ path: `${SHOT_DIR}/ai-panel-login-light-desktop.png` })
  })

  test('mobile width: single column, no QR, no horizontal scroll', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await seedGuest(page, { theme: 'dark' })
    await mockLoginApi(page)
    await page.goto('/login')
    await expect(page.getByTestId('oauth-github')).toBeVisible()
    await expect(page.getByTestId('qr-panel')).toHaveCount(0) // not even mounted: no QR requests on mobile
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(overflow).toBeLessThanOrEqual(0)
    const box = await page.getByTestId('auth-shell').boundingBox()
    expect(box!.width).toBeLessThanOrEqual(390)
    await page.screenshot({ path: `${SHOT_DIR}/ai-panel-login-mobile.png`, fullPage: true })
  })

  test('resizing across the breakpoint toggles the QR column without breaking the form', async ({ page }) => {
    await page.setViewportSize({ width: 1100, height: 800 })
    await seedGuest(page)
    await mockLoginApi(page)
    await page.goto('/login')
    await expect(page.getByTestId('qr-panel')).toBeVisible()
    await page.getByLabel(/username or email/i).fill('keep-me')
    await page.setViewportSize({ width: 600, height: 800 })
    await expect(page.getByTestId('qr-panel')).toHaveCount(0)
    await expect(page.getByLabel(/username or email/i)).toHaveValue('keep-me')
    await page.setViewportSize({ width: 1100, height: 800 })
    await expect(page.getByTestId('qr-panel')).toBeVisible()
  })

  test('MFA step and single-column pages in light theme (forgot password)', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await seedGuest(page, { theme: 'light' })
    await mockLoginApi(page, { passwordReset: true })
    await page.goto('/forgot-password')
    await expect(page.getByTestId('forgot-page')).toBeVisible()
    expect(await rgb(page, '.auth-shell')).toBe('rgba(255, 255, 255, 0.82)')
  })
})

test.describe('i18n smoke: zh-CN and ja render with no raw keys', () => {
  for (const [lng, signIn] of [
    ['zh-CN', '登录'],
    ['ja', 'ログイン'],
  ] as const) {
    test(`login page in ${lng}`, async ({ page }) => {
      await page.addInitScript((l) => {
        localStorage.setItem(
          'ai-panel-user',
          JSON.stringify({ state: { token: '', language: l, languageExplicit: true, theme: 'dark' }, version: 0 }),
        )
        localStorage.setItem('setupComplete', '1')
      }, lng)
      await mockLoginApi(page)
      await page.goto('/login')
      await expect(page.getByTestId('passkey-btn')).toBeVisible()
      await expect(page.getByTestId('forgot-link')).toBeVisible()
      await expect(page.getByTestId('qr-panel')).toBeVisible()
      const text = await page.locator('main').innerText()
      expect(text).toContain(signIn)
      expect(text).not.toMatch(/\bauth\.[a-zA-Z]+/)
      // no English leftovers from the new UI
      expect(text).not.toMatch(/Welcome back|Forgot your password|Use a passkey|Sign in with QR|Continue with/)
      await page.screenshot({ path: `${SHOT_DIR}/ai-panel-login-${lng}.png` })
    })

    test(`security settings in ${lng}`, async ({ page }) => {
      await seedSession(page)
      await page.addInitScript((l) => {
        const s = JSON.parse(localStorage.getItem('ai-panel-user')!)
        s.state.language = l
        s.state.userInfo.language = l
        localStorage.setItem('ai-panel-user', JSON.stringify(s))
      }, lng)
      await mockApi(page, {
        config: FULL_CONFIG,
        handlers: {
          'GET /users/me': () => ok({ ...USER, language: lng }),
          'GET /users/me/security': () =>
            ok({ hasPassword: true, totpEnabled: true, recoveryCodesRemaining: 4, passkeys: [{ id: '1', name: 'P', createdAt: '2026-01-01T00:00:00Z', lastUsedAt: null }], oauth: [{ provider: 'github', displayName: 'GitHub', linkedAt: '2026-01-01T00:00:00Z' }] }),
          'GET /users/me/security/events': () => ok([{ at: '2026-12-12T10:00:00Z', method: 'password', ip: '1.1.1.1', userAgent: 'UA', newDevice: true, success: true }]),
        },
      })
      await page.goto('/settings/security')
      await expect(page.getByTestId('security-panel')).toBeVisible()
      await expect(page.getByTestId('events-table')).toContainText('1.1.1.1')
      const text = await page.getByTestId('security-panel').innerText()
      expect(text).not.toMatch(/\bsecurity\.[a-zA-Z_]+/)
      expect(text).not.toMatch(/Two-factor authentication|Recent sign-ins|Linked accounts|Passkeys|Enabled/)
    })
  }
})

test.describe('login backdrop provider cards', () => {
  test('cards come from the enabled catalog (names + model counts) and never claim an "online" status', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await seedGuest(page, { theme: 'dark' })
    await mockApi(page, {
      config: FULL_CONFIG,
      handlers: {
        'GET /models': () => ok(MODELS),
        'POST /auth/qr/create': () => ok({ code: 'c1', pollToken: 'p1', qrUrl: 'https://x/qr-login?code=c1', expiresAt: new Date(Date.now() + 120_000).toISOString() }),
        'GET /auth/qr/status': () => ok({ state: 'pending' }),
      },
    })
    await page.goto('/login')
    const backdrop = page.locator('.auth-backdrop')
    await expect(backdrop).toContainText('OpenAI')
    await expect(backdrop).toContainText('3 models')
    await expect(backdrop).toContainText('Anthropic')
    await expect(backdrop).toContainText('2 models')
    await expect(backdrop).toContainText('Qwen')
    await expect(backdrop).not.toContainText(/online/i)
    await expect(backdrop).not.toContainText(/secretco/i) // disabled models are not advertised
    await expect(backdrop).not.toContainText('Gemini') // nothing invented
  })

  test('no catalog (empty or failing) means no cards, and the page still works', async ({ page }) => {
    await seedGuest(page, { theme: 'dark' })
    await mockLoginApi(page) // default mock: /models returns an empty list
    await page.goto('/login')
    await expect(page.getByTestId('qr-svg')).toBeVisible()
    await expect(page.locator('.auth-backdrop__chip')).toHaveCount(0)

    const page2 = await page.context().newPage()
    await seedGuest(page2, { theme: 'dark' })
    await mockApi(page2, { config: FULL_CONFIG, handlers: { 'GET /models': (_c, route) => route.fulfill({ status: 500, body: 'boom' }) } })
    await page2.goto('/login')
    await expect(page2.getByRole('button', { name: /sign in$/i })).toBeVisible()
    await expect(page2.locator('.auth-backdrop__chip')).toHaveCount(0)
  })
})
