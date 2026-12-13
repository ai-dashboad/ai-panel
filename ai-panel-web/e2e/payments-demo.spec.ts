import { expect, test } from '@playwright/test'
import { mockApi, ok, USER } from './auth-helpers'

// The public demo answers { masked: true } for payment settings; the page must explain, not crash.
test('payment settings page survives the demo-masked response', async ({ page }) => {
  const admin = { ...USER, role: 'admin' }
  await page.addInitScript(
    ({ user }) => {
      localStorage.setItem(
        'ai-panel-user',
        JSON.stringify({ state: { token: 'jwt-e2e-token', language: 'en', languageExplicit: true, theme: 'dark', userInfo: user }, version: 0 }),
      )
      localStorage.setItem('setupComplete', '1')
    },
    { user: admin },
  )
  await mockApi(page, {
    handlers: {
      'GET /users/me': () => ok(admin),
      'GET /admin/payment/settings': () => ok({ masked: true }),
    },
  })
  await page.goto('/admin/payments')
  await expect(page.getByTestId('payment-settings-page')).toBeVisible()
  await expect(page.getByTestId('payment-masked')).toBeVisible()
  await expect(page.getByText(/unexpected application error/i)).toHaveCount(0)
})
