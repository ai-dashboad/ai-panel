import { expect, test, type Page } from '@playwright/test'

/**
 * Providers page: key pool state (cooldown / invalid / quota), per-key test, health badge and
 * model mappings CRUD. All of /api/** is mocked, so only the Vite dev server is needed.
 */

const SECRET = 'sk-upstream-secret-0123456789abcdef'
const ok = (data: unknown) => ({ code: 200, message: 'Success', data, timestamp: Date.now() })
const future = (sec: number) => new Date(Date.now() + sec * 1000).toISOString()

const provider = {
  id: 1,
  name: 'OpenAI',
  type: 'openai',
  baseUrl: 'https://api.openai.com',
  enabled: true,
  priority: 1,
  timeoutSeconds: 60,
  retryCount: 2,
  description: '',
  keyCount: 3,
  activeKeyCount: 2,
  models: ['gpt-4.1'],
  healthStatus: 'down',
  healthError: 'timeout',
  healthCheckedAt: new Date().toISOString(),
  healthProbe: true,
  circuitOpenUntil: future(90),
}

const baseKey = {
  providerId: 1,
  providerName: 'OpenAI',
  providerType: 'openai',
  enabled: true,
  weight: 100,
  priority: 0,
  rateLimitPerMinute: 0,
  dailyQuota: 0,
  usedQuotaToday: 0,
  totalRequests: 10,
  totalTokens: 1000,
  lastUsedAt: null,
  lastErrorAt: null,
  lastErrorClass: '',
  consecutiveFailures: 0,
  status: 'active',
  state: 'ready',
  cooldownUntil: null,
  successRate: 1,
  recentSamples: 10,
  rpmUsed: 0,
  lastCheckedAt: null,
  createdAt: new Date().toISOString(),
  updatedAt: new Date().toISOString(),
}

function makeKeys() {
  return [
    { ...baseKey, id: 11, keyName: 'primary', keyPrefix: 'sk-up...cdef', dailyQuota: 1000, usedQuotaToday: 400 },
    {
      ...baseKey,
      id: 12,
      keyName: 'cooling',
      keyPrefix: 'sk-co...0001',
      priority: 1,
      state: 'cooldown',
      cooldownUntil: future(120),
      lastErrorClass: 'rate_limited',
      successRate: 0.5,
    },
    {
      ...baseKey,
      id: 13,
      keyName: 'broken',
      keyPrefix: 'sk-br...0002',
      priority: 1,
      status: 'invalid',
      state: 'invalid',
      lastErrorClass: 'auth',
      consecutiveFailures: 3,
      successRate: null,
    },
  ]
}

async function setup(page: Page) {
  const keys = makeKeys()
  const mappings: any[] = [
    {
      id: 1,
      publicModel: 'claude-*',
      upstreamModel: 'anthropic/claude-*',
      providerCode: '',
      groupCodes: [],
      enabled: true,
      description: '',
      wildcard: true,
      createdAt: '',
      updatedAt: '',
    },
  ]
  const calls: { method: string; path: string; body: string }[] = []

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
  })

  await page.route('**/api/v1/**', async (route) => {
    const req = route.request()
    const p = new URL(req.url()).pathname.replace(/^\/api\/v1/, '')
    const m = req.method()
    const body = req.postData() ?? ''
    calls.push({ method: m, path: p, body })
    const json = (data: unknown) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(ok(data)) })

    if (p === '/system/mode') return json({ mode: 'production' })
    if (p === '/users/me' || p === '/user/info') {
      return json({ id: 1, username: 'admin', email: 'a@example.com', role: 'admin', status: 1, language: 'en' })
    }
    if (p === '/providers' && m === 'GET') return json([provider])
    if (p === '/providers/keys' && m === 'GET') return json(keys)
    if (p === '/admin/providers/1/keys/11/test') {
      return json({ ok: true, inconclusive: false, httpStatus: 200, errorClass: '', latencyMs: 42, key: keys[0] })
    }
    if (p === '/providers/keys/12/reset') {
      Object.assign(keys[1], { state: 'ready', cooldownUntil: null })
      return json(keys[1])
    }
    if (/^\/providers\/keys\/\d+$/.test(p) && m === 'PUT') {
      const k = keys.find((x) => `/providers/keys/${x.id}` === p)!
      Object.assign(k, JSON.parse(body))
      return json(k)
    }
    if (p === '/admin/model-mappings' && m === 'GET') return json(mappings)
    if (p === '/admin/model-mappings' && m === 'POST') {
      const row = { id: 2, wildcard: false, description: '', ...JSON.parse(body) }
      mappings.push(row)
      return json(row)
    }
    if (/^\/admin\/model-mappings\/\d+$/.test(p) && m === 'DELETE') {
      mappings.splice(0, mappings.length, ...mappings.filter((x) => `/admin/model-mappings/${x.id}` !== p))
      return json(null)
    }
    return json([])
  })
  return calls
}

test.describe('providers: key pool + mappings', () => {
  test('shows key state, health badge, tests a key and manages mappings', async ({ page }) => {
    const calls = await setup(page)
    await page.goto('/providers')

    // Provider health badge reflects the circuit breaker + probe result (error class only).
    const health = page.getByTestId('provider-health-openai')
    await expect(health).toContainText('Down')
    await expect(health).toContainText('Timeout')
    await expect(health).toContainText('Circuit open')

    // Pool state per key.
    await expect(page.getByTestId('key-state-11')).toContainText('Ready')
    await expect(page.getByTestId('key-state-12')).toContainText('Cooling down')
    await expect(page.getByTestId('key-state-12')).toContainText('left')
    await expect(page.getByTestId('key-state-13')).toContainText('Invalid')
    await expect(page.getByText('Last error: 429 rate limited')).toBeVisible()

    // Test a key -> admin test endpoint, success toast.
    await page.getByTestId('key-test-11').click()
    await expect(page.getByText('Key works (42 ms)')).toBeVisible()
    expect(calls.some((c) => c.method === 'POST' && c.path === '/admin/providers/1/keys/11/test')).toBe(true)

    // Disable a key.
    await page.getByTestId('key-enabled-11').click()
    await expect
      .poll(() => calls.find((c) => c.method === 'PUT' && c.path === '/providers/keys/11')?.body ?? '')
      .toContain('"enabled":false')

    // Mappings: list, add, delete.
    const section = page.getByTestId('model-mappings')
    await expect(section).toContainText('claude-*')
    await expect(section).toContainText('anthropic/claude-*')
    await expect(section).toContainText('wildcard')

    await page.getByTestId('add-mapping').click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toContainText('trailing *')
    await dialog.getByLabel('Public model name').fill('gpt-fast')
    await dialog.getByLabel('Upstream model name').fill('gpt-4.1-mini')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(section).toContainText('gpt-fast')
    const created = calls.find((c) => c.method === 'POST' && c.path === '/admin/model-mappings')!
    expect(JSON.parse(created.body)).toMatchObject({ publicModel: 'gpt-fast', upstreamModel: 'gpt-4.1-mini', enabled: true })

    // No upstream secret is ever present in what the page requests/renders.
    expect(calls.some((c) => c.body.includes(SECRET))).toBe(false)
    expect(await page.content()).not.toContain(SECRET)
  })
})
