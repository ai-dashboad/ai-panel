import { expect, test, type Page } from '@playwright/test'

/**
 * Console upgrade flow against the health-gated updater: stage display, automatic rollback,
 * failure with manual command, and success. The panel API is mocked (/api/**).
 */

const ok = (data: unknown) => ({ code: 200, message: 'Success', data, timestamp: Date.now() })

type Step = Record<string, unknown> | 'down'

interface Mock {
  upgradePosts: { body: string }[]
  statusCalls: number
}

const baseVersion = {
  version: '0.4.2',
  commit: 'abc',
  buildDate: '',
  goVersion: 'go1',
  latestVersion: '0.4.3',
  updateAvailable: true,
  releaseUrl: 'https://example.test/rel',
  releaseNotes: '- fixes',
  checkedAt: '',
  upgradeSupported: true,
  updateCheckEnabled: true,
  upgradeBackend: 'updater',
}

/** statusSteps are served one per poll (the last one repeats); 'down' simulates the gateway restarting. */
async function setup(page: Page, statusSteps: Step[], versionOverride: Record<string, unknown> = {}, postStatus = 202) {
  const mock: Mock = { upgradePosts: [], statusCalls: 0 }
  let upgraded = false
  await page.addInitScript(() => {
    localStorage.setItem(
      'ai-panel-user',
      JSON.stringify({
        state: {
          token: 'e2e-jwt',
          language: 'en',
          languageExplicit: true,
          theme: 'dark',
          userInfo: { id: 1, username: 'admin', email: 'a@example.com', role: 'admin', status: 1, language: 'en' },
        },
        version: 0,
      }),
    )
    localStorage.setItem('setupComplete', '1')
    localStorage.setItem('ai-panel-upgrade-poll-ms', '100')
  })
  await page.route('**/api/v1/**', async (route) => {
    const req = route.request()
    const p = new URL(req.url()).pathname.replace(/^\/api\/v1/, '')
    const json = (data: unknown, status = 200) =>
      route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(status === 200 ? ok(data) : { code: status, message: String(data), data: null }) })
    if (p === '/system/mode') return json({ mode: 'production' })
    if (p === '/users/me' || p === '/user/info') {
      return json({ id: 1, username: 'admin', email: 'a@example.com', role: 'admin', status: 1, language: 'en' })
    }
    if (p === '/system/version') {
      return json({ ...baseVersion, ...(upgraded ? { version: '0.4.3', updateAvailable: false } : {}), ...versionOverride })
    }
    if (p === '/admin/system/upgrade' && req.method() === 'POST') {
      mock.upgradePosts.push({ body: req.postData() ?? '' })
      if (postStatus !== 202) return json('upgrade failed', postStatus)
      return route.fulfill({ status: 202, contentType: 'application/json', body: JSON.stringify(ok({ accepted: true })) })
    }
    if (p === '/admin/system/upgrade/status') {
      const step = statusSteps[Math.min(mock.statusCalls, statusSteps.length - 1)]
      mock.statusCalls++
      if (step === 'down') return route.abort('connectionrefused')
      if (step.state === 'upgraded') upgraded = true
      return json({ backend: 'updater', logs: [], ...step })
    }
    return json({ list: [], total: 0 })
  })
  return mock
}

async function openModal(page: Page) {
  await page.goto('/api-keys')
  await page.getByRole('button', { name: /Update available/ }).click()
  await expect(page.getByRole('dialog', { name: 'Update AI Panel' })).toBeVisible()
}

const startedAt = () => new Date(Date.now() + 1000).toISOString()

test.describe('console upgrade', () => {
  test('shows the stages, then rolls back with the reason', async ({ page }) => {
    const t = startedAt()
    const mock = await setup(page, [
      { state: 'pulling', startedAt: t, from: { version: '0.4.2' } },
      { state: 'backing_up', startedAt: t },
      'down',
      { state: 'verifying', startedAt: t, to: { version: '0.4.3' } },
      {
        state: 'rolled_back',
        startedAt: t,
        finishedAt: t,
        from: { version: '0.4.2' },
        to: { version: '0.4.3' },
        error: 'crash loop: the container restarted 3 time(s) (last exit code 3)',
        containerLogs: ['starting', 'FATAL: simulated bad release'],
      },
    ])
    await openModal(page)
    await page.getByTestId('upgrade-now').click()

    const rb = page.getByTestId('upgrade-rolled-back')
    await expect(rb).toBeVisible({ timeout: 15_000 })
    await expect(rb).toContainText('The new version was rolled back automatically')
    await expect(rb).toContainText('v0.4.3 did not pass its health check')
    await expect(rb).toContainText('v0.4.2 was restored')
    await expect(page.getByTestId('rollback-reason')).toContainText('crash loop')
    await rb.getByText('Last output of the failed version').click()
    await expect(rb).toContainText('FATAL: simulated bad release')
    expect(mock.upgradePosts).toHaveLength(1)
    // retry is offered after a rollback
    await expect(page.getByTestId('upgrade-now')).toContainText('Retry')
  })

  test('updater failure shows the manual recovery command', async ({ page }) => {
    const t = startedAt()
    await setup(page, [
      { state: 'switching', startedAt: t },
      {
        state: 'failed',
        startedAt: t,
        from: { version: '0.4.2' },
        error: 'new version failed (x) and the previous version did not become healthy after the rollback',
      },
    ])
    await openModal(page)
    await page.getByTestId('upgrade-now').click()
    const failed = page.getByTestId('upgrade-failed')
    await expect(failed).toBeVisible({ timeout: 15_000 })
    await expect(failed).toContainText('did not become healthy after the rollback')
    await expect(failed).toContainText('AI_PANEL_VERSION=0.4.2 ai-panel upgrade')
  })

  test('successful upgrade walks the stages and finishes', async ({ page }) => {
    const t = startedAt()
    await setup(page, [
      { state: 'pulling', startedAt: t },
      { state: 'switching', startedAt: t },
      { state: 'verifying', startedAt: t },
      { state: 'upgraded', startedAt: t, finishedAt: t, from: { version: '0.4.2' }, to: { version: '0.4.3' } },
    ])
    await openModal(page)
    await page.getByTestId('upgrade-now').click()
    await expect(page.getByTestId('upgrade-stage')).toBeVisible()
    await expect(page.getByText(/Upgraded to v0\.4\.3/)).toBeVisible({ timeout: 15_000 })
  })

  test('a stale result from an earlier run is ignored; unchanged is reported', async ({ page }) => {
    const t = startedAt()
    const old = new Date(Date.now() - 3600_000).toISOString()
    await setup(page, [
      { state: 'rolled_back', startedAt: old, finishedAt: old, error: 'old problem' },
      { state: 'unchanged', startedAt: t, finishedAt: t },
    ])
    await openModal(page)
    await page.getByTestId('upgrade-now').click()
    await expect(page.getByText('still on v0.4.2')).toBeVisible({ timeout: 15_000 })
    await expect(page.getByTestId('upgrade-rolled-back')).toHaveCount(0)
  })

  test('a previous automatic rollback is shown when the modal opens', async ({ page }) => {
    await setup(page, [{ state: 'idle' }], {
      upgradeState: 'rolled_back',
      upgradeMessage: 'crash loop: restarted 3 time(s)',
      upgradeFrom: '0.4.2',
      upgradeTo: '0.4.3-bad',
    })
    await openModal(page)
    const last = page.getByTestId('last-upgrade-result')
    await expect(last).toContainText('was rolled back automatically')
    await expect(last).toContainText('crash loop')
  })

  test('legacy Watchtower installs get the migration hint', async ({ page }) => {
    await setup(page, [{ state: 'idle' }], { upgradeBackend: 'watchtower' })
    await openModal(page)
    await expect(page.getByText(/still uses Watchtower/)).toBeVisible()
  })

  test('start is refused with a message when the updater rejects it', async ({ page }) => {
    await setup(page, [{ state: 'idle' }], {}, 502)
    await openModal(page)
    await page.getByTestId('upgrade-now').click()
    await expect(page.getByTestId('upgrade-failed')).toBeVisible()
  })
})
