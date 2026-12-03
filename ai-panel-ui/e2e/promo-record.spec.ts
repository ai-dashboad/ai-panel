/**
 * Record a walkthrough video of real Vue pages.
 * Usage metrics come from /mocks/usage.json; models/keys/providers hit local backends.
 *
 *   npx playwright test e2e/promo-record.spec.ts --project=chromium
 */
import { test, expect } from '@playwright/test'
import path from 'node:path'
import fs from 'node:fs'
import { fileURLToPath } from 'node:url'

const OUT_DIR = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../ai-panel-promo/out')

async function setupPromoAuth(page: import('@playwright/test').Page) {
  // Auth only — do NOT mock feature APIs
  await page.addInitScript(() => {
    localStorage.setItem(
      'user',
      JSON.stringify({ token: 'promo-jwt-token', language: 'en' }),
    )
    localStorage.setItem('setupComplete', 'true')
    sessionStorage.setItem(
      'userInfo',
      JSON.stringify({
        id: 1,
        username: 'demo',
        email: 'demo@aipanel.local',
        displayName: 'Demo Operator',
      }),
    )
  })
}

test.describe.configure({ mode: 'serial' })

test.use({
  viewport: { width: 1440, height: 900 },
  video: {
    mode: 'on',
    size: { width: 1440, height: 900 },
  },
})

test('promo walkthrough — real pages', async ({ page }) => {
  fs.mkdirSync(OUT_DIR, { recursive: true })
  await setupPromoAuth(page)

  // Dashboard (usage mock JSON)
  await page.goto('/dashboard')
  await page.waitForLoadState('networkidle')
  await expect(page.locator('h1')).toContainText(/Dashboard/i)
  await page.waitForTimeout(1800)

  // Models ops (real model worker)
  await page.goto('/models')
  await page.waitForLoadState('networkidle')
  await expect(page.getByTestId('models-ops')).toBeVisible({ timeout: 15000 })
  await expect(page.getByTestId('model-card').first()).toBeVisible({ timeout: 15000 })
  await page.waitForTimeout(1200)

  const groupBtn = page.locator('.ops-sidebar .filter-item em').first()
  if (await groupBtn.isVisible()) {
    await groupBtn.click()
    await page.waitForTimeout(800)
  }

  const openaiBtn = page.locator('.ops-sidebar .filter-item', { hasText: 'OpenAI' }).first()
  if (await openaiBtn.isVisible()) {
    await openaiBtn.click()
    await page.waitForTimeout(900)
  }

  await page.locator('.ops-sidebar .filter-item', { hasText: 'All groups' }).first().click()
  await page.waitForTimeout(600)
  await page.locator('input[placeholder*="Search models"]').fill('claude')
  await page.waitForTimeout(1000)
  await page.locator('input[placeholder*="Search models"]').fill('')
  await page.waitForTimeout(800)

  // Providers (local providers API)
  await page.goto('/providers')
  await page.waitForLoadState('networkidle')
  await expect(page.locator('h1')).toContainText(/Provider/i, { timeout: 10000 })
  await page.waitForTimeout(1600)

  // API Keys (key worker)
  await page.goto('/api-keys')
  await page.waitForLoadState('networkidle')
  await expect(page.locator('h1')).toContainText(/API Key/i, { timeout: 10000 })
  await page.waitForTimeout(1400)

  // Usage (mock JSON)
  await page.goto('/usage')
  await page.waitForLoadState('networkidle')
  await expect(page.locator('h1')).toContainText(/Usage/i, { timeout: 10000 })
  await page.waitForTimeout(2000)

  // Back to models for closing shot
  await page.goto('/models')
  await page.waitForLoadState('networkidle')
  await expect(page.getByTestId('model-card').first()).toBeVisible()
  await page.waitForTimeout(1500)
})

test.afterEach(async ({ page }, testInfo) => {
  const video = page.video()
  if (!video) return
  const src = await video.path()
  const dest = path.join(OUT_DIR, 'ai-panel-real-ui.webm')
  if (src && fs.existsSync(src)) {
    fs.copyFileSync(src, dest)
    // Also keep under test-results name for convenience
    console.log(`Promo video saved to ${dest}`)
  }
  // Attach path in report
  if (fs.existsSync(dest)) {
    await testInfo.attach('promo-video', { path: dest, contentType: 'video/webm' })
  }
})
