import { expect, test } from '@playwright/test'
import { fail, mockApi, ok, seedGuest, USER } from './auth-helpers'

// The login-failure recovery loop (docs/AUTH.md "Recovery"): forgot link -> help card -> administrator reset
// -> temporary password -> "choose a new password" prompt -> cleared.

test.describe('forgot password without email reset', () => {
  test.beforeEach(async ({ page }) => {
    await seedGuest(page)
  })

  test('login always links to a way out; the help card replaces the dead form', async ({ page }) => {
    await mockApi(page, { config: { passwordReset: false } })
    await page.goto('/login')
    await page.getByTestId('forgot-link').click()
    await expect(page).toHaveURL(/\/forgot-password$/)
    const help = page.getByTestId('forgot-admin-help')
    await expect(help).toBeVisible()
    await expect(help).toContainText(/ask an administrator/i)
    await expect(help).toContainText('ai-panel passwd admin')
    await expect(help).toContainText('--reset-mfa')
    await expect(page.getByLabel(/^email$/i)).toHaveCount(0)
    await page.getByRole('link', { name: /back to sign in/i }).click()
    await expect(page).toHaveURL(/\/login$/)
  })

  test('with email reset enabled the form is shown instead', async ({ page }) => {
    await mockApi(page, { config: { passwordReset: true } })
    await page.goto('/forgot-password')
    await expect(page.getByLabel(/^email$/i)).toBeVisible()
    await expect(page.getByTestId('forgot-admin-help')).toHaveCount(0)
  })
})

test.describe('administrator reset', () => {
  const ADMIN = { ...USER, id: 1, username: 'root', role: 'admin' }

  test('Users page: generate, show once, gone after closing; self is not resettable', async ({ page }) => {
    await page.addInitScript(
      ({ user }) => {
        localStorage.setItem(
          'ai-panel-user',
          JSON.stringify({ state: { token: 'jwt-e2e-token', language: 'en', languageExplicit: true, theme: 'dark', userInfo: user }, version: 0 }),
        )
        localStorage.setItem('setupComplete', '1')
      },
      { user: ADMIN },
    )
    const api = await mockApi(page, {
      handlers: {
        'GET /users/me': () => ok(ADMIN),
        'GET /admin/users': () =>
          ok([
            { id: 1, username: 'root', email: 'root@example.com', role: 'admin', status: 1, balance: 0, totalGranted: 0, totalSpent: 0 },
            { id: 7, username: 'bob', email: 'bob@example.com', role: 'employee', status: 1, balance: 5, totalGranted: 5, totalSpent: 0 },
          ]),
        'POST /admin/users/7/reset-password': (c) =>
          ok({ password: 'Tmp-Pass-ABCD-2345', mustChange: true, mfaReset: !!c.body.resetMfa, username: 'bob' }),
      },
    })
    await page.goto('/admin/users')
    await expect(page.getByTestId('reset-pw-1')).toBeDisabled()
    await page.getByTestId('reset-pw-7').click()
    await page.getByTestId('reset-mfa').click()
    await page.getByTestId('reset-confirm').click()
    await expect(page.getByTestId('reset-result').locator('input')).toHaveValue('Tmp-Pass-ABCD-2345')
    await expect(page.getByTestId('reset-result')).toContainText(/shown only once/i)
    expect(api.of('POST /admin/users/7/reset-password')[0].body).toEqual({ resetMfa: true })
    await page.getByTestId('reset-close').click()
    await expect(page.getByTestId('reset-result')).toHaveCount(0)
    // reopening starts from the confirmation step, never from the old password
    await page.getByTestId('reset-pw-7').click()
    await expect(page.getByTestId('reset-password-value')).toHaveCount(0)
    await expect(page.getByTestId('reset-confirm')).toBeVisible()
  })

  test('a failed reset is reported and nothing is shown', async ({ page }) => {
    await page.addInitScript(
      ({ user }) => {
        localStorage.setItem(
          'ai-panel-user',
          JSON.stringify({ state: { token: 'jwt-e2e-token', language: 'en', languageExplicit: true, theme: 'dark', userInfo: user }, version: 0 }),
        )
        localStorage.setItem('setupComplete', '1')
      },
      { user: ADMIN },
    )
    await mockApi(page, {
      handlers: {
        'GET /users/me': () => ok(ADMIN),
        'GET /admin/users': () =>
          ok([{ id: 7, username: 'bob', email: 'bob@example.com', role: 'employee', status: 1, balance: 0, totalGranted: 0, totalSpent: 0 }]),
        'POST /admin/users/7/reset-password': () => fail(500, 'boom'),
      },
    })
    await page.goto('/admin/users')
    await page.getByTestId('reset-pw-7').click()
    await page.getByTestId('reset-confirm').click()
    await expect(page.getByTestId('reset-password-value')).toHaveCount(0)
    await expect(page.getByTestId('reset-confirm')).toBeVisible()
  })
})

test.describe('temporary password prompt', () => {
  test('banner after an administrator reset; changing the password clears it', async ({ page }) => {
    let must = true
    await page.addInitScript(
      ({ user }) => {
        localStorage.setItem(
          'ai-panel-user',
          JSON.stringify({ state: { token: 'jwt-e2e-token', language: 'en', languageExplicit: true, theme: 'dark', userInfo: user }, version: 0 }),
        )
        localStorage.setItem('setupComplete', '1')
      },
      { user: { ...USER, mustChangePassword: true } },
    )
    const api = await mockApi(page, {
      handlers: {
        'GET /users/me': () => ok({ ...USER, mustChangePassword: must }),
        'GET /users/me/security': () => ok({ hasPassword: true, totpEnabled: false, recoveryCodesRemaining: 0, passkeys: [], oauth: [] }),
        'POST /users/me/password': () => {
          must = false
          return ok({})
        },
      },
    })
    await page.goto('/dashboard')
    const banner = page.getByTestId('must-change-banner')
    await expect(banner).toBeVisible()
    await banner.getByRole('button', { name: /change password/i }).click()
    await expect(page).toHaveURL(/\/settings\/security$/)
    await page.getByLabel(/current password/i).fill('Tmp-Pass-ABCD-2345')
    await page.getByLabel(/^new password$/i).fill('brand-new-pass-9')
    await page.getByLabel(/confirm/i).first().fill('brand-new-pass-9')
    await page.getByRole('button', { name: /change password|update password|save/i }).last().click()
    await expect(banner).toHaveCount(0)
    expect(api.of('POST /users/me/password')[0].body).toMatchObject({ oldPassword: 'Tmp-Pass-ABCD-2345', newPassword: 'brand-new-pass-9' })
  })
})
