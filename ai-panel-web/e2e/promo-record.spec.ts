import { expect, test, type Page } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

/**
 * Record real console footage into ai-panel-promo/public/footage/{zh|en}/*.webm
 *
 *   PLAYWRIGHT_BASE_URL=https://ai.dtok.io \
 *   PROMO_RECORD=1 LOCALE=zh-cn \
 *   npx playwright test e2e/promo-record.spec.ts --project=chromium
 */
const locale = (process.env.LOCALE || 'zh-cn').toLowerCase().startsWith('zh') ? 'zh' : 'en'
const enabled = process.env.PROMO_RECORD === '1'
const repoRoot = path.join(path.dirname(fileURLToPath(import.meta.url)), '../..')
const outDir = path.join(repoRoot, 'ai-panel-promo/public/footage', locale)

async function loginAsAdmin(page: Page) {
  await page.goto('/login')
  await page.getByLabel(/username or email|用户名|邮箱/i).fill('admin')
  await page.getByLabel(/^password$|密码/i).fill('password123')
  await page.getByRole('button', { name: /sign in|登录|登 录/i }).click()
  await page.waitForURL(/\/(setup|dashboard)/, { timeout: 30_000 })
  if (page.url().includes('/setup')) {
    await page.getByRole('button', { name: /enter console|进入控制台/i }).click()
    await page.waitForURL(/\/dashboard/, { timeout: 15_000 })
  }
}

async function setLanguage(page: Page, lang: 'zh-cn' | 'en') {
  // Prefer Settings UI so Zustand store updates (avoids persist race with localStorage patch).
  await page.goto('/settings')
  await page.waitForLoadState('networkidle', { timeout: 30_000 }).catch(() => undefined)
  const prefsTab = page.getByRole('tab', { name: /Preferences|偏好/i })
  if (await prefsTab.count()) {
    await prefsTab.click()
  }
  const languageSelect = page.locator('.ant-form-item').filter({ hasText: /Language|语言/i }).locator('.ant-select')
  await languageSelect.click()
  await page.locator('.ant-select-item-option-content').filter({ hasText: lang === 'zh-cn' ? /^中文$/ : /^English$/ }).click()
  await page.waitForTimeout(800)
  // Hard-sync persist + reload once to lock UI chrome.
  await page.evaluate((l) => {
    const key = 'ai-panel-user'
    let parsed: { state?: Record<string, unknown>; version?: number } = {}
    try {
      parsed = JSON.parse(localStorage.getItem(key) || '{}')
    } catch {
      parsed = {}
    }
    const state = { ...(parsed.state || {}), language: l }
    localStorage.setItem(key, JSON.stringify({ ...parsed, state, version: parsed.version ?? 0 }))
  }, lang)
  await page.reload({ waitUntil: 'domcontentloaded' })
  await page.waitForTimeout(1000)
}

test.describe('promo record', () => {
  test.skip(!enabled, 'Set PROMO_RECORD=1 to capture footage')
  test.setTimeout(180_000)

  test(`capture ${locale} console clips`, async ({ browser }) => {
    const lang = locale === 'zh' ? 'zh-cn' : 'en'
    fs.mkdirSync(outDir, { recursive: true })
    const tmpDir = path.join(outDir, '.tmp')
    fs.mkdirSync(tmpDir, { recursive: true })

    const clips: { route: string; file: string }[] = [
      { route: '/models', file: 'catalog.webm' },
      { route: '/models', file: 'pricing.webm' },
      { route: '/providers', file: 'providers.webm' },
      { route: '/api-keys', file: 'keys.webm' },
      { route: '/usage', file: 'usage.webm' },
    ]

    for (const clip of clips) {
      const context = await browser.newContext({
        viewport: { width: 1920, height: 1080 },
        recordVideo: { dir: tmpDir, size: { width: 1920, height: 1080 } },
      })
      const page = await context.newPage()
      await loginAsAdmin(page)
      await setLanguage(page, lang)

      const langPattern =
        lang === 'zh-cn'
          ? /控制台|模型|上游|密钥|用量|仪表|管理/
          : /Console|Models|Providers|API Keys|Usage|Dashboard/
      try {
        await expect(page.locator('body')).toContainText(langPattern, { timeout: 15_000 })
      } catch {
        await setLanguage(page, lang)
        await expect(page.locator('body')).toContainText(langPattern, { timeout: 20_000 })
      }

      await page.goto(clip.route)
      await page.waitForLoadState('networkidle', { timeout: 30_000 }).catch(() => undefined)
      await page.waitForTimeout(3000)
      const body = await page.locator('body').innerText()
      expect(body).not.toMatch(/Request failed:\s*500/i)
      await page.mouse.wheel(0, 420)
      await page.waitForTimeout(1600)
      await page.mouse.wheel(0, -180)
      await page.waitForTimeout(900)

      const video = page.video()
      await page.close()
      await context.close()
      if (!video) throw new Error('no video')
      const tmp = await video.path()
      const dest = path.join(outDir, clip.file)
      fs.copyFileSync(tmp, dest)
      console.log(`Wrote ${dest}`)
    }
  })
})
