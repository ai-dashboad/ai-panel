import { expect, test, type Page } from '@playwright/test'

/**
 * API-key rate limits (RPM / TPM / concurrency) and the held-balance display.
 * The panel API is mocked (/api/**), so only the Vite dev server is needed.
 */

const ok = (data: unknown) => ({ code: 200, message: 'Success', data, timestamp: Date.now() })

interface Sent {
  method: string
  path: string
  body: Record<string, unknown>
}

const baseKey = {
  id: 'k1',
  keyPrefix: 'sk-abcd...wxyz',
  name: 'laptop',
  description: '',
  status: 1,
  rateLimitPerMinute: 30,
  tokenLimitPerMinute: null,
  maxConcurrency: null,
  effectiveLimits: { rpm: 30, tpm: 0, maxConcurrency: 32, rpmIsDefault: false, tpmIsDefault: true, concIsDefault: true },
  usage: { rpmUsed: 12, tpmUsed: 3456, inFlight: 2 },
  createdAt: '2026-01-01T00:00:00Z',
}

async function setup(page: Page, theme: 'dark' | 'light', held: number) {
  const sent: Sent[] = []
  await page.addInitScript((th) => {
    localStorage.setItem(
      'ai-panel-user',
      JSON.stringify({
        state: {
          token: 'e2e-jwt',
          language: 'en',
          languageExplicit: true,
          theme: th,
          userInfo: { id: 7, username: 'e2e', email: 'e2e@example.com', role: 'employee', status: 1, language: 'en' },
        },
        version: 0,
      }),
    )
    localStorage.setItem('setupComplete', '1')
  }, theme)

  await page.route('**/api/v1/**', async (route) => {
    const req = route.request()
    const p = new URL(req.url()).pathname
    const json = (data: unknown) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(ok(data)) })
    if (req.method() !== 'GET') {
      let body: Record<string, unknown> = {}
      try {
        body = JSON.parse(req.postData() || '{}')
      } catch {
        /* empty body */
      }
      sent.push({ method: req.method(), path: p, body })
    }
    if (p.endsWith('/system/mode')) return json({ mode: 'production' })
    if (p.endsWith('/keys') && req.method() === 'POST') {
      return json({ ...baseKey, id: 'k2', fullKey: 'sk-e2e-new-key-0123456789', name: 'created' })
    }
    if (/\/keys\/k1$/.test(p) && req.method() === 'PUT') return json({ ...baseKey })
    if (p.endsWith('/keys')) return json({ list: [baseKey], total: 1 })
    if (p.endsWith('/billing/balance')) {
      return json({ balance: 100, held, availableBalance: 100 - held, totalGranted: 100, totalSpent: 0, currency: 'USD' })
    }
    if (p.endsWith('/billing/me')) {
      return json({
        balance: 100,
        held,
        availableBalance: 100 - held,
        totalGranted: 100,
        totalSpent: 0,
        currency: 'USD',
        summary: { totalRequests: 0, totalInputTokens: 0, totalOutputTokens: 0, totalTokens: 0, totalCost: 0 },
      })
    }
    if (p.endsWith('/users/me') || p.endsWith('/user/info')) {
      return json({ id: 7, username: 'e2e', email: 'e2e@example.com', role: 'employee', status: 1, language: 'en' })
    }
    return json({ list: [], total: 0 })
  })
  return sent
}

for (const theme of ['dark', 'light'] as const) {
  test.describe(`api key limits (${theme})`, () => {
    test('key list shows effective limits with live usage', async ({ page }) => {
      await setup(page, theme, 0)
      await page.goto('/api-keys')
      const limits = page.getByTestId('key-limits-k1')
      await expect(limits).toBeVisible()
      await expect(page.getByTestId('limit-rpm')).toContainText('RPM 12 / 30')
      await expect(page.getByTestId('limit-rpm')).not.toContainText('default')
      await expect(page.getByTestId('limit-tpm')).toContainText('3,456')
      await expect(page.getByTestId('limit-tpm')).toContainText('unlimited (default)')
      await expect(page.getByTestId('limit-conc')).toContainText('2 / 32 (default)')
    })

    test('edit sends the three overrides; empty fields clear them', async ({ page }) => {
      const sent = await setup(page, theme, 0)
      await page.goto('/api-keys')
      await page.getByTestId('key-edit-k1').click()
      await expect(page.getByRole('dialog', { name: 'Edit API Key' })).toBeVisible()
      // existing RPM override is prefilled
      await expect(page.getByTestId('key-rpm-input')).toHaveValue('30')
      await page.getByTestId('key-rpm-input').fill('120')
      await page.getByTestId('key-tpm-input').fill('50000')
      await page.getByTestId('key-conc-input').fill('4')
      await page.getByRole('button', { name: 'Save' }).click()
      await expect.poll(() => sent.find((s) => s.method === 'PUT')?.body).toMatchObject({
        name: 'laptop',
        rateLimitPerMinute: 120,
        tokenLimitPerMinute: 50000,
        maxConcurrency: 4,
      })

      sent.length = 0
      await page.getByTestId('key-edit-k1').click()
      await page.getByTestId('key-rpm-input').fill('')
      await page.getByRole('button', { name: 'Save' }).click()
      await expect.poll(() => sent.find((s) => s.method === 'PUT')?.body).toMatchObject({
        rateLimitPerMinute: null,
        tokenLimitPerMinute: null,
        maxConcurrency: null,
      })
    })

    test('create form carries limits', async ({ page }) => {
      const sent = await setup(page, theme, 0)
      await page.goto('/api-keys')
      await page.getByRole('button', { name: 'New Key' }).first().click()
      await page.getByPlaceholder('e.g. Claude Code on this machine').fill('created')
      await page.getByTestId('key-rpm-input').fill('60')
      await page.getByTestId('key-tpm-input').fill('20000')
      await page.getByTestId('key-conc-input').fill('3')
      await page.getByRole('button', { name: 'Create & copy' }).click()
      await expect.poll(() => sent.find((s) => s.method === 'POST' && s.path.endsWith('/keys'))?.body).toMatchObject({
        name: 'created',
        rateLimitPerMinute: 60,
        tokenLimitPerMinute: 20000,
        maxConcurrency: 3,
      })
    })

    test('balance shows available and held funds', async ({ page }) => {
      await setup(page, theme, 1.5)
      await page.goto('/usage')
      await expect(page.getByTestId('balance-available').first()).toContainText('Available $98.50')
      await expect(page.getByTestId('balance-held').first()).toContainText('held $1.50')
    })

    test('no held line noise when nothing is held', async ({ page }) => {
      await setup(page, theme, 0)
      await page.goto('/usage')
      await expect(page.getByTestId('balance-available').first()).toContainText('Available $100.00')
      await expect(page.getByTestId('balance-held')).toHaveCount(0)
    })
  })
}
