/**
 * Per-beat real UI footage for Remotion ResaleExplainer.
 * Writes WebM clips into ai-panel-promo/public/footage/
 */
import { test, expect } from '@playwright/test'
import path from 'node:path'
import fs from 'node:fs'
import { fileURLToPath } from 'node:url'

const FOOTAGE_DIR = path.join(
  path.dirname(fileURLToPath(import.meta.url)),
  '../../ai-panel-promo/public/footage',
)

async function setupPromoAuth(page: import('@playwright/test').Page) {
  await page.addInitScript(() => {
    localStorage.setItem('user', JSON.stringify({ token: 'promo-jwt-token', language: 'en' }))
    localStorage.setItem('setupComplete', 'true')
    sessionStorage.setItem(
      'userInfo',
      JSON.stringify({ id: 1, username: 'demo', email: 'demo@aipanel.local', displayName: 'Demo' }),
    )
  })
}

test.describe.configure({ mode: 'serial' })

test.use({
  viewport: { width: 1440, height: 900 },
  video: { mode: 'on', size: { width: 1440, height: 900 } },
})

async function finishClip(page: import('@playwright/test').Page, name: string) {
  fs.mkdirSync(FOOTAGE_DIR, { recursive: true })
  const dest = path.join(FOOTAGE_DIR, name)
  // Must close page before video is finalized
  await page.close()
  const video = page.video()
  if (!video) throw new Error('No video for ' + name)
  await video.saveAs(dest)
  const size = fs.statSync(dest).size
  if (size < 1024) throw new Error(`Footage too small: ${name} (${size} bytes)`)
  console.log(`Saved ${dest} (${size} bytes)`)
}

test('beat catalog', async ({ page }) => {
  await setupPromoAuth(page)
  await page.goto('/models')
  await page.waitForLoadState('networkidle')
  await expect(page.getByTestId('models-ops')).toBeVisible({ timeout: 15000 })
  await expect(page.getByTestId('model-card').first()).toBeVisible()
  await page.waitForTimeout(2500)
  await page.locator('input[placeholder*="Search models"]').fill('claude')
  await page.waitForTimeout(1500)
  await page.locator('input[placeholder*="Search models"]').fill('')
  await page.waitForTimeout(1200)
  await finishClip(page, 'catalog.webm')
})

test('beat pricing', async ({ page }) => {
  await setupPromoAuth(page)
  await page.goto('/models')
  await page.waitForLoadState('networkidle')
  await expect(page.getByTestId('model-card').first()).toBeVisible({ timeout: 15000 })
  const groupBtn = page.locator('.ops-sidebar .filter-item em').first()
  await groupBtn.click()
  await page.waitForTimeout(2000)
  const next = page.locator('.ops-sidebar .filter-item em').nth(1)
  if (await next.isVisible()) {
    await next.click()
    await page.waitForTimeout(1800)
  }
  await page.waitForTimeout(1200)
  await finishClip(page, 'pricing.webm')
})

test('beat providers', async ({ page }) => {
  await setupPromoAuth(page)
  await page.goto('/providers')
  await page.waitForLoadState('networkidle')
  await expect(page.locator('h1')).toContainText(/Provider/i, { timeout: 10000 })
  await page.waitForTimeout(2800)
  await finishClip(page, 'providers.webm')
})

test('beat keys', async ({ page }) => {
  await setupPromoAuth(page)
  await page.goto('/api-keys')
  await page.waitForLoadState('networkidle')
  await expect(page.locator('h1')).toContainText(/API Key/i, { timeout: 10000 })
  await page.waitForTimeout(2500)
  await finishClip(page, 'keys.webm')
})

test('beat usage', async ({ page }) => {
  await setupPromoAuth(page)
  await page.goto('/dashboard')
  await page.waitForLoadState('networkidle')
  await page.waitForTimeout(1800)
  await page.goto('/usage')
  await page.waitForLoadState('networkidle')
  await expect(page.locator('h1')).toContainText(/Usage/i, { timeout: 10000 })
  await page.waitForTimeout(2200)
  await finishClip(page, 'usage.webm')
})
