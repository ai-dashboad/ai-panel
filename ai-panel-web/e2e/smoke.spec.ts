import { expect, test } from '@playwright/test'

test.describe('console smoke', () => {
  test('login page renders', async ({ page }) => {
    await page.goto('/login')
    await expect(page.getByRole('button', { name: /sign in|login|登录/i })).toBeVisible()
  })

  test('login → models → recharge', async ({ page }) => {
    test.skip(!process.env.E2E_API, 'Set E2E_API=1 with backend on :8080 for full smoke')

    await page.goto('/login')
    await page.getByLabel(/username|email|用户/i).first().fill('admin')
    await page.getByLabel(/password|密码/i).fill('password123')
    await page.getByRole('button', { name: /sign in|login|登录/i }).click()
    await page.waitForURL(/\/(dashboard|models)/, { timeout: 15_000 })

    await page.goto('/models')
    await expect(page.locator('body')).toContainText(/model|模型|GPT|Claude/i, { timeout: 15_000 })

    await page.goto('/recharge')
    await expect(page.locator('body')).toContainText(/SKU|充值|代充|¥|CNY/i, { timeout: 15_000 })
  })
})
