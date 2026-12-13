import { expect, test } from '@playwright/test'
import { mockApi, seedGuest, seedSession } from './auth-helpers'

/**
 * Intranet / air-gapped installs: the console must not call out to any other host
 * (fonts, telemetry, CDNs). Every request the browser makes has to stay on the app's own origin.
 */

const PAGES = ['/login', '/pricing', '/dashboard', '/providers', '/settings', '/admin/support']

test.describe('offline / intranet', () => {
  test('no page requests anything from another host', async ({ page, baseURL }) => {
    const origin = new URL(baseURL ?? 'http://127.0.0.1:5173').origin
    const foreign: string[] = []
    page.on('request', (req) => {
      const u = req.url()
      if (u.startsWith('data:') || u.startsWith('blob:') || u.startsWith('about:')) return
      if (new URL(u).origin !== origin) foreign.push(u)
    })
    await seedSession(page)
    await mockApi(page)
    for (const path of PAGES) {
      await page.goto(path)
      await page.waitForLoadState('networkidle')
    }
    // a signed-out visit too (login uses a different shell)
    const guest = await page.context().newPage()
    guest.on('request', (req) => {
      const u = req.url()
      if (!u.startsWith('data:') && !u.startsWith('blob:') && new URL(u).origin !== origin) foreign.push(u)
    })
    await seedGuest(guest, { theme: 'light' })
    await mockApi(guest)
    await guest.goto('/login')
    await guest.waitForLoadState('networkidle')
    expect(foreign, `unexpected external requests:\n${foreign.join('\n')}`).toEqual([])
  })

  test('fonts are bundled, not linked from Google', async ({ page }) => {
    await seedGuest(page, { theme: 'dark' })
    await mockApi(page)
    await page.goto('/login')
    const links = await page.locator('link[rel="stylesheet"], link[rel="preconnect"]').evaluateAll((els) =>
      els.map((e) => (e as HTMLLinkElement).href),
    )
    expect(links.filter((h) => /googleapis|gstatic/.test(h))).toEqual([])
    const loaded = await page.evaluate(async () => {
      await document.fonts.ready
      return Array.from(document.fonts).filter((f) => f.status === 'loaded').map((f) => f.family)
    })
    expect(loaded.join(' ')).toMatch(/Figtree|Sora|JetBrains/)
  })
})
