import { expect, test, type Page, type Request } from '@playwright/test'

/**
 * /connect (一键接入): all config text is generated client-side and the plaintext key must
 * never reach the panel API. These tests mock /api/** so they need only the Vite dev server;
 * the last test runs against a real backend when E2E_API=1.
 */

const KEY = 'sk-e2ekey0123456789abcdef0123456789'

const META = (base: string, geminiNative = false) => ({
  baseUrl: base,
  baseUrlSource: 'request',
  openaiBase: `${base}/v1`,
  anthropicBase: base,
  endpoints: {
    chatCompletions: `${base}/v1/chat/completions`,
    responses: `${base}/v1/responses`,
    messages: `${base}/v1/messages`,
    models: `${base}/v1/models`,
  },
  keyRestricted: false,
  geminiNative,
  claudeTiers: { opus: 'claude-opus-4', sonnet: 'claude-sonnet-4-5', haiku: 'claude-3-5-haiku-20241022' },
  families: [
    {
      family: 'claude',
      recommended: 'claude-sonnet-4-5',
      models: ['claude-opus-4', 'claude-sonnet-4-5', 'claude-3-5-haiku-20241022'].map((id) => ({
        id,
        displayName: id,
        provider: 'anthropic',
        protocols: ['anthropic'],
        anthropicCompatible: true,
      })),
    },
    {
      family: 'openai',
      recommended: 'gpt-4.1',
      models: ['gpt-4.1', 'gpt-4o-mini'].map((id) => ({
        id,
        displayName: id,
        provider: 'openai',
        protocols: ['openai'],
        anthropicCompatible: false,
      })),
    },
    {
      family: 'gemini',
      recommended: 'gemini-2.0-flash',
      models: [
        {
          id: 'gemini-2.0-flash',
          displayName: 'Gemini 2.0 Flash',
          provider: 'google',
          protocols: ['openai'],
          anthropicCompatible: false,
        },
      ],
    },
    {
      family: 'other',
      recommended: 'deepseek-chat',
      models: [
        {
          id: 'deepseek-chat',
          displayName: 'DeepSeek Chat',
          provider: 'deepseek',
          protocols: ['openai'],
          anthropicCompatible: false,
        },
      ],
    },
  ],
})

const ok = (data: unknown) => ({ code: 200, message: 'Success', data, timestamp: Date.now() })

interface Recorded {
  url: string
  method: string
  headers: Record<string, string>
  body: string
}

/** Log in via persisted store + mock the panel API. Returns the live request log. */
async function setup(page: Page, opts: { baseURL: string; demo?: boolean; geminiNative?: boolean }) {
  const log: Recorded[] = []
  page.on('request', (r: Request) => {
    log.push({ url: r.url(), method: r.method(), headers: r.headers(), body: r.postData() ?? '' })
  })

  await page.addInitScript(() => {
    localStorage.setItem(
      'ai-panel-user',
      JSON.stringify({
        state: {
          token: 'e2e-jwt',
          language: 'en',
          languageExplicit: true,
          theme: 'dark',
          userInfo: { id: 7, username: 'e2e', email: 'e2e@example.com', role: 'employee', status: 1, language: 'en' },
        },
        version: 0,
      }),
    )
    localStorage.setItem('setupComplete', '1')
  })

  await page.route('**/api/v1/**', async (route) => {
    const url = new URL(route.request().url())
    const p = url.pathname
    const json = (data: unknown) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(ok(data)) })
    if (p.endsWith('/system/mode')) {
      return json({ mode: opts.demo ? 'demo' : 'production', docsUrl: 'https://docs.example', githubUrl: 'https://example' })
    }
    if (p.endsWith('/connect/meta')) return json(META(opts.baseURL, opts.geminiNative))
    if (p.endsWith('/keys') && route.request().method() === 'POST') {
      return json({
        id: 'k1',
        keyPrefix: 'sk-e2ek...6789',
        fullKey: KEY,
        name: 'e2e',
        status: 1,
        createdAt: new Date().toISOString(),
      })
    }
    if (p.endsWith('/keys')) return json({ list: [], total: 0 })
    if (p.endsWith('/billing/balance')) return json({ balance: 1 })
    if (p.endsWith('/users/me') || p.endsWith('/user/info')) {
      return json({ id: 7, username: 'e2e', email: 'e2e@example.com', role: 'employee', status: 1, language: 'en' })
    }
    return json({})
  })

  // The explicit "Test connection" call goes to the user's own gateway (/v1/*).
  await page.route('**/v1/chat/completions', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ choices: [{ message: { role: 'assistant', content: 'pong' } }] }),
    })
  })
  return log
}

const carriesKey = (r: Recorded) =>
  r.url.includes(KEY) || r.body.includes(KEY) || Object.values(r.headers).some((v) => v.includes(KEY))

test.describe('connect page', () => {
  test('generates client-side snippets and never sends the key to the panel API', async ({ page, baseURL }) => {
    const base = baseURL!.replace(/\/$/, '')
    const log = await setup(page, { baseURL: base })

    await page.goto('/connect')
    await expect(page.getByRole('main').getByRole('heading', { name: 'Connect' })).toBeVisible()
    await expect(page.getByTestId('connect-openai-base')).toHaveText(`${base}/v1`)
    await expect(page.getByTestId('connect-anthropic-base')).toHaveText(base)

    // Paste the key.
    await page.getByTestId('connect-key-input').fill(KEY)

    // Claude Code (default tab): env + settings.json contain base URL and key.
    const claudeEnv = page.getByTestId('snippet-claude-env')
    await expect(claudeEnv).toContainText(`ANTHROPIC_BASE_URL="${base}"`)
    await expect(claudeEnv).toContainText(`ANTHROPIC_AUTH_TOKEN="${KEY}"`)
    await expect(claudeEnv).toContainText('ANTHROPIC_MODEL="claude-sonnet-4-5"')
    const settings = await page.getByTestId('snippet-claude-settings').locator('pre').innerText()
    const env = (JSON.parse(settings) as { env: Record<string, string> }).env
    expect(env.ANTHROPIC_BASE_URL).toBe(base)
    expect(env.ANTHROPIC_AUTH_TOKEN).toBe(KEY)

    // Windows variant switches syntax.
    await page.getByText('Windows PowerShell').first().click()
    await expect(claudeEnv).toContainText(`$env:ANTHROPIC_AUTH_TOKEN = "${KEY}"`)

    // Codex: toml has the provider + base url; key only via env var.
    await page.getByRole('tab', { name: 'Codex CLI' }).click()
    const toml = page.getByTestId('snippet-codex-toml')
    await expect(toml).toContainText(`base_url = "${base}/v1"`)
    await expect(toml).toContainText('env_key = "AI_PANEL_API_KEY"')
    await expect(toml).toContainText('wire_api = "responses"')
    await expect(toml).not.toContainText(KEY)
    await expect(page.getByTestId('snippet-codex-env')).toContainText(KEY)

    // SDK tab.
    await page.getByRole('tab', { name: 'SDK / curl' }).click()
    await expect(page.getByTestId('snippet-sdk')).toContainText(`${base}/v1/chat/completions`)
    await expect(page.getByTestId('snippet-sdk')).toContainText(KEY)

    // Nothing so far may carry the key: not to the panel API, not anywhere.
    expect(log.filter(carriesKey)).toEqual([])
    const stored = await page.evaluate(() =>
      JSON.stringify({ l: { ...localStorage }, s: { ...sessionStorage } }),
    )
    expect(stored).not.toContain(KEY)

    // Explicit test: the only request that may carry the key, aimed at the gateway's /v1, never /api.
    await page.getByTestId('connect-test-run').click()
    await expect(page.getByTestId('connect-test-result')).toContainText(/Connected/i)
    const carrying = log.filter(carriesKey)
    expect(carrying).toHaveLength(1)
    expect(carrying[0].url).toBe(`${base}/v1/chat/completions`)
    expect(carrying[0].headers['authorization']).toBe(`Bearer ${KEY}`)
    expect(log.filter((r) => r.url.includes('/api/') && carriesKey(r))).toEqual([])
    expect(log.filter((r) => r.url.includes('/connect/')).every((r) => !r.url.includes('sk-'))).toBe(true)
  })

  test('"use the key I just created" hands the key over via memory only', async ({ page, baseURL }) => {
    const base = baseURL!.replace(/\/$/, '')
    const log = await setup(page, { baseURL: base })

    await page.goto('/api-keys')
    await page.getByRole('button', { name: /new key/i }).first().click()
    await page.getByLabel('Name').fill('e2e')
    await page.getByRole('button', { name: /create & copy/i }).click()
    const dialog = page.getByRole('dialog').filter({ hasText: KEY })
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: 'One-click connect' }).click()

    await expect(page).toHaveURL(/\/connect$/)
    await expect(page.getByTestId('connect-key-input')).toHaveValue(KEY)
    await expect(page.getByTestId('snippet-claude-env')).toContainText(KEY)
    // History entry was scrubbed so the key does not survive reloads / back-forward.
    expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain(KEY)

    // The meta call scopes by the non-secret key id only.
    const metaCalls = log.filter((r) => r.url.includes('/connect/meta'))
    expect(metaCalls.length).toBeGreaterThan(0)
    expect(metaCalls.some((r) => r.url.includes('keyId=k1'))).toBe(true)
    // After the (legit) create call, no other panel API request carries the key.
    const offenders = log.filter(
      (r) => r.url.includes('/api/') && carriesKey(r) && !(r.method === 'POST' && r.url.endsWith('/api/v1/keys')),
    )
    expect(offenders).toEqual([])
  })

  test('CC Switch deep link uses the documented ccswitch://v1/import format', async ({ page, baseURL }) => {
    const base = baseURL!.replace(/\/$/, '')
    await setup(page, { baseURL: base, geminiNative: false })
    await page.goto('/connect')
    await page.getByTestId('connect-key-input').fill(KEY)

    const claude = new URL((await page.getByTestId('ccswitch-claude').getAttribute('href'))!)
    expect(claude.protocol).toBe('ccswitch:')
    expect(claude.host).toBe('v1')
    expect(claude.pathname).toBe('/import')
    const c = claude.searchParams
    expect(c.get('resource')).toBe('provider')
    expect(c.get('app')).toBe('claude')
    expect(c.get('endpoint')).toBe(base) // no /v1 for the anthropic format
    expect(c.get('apiKey')).toBe(KEY)
    expect(c.get('apiFormat')).toBe('anthropic')
    expect(c.get('sonnetModel')).toBe('claude-sonnet-4-5')

    await page.getByRole('tab', { name: 'Codex CLI' }).click()
    const codex = new URL((await page.getByTestId('ccswitch-codex').getAttribute('href'))!)
    expect(codex.searchParams.get('app')).toBe('codex')
    expect(codex.searchParams.get('endpoint')).toBe(`${base}/v1`)
    expect(codex.searchParams.get('apiFormat')).toBe('openai_responses')
    expect(codex.searchParams.get('model')).toBe('gpt-4.1')

    // Gateway has no Gemini-native routes → warning + disabled import button.
    await page.getByRole('tab', { name: 'Gemini CLI' }).click()
    await expect(page.getByText('Not supported by this gateway yet')).toBeVisible()
    await expect(page.getByTestId('ccswitch-gemini')).toBeDisabled()
    await expect(page.getByTestId('snippet-gemini-env')).toContainText('GOOGLE_GEMINI_BASE_URL')
  })

  test('demo mode: placeholder key, read-only notice, no paste field, test disabled', async ({ page, baseURL }) => {
    const base = baseURL!.replace(/\/$/, '')
    await setup(page, { baseURL: base, demo: true })
    await page.goto('/connect')
    await expect(page.getByText(/Read-only demo/).first()).toBeVisible()
    await expect(page.getByTestId('connect-key-input')).toHaveCount(0)
    await expect(page.getByTestId('snippet-claude-env')).toContainText('sk-demo-placeholder-not-a-real-key')
    await expect(page.getByTestId('connect-test-run')).toBeDisabled()
    await expect(page.getByTestId('ccswitch-claude')).toBeDisabled()
  })

  test('works in light theme', async ({ page, baseURL }) => {
    const base = baseURL!.replace(/\/$/, '')
    await setup(page, { baseURL: base })
    await page.addInitScript(() => {
      const raw = localStorage.getItem('ai-panel-user')
      if (raw) {
        const o = JSON.parse(raw)
        o.state.theme = 'light'
        localStorage.setItem('ai-panel-user', JSON.stringify(o))
      }
    })
    await page.goto('/connect')
    await expect(page.getByTestId('snippet-claude-env')).toBeVisible()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  })

  test('real backend: meta loads for a logged-in user', async ({ page }) => {
    test.skip(!process.env.E2E_API, 'Requires backend on :8080 (E2E_API=1)')
    await page.goto('/login')
    await page.getByLabel(/username or email/i).fill('admin')
    await page.getByLabel(/^password$/i).fill('password123')
    await page.getByRole('button', { name: /sign in/i }).click()
    await page.waitForURL(/\/(setup|dashboard)/, { timeout: 20_000 })
    if (page.url().includes('/setup')) {
      await page.getByRole('button', { name: /enter console/i }).click()
      await page.waitForURL(/\/dashboard/, { timeout: 10_000 })
    }
    await page.goto('/connect')
    await expect(page.getByTestId('connect-openai-base')).toHaveText(/\/v1$/, { timeout: 20_000 })
    await expect(page.getByText(/claude-sonnet-4-5/).first()).toBeVisible()
  })
})
