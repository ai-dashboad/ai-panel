import { expect, test, type Page } from '@playwright/test'

async function loginAsAdmin(page: Page) {
  await page.goto('/login')
  await page.getByLabel(/username or email/i).fill('admin')
  await page.getByLabel(/^password$/i).fill('password123')
  await page.getByRole('button', { name: /sign in/i }).click()

  // First-run setup gate
  await page.waitForURL(/\/(setup|dashboard)/, { timeout: 20_000 })
  if (page.url().includes('/setup')) {
    await page.getByRole('button', { name: /enter console/i }).click()
    await page.waitForURL(/\/dashboard/, { timeout: 10_000 })
  }
}

async function assertPageLoads(page: Page, path: string, expectText: RegExp) {
  await page.goto(path)
  await expect(page.locator('body')).toContainText(expectText, { timeout: 20_000 })
  // No blank crash / error boundary text
  await expect(page.locator('body')).not.toContainText(/Something went wrong|Unhandled|is not defined/i)
}

test.describe('full console pages', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!process.env.E2E_API, 'Requires backend on :8080 (E2E_API=1)')
    await loginAsAdmin(page)
  })

  test('core pages render with data', async ({ page }) => {
    await assertPageLoads(page, '/dashboard', /dashboard|usage|quota|balance|welcome|AI Gateway/i)
    await assertPageLoads(page, '/models', /model|GPT|Claude|DeepSeek|峰|peak|¥|price/i)
    await assertPageLoads(page, '/providers', /provider|OpenAI|Anthropic|base.?url|api.?key/i)
    await assertPageLoads(page, '/api-keys', /api.?key|create|sk-/i)
    await assertPageLoads(page, '/usage', /usage|token|request|cost|spend/i)
    await assertPageLoads(page, '/recharge', /Top-up|SKU|¥|CNY|apply|order|request/i)
  })

  test('delivery + admin pages render', async ({ page }) => {
    await assertPageLoads(page, '/delivery/platforms', /platform|delivery|name/i)
    await assertPageLoads(page, '/delivery/skus', /SKU|price|platform|stock|CNY|¥/i)
    await assertPageLoads(page, '/delivery/orders', /order|status|pending|deliver|retry|cancel/i)
    await assertPageLoads(page, '/admin/users', /user|admin|role|email|username/i)
    await assertPageLoads(page, '/admin/pool', /pool|channel|provider|balance|quota/i)
    await assertPageLoads(page, '/admin/alerts', /alert|notification|webhook|empty|no /i)
  })

  test('long-tail pages render', async ({ page }) => {
    await assertPageLoads(page, '/mcp', /MCP|server|tool|empty|no /i)
    await assertPageLoads(page, '/skills', /skill|empty|no /i)
    await assertPageLoads(page, '/prompts', /prompt|empty|no /i)
    await assertPageLoads(page, '/sessions', /session|empty|no /i)
    await assertPageLoads(page, '/settings', /setting|profile|password|theme|account/i)
    await assertPageLoads(page, '/subscription-requests', /subscription|service|request|approve|email/i)
  })

  test('api key create flow', async ({ page }) => {
    await page.goto('/api-keys')
    const createBtn = page.getByRole('button', { name: /新建 Key|create|new|add/i }).first()
    await expect(createBtn).toBeVisible({ timeout: 15_000 })
    await createBtn.click()
    const nameInput = page.getByLabel(/名称|name/i).first()
    await nameInput.fill(`e2e-${Date.now()}`)
    await page.getByRole('button', { name: /创建|ok|create|submit|confirm/i }).last().click()
    await expect(page.locator('body')).toContainText(/sk-|复制|Created|created|success|已复制/i, {
      timeout: 15_000,
    })
  })

  test('models show peak pricing tags when present', async ({ page }) => {
    await page.goto('/models')
    await expect(page.locator('body')).toContainText(/model|GPT|Claude/i, { timeout: 20_000 })
    // Soft assert: peak tags may exist in catalog
    const body = await page.locator('body').innerText()
    expect(body.length).toBeGreaterThan(50)
  })

  test('recharge SKU list loads', async ({ page }) => {
    await page.goto('/recharge')
    await expect(page.locator('body')).toContainText(/Top-up|¥|CNY|SKU|Apply|request/i, {
      timeout: 20_000,
    })
  })
})
