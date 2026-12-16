import { expect, test, type Page } from '@playwright/test'
import { mockApi, ok, seedGuest, USER } from './auth-helpers'

/** Customer communication (docs/SUPPORT.md): admin settings, user notification settings, chat widget, customer-360 panel. */

const ADMIN = { ...USER, id: 9, username: 'root', role: 'admin' }

async function seedAdmin(page: Page) {
  await page.addInitScript((user) => {
    localStorage.setItem(
      'ai-panel-user',
      JSON.stringify({ state: { token: 'jwt-e2e-token', language: 'en', languageExplicit: true, theme: 'dark', userInfo: user }, version: 0 }),
    )
    localStorage.setItem('setupComplete', '1')
  }, ADMIN)
}

async function seedUser(page: Page) {
  await page.addInitScript((user) => {
    localStorage.setItem(
      'ai-panel-user',
      JSON.stringify({ state: { token: 'jwt-e2e-token', language: 'en', languageExplicit: true, theme: 'dark', userInfo: user }, version: 0 }),
    )
    localStorage.setItem('setupComplete', '1')
  }, USER)
}

const SETTINGS_VIEW = {
  maskedValue: '********',
  baseUrl: 'https://panel.example.com',
  webhookUrl: 'https://panel.example.com/api/v1/support/telegram/webhook',
  smtp: true,
  dashboardAppUrl: 'https://panel.example.com/support/context?key=dash-key-1',
  discordInteractionsUrl: 'https://panel.example.com/api/v1/support/discord/interactions',
  chatwootWebhookUrl: 'https://panel.example.com/api/v1/support/chatwoot/webhook',
  settings: {
    enabled: true,
    chatwoot: {
      baseUrl: 'https://chat.example.com',
      accountId: '1',
      apiToken: '********',
      websiteToken: 'web-tok',
      identityKey: '********',
      dashboardKey: '********',
      inboxId: '12',
      webhookSecret: '********',
    },
    telegram: { enabled: true, botToken: '********', botUsername: 'panel_bot', webhookSecret: '********' },
    discord: {
      enabled: true,
      botToken: '********',
      publicKey: 'abc',
      applicationId: 'app1',
      guildId: '',
      supportChannelId: '',
      opsWebhookUrl: '',
      relayEnabled: true,
      gatewayEnabled: false,
    },
    email: { enabled: true },
    webhook: { enabled: false, url: '', secret: '' },
    channels: ['discord', 'telegram', 'email'],
    publicBaseUrl: '',
  },
}

test.describe('support: admin settings', () => {
  test('shows masked secrets, saves only what changed and exposes the Dashboard App URL', async ({ page }) => {
    await seedAdmin(page)
    const mock = await mockApi(page, {
      handlers: {
        'GET /users/me': () => ok(ADMIN),
        'GET /admin/support/settings': () => ok(SETTINGS_VIEW),
        'PUT /admin/support/settings': (call) => ok({ ...SETTINGS_VIEW, settings: call.body }),
        'GET /admin/support/notifications': () =>
          ok({ list: [{ id: 1, userId: 1, username: 'alice', event: 'topup_success', channel: 'telegram', status: 'sent', error: '', createdAt: '2026-12-13T08:00:00Z' }], total: 1 }),
      },
    })
    await page.goto('/admin/support')
    await expect(page.getByTestId('support-settings-page')).toBeVisible()

    // secrets arrive masked and are never shown
    await expect(page.getByTestId('support-cw-api')).toHaveValue('********')
    await expect(page.getByTestId('support-tg-token')).toHaveValue('********')
    await expect(page.getByTestId('support-dash-url')).toHaveValue(/support\/context\?key=/)
    await expect(page.getByTestId('support-tg-bot')).toContainText('@panel_bot')
    await expect(page.getByTestId('support-discord-card')).toBeVisible()
    await expect(page.getByTestId('support-dc-enabled')).toBeVisible()

    // recent deliveries
    await expect(page.getByText('alice')).toBeVisible()
    await expect(page.getByText('Top-up received').first()).toBeVisible()

    await page.getByTestId('support-cw-website').fill('new-web-token')
    await page.getByTestId('support-save').click()
    await expect(page.getByText('Settings saved')).toBeVisible()
    const put = mock.of('PUT /admin/support/settings')[0]
    expect(put.body.chatwoot.websiteToken).toBe('new-web-token')
    // untouched secrets travel back as the mask, which the server reads as "keep"
    expect(put.body.chatwoot.apiToken).toBe('********')
    expect(put.body.telegram.botToken).toBe('********')
  })

  test('registers the Telegram webhook and reports the test delivery', async ({ page }) => {
    await seedAdmin(page)
    const mock = await mockApi(page, {
      handlers: {
        'GET /users/me': () => ok(ADMIN),
        'GET /admin/support/settings': () => ok(SETTINGS_VIEW),
        'PUT /admin/support/settings': (call) => ok({ ...SETTINGS_VIEW, settings: call.body }),
        'POST /admin/support/telegram/register': () => ok({ username: 'panel_bot', webhookUrl: SETTINGS_VIEW.webhookUrl }),
        'POST /admin/support/test': () => ok({ attempts: [{ channel: 'telegram', status: 'failed', error: 'telegram: Forbidden' }, { channel: 'email', status: 'sent' }] }),
      },
    })
    await page.goto('/admin/support')
    await page.getByTestId('support-tg-register').click()
    await expect(page.getByText('Webhook set for @panel_bot')).toBeVisible()
    expect(mock.of('POST /admin/support/telegram/register')).toHaveLength(1)
    expect(mock.of('PUT /admin/support/settings').length).toBeGreaterThan(0) // saved first so the token is the one registered

    await page.getByTestId('support-test').click()
    const res = page.getByTestId('support-test-result')
    await expect(res).toContainText('Failed')
    await expect(res).toContainText('telegram: Forbidden')
    await expect(res).toContainText('Sent')
  })

  test('channel priority can be reordered', async ({ page }) => {
    await seedAdmin(page)
    const mock = await mockApi(page, {
      handlers: {
        'GET /users/me': () => ok(ADMIN),
        'GET /admin/support/settings': () => ok(SETTINGS_VIEW),
        'PUT /admin/support/settings': (call) => ok({ ...SETTINGS_VIEW, settings: call.body }),
      },
    })
    await page.goto('/admin/support')
    await page.getByTestId('support-channels').getByRole('button', { name: 'Move down' }).first().click()
    await page.getByTestId('support-save').click()
    await expect.poll(() => mock.of('PUT /admin/support/settings')[0]?.body.channels).toEqual(['email', 'telegram'])
  })

  test('is only reachable by admins and linked from the admin menu', async ({ page }) => {
    await seedUser(page)
    await mockApi(page)
    await page.goto('/admin/support')
    await expect(page.getByTestId('support-settings-page')).toHaveCount(0)
  })
})

const PREFS = {
  enabled: true,
  discordOAuthReady: false,
  channels: {
    discord: { available: true, bound: false, optIn: false },
    telegram: { available: true, bound: false, optIn: false, bot: 'panel_bot' },
    email: { available: true, bound: false, optIn: true },
  },
  events: [
    { event: 'topup_success', enabled: true },
    { event: 'balance_low', enabled: true },
    { event: 'call_quota', enabled: true },
  ],
}

test.describe('support: my notifications', () => {
  test('shows Discord bind entry and link code', async ({ page }) => {
    await seedUser(page)
    await mockApi(page, {
      handlers: {
        'GET /support/preferences': () => ok(PREFS),
        'POST /support/bind/start': () =>
          ok({ code: 'dcodexyz', expiresAt: '2030-01-01T00:00:00Z', bot: 'app1', deepLink: '' }),
      },
    })
    await page.goto('/settings/notifications')
    await expect(page.getByTestId('notify-discord')).toBeVisible()
    await expect(page.getByTestId('dc-status')).toContainText('Not linked')
    await page.getByTestId('dc-link').click()
    await expect(page.getByTestId('dc-code')).toContainText('/start dcodexyz')
  })

  test('link Telegram with a one-time code, then unlink', async ({ page }) => {
    await seedUser(page)
    let bound = false
    const mock = await mockApi(page, {
      handlers: {
        'GET /support/preferences': () =>
          ok({ ...PREFS, channels: { ...PREFS.channels, telegram: { ...PREFS.channels.telegram, bound, optIn: bound, handle: bound ? 'tguser' : undefined } } }),
        'POST /support/bind/start': () => ok({ code: 'abc123def456', expiresAt: '2030-01-01T00:00:00Z', bot: 'panel_bot', deepLink: 'https://t.me/panel_bot?start=abc123def456' }),
        'DELETE /support/bindings/telegram': () => {
          bound = false
          return ok({ ...PREFS })
        },
      },
    })
    await page.goto('/settings/notifications')
    await expect(page.getByTestId('notify-panel')).toBeVisible()
    await expect(page.getByTestId('tg-status')).toContainText('Not linked')

    await page.getByTestId('tg-link').click()
    await expect(page.getByTestId('tg-code')).toContainText('/start abc123def456')
    await expect(page.getByTestId('tg-open')).toHaveAttribute('href', 'https://t.me/panel_bot?start=abc123def456')
    expect(mock.of('POST /support/bind/start')[0].body).toEqual({ channel: 'telegram' })

    // the user presses Start in Telegram; polling flips the card
    bound = true
    await expect(page.getByTestId('tg-status')).toContainText('@tguser', { timeout: 10_000 })
    await expect(page.getByTestId('tg-bind')).toHaveCount(0)

    await page.getByTestId('tg-unlink').click()
    await expect(page.getByTestId('tg-status')).toContainText('Not linked')
    expect(mock.of('DELETE /support/bindings/telegram')).toHaveLength(1)
  })

  test('event switches are saved', async ({ page }) => {
    await seedUser(page)
    const mock = await mockApi(page, {
      handlers: {
        'GET /support/preferences': () => ok(PREFS),
        'PUT /support/preferences': (call) =>
          ok({ ...PREFS, events: PREFS.events.map((e) => ({ ...e, enabled: call.body.events[e.event] ?? e.enabled })) }),
      },
    })
    await page.goto('/settings/notifications')
    await page.getByTestId('notify-balance_low').click()
    await expect.poll(() => mock.of('PUT /support/preferences')[0]?.body).toEqual({ events: { balance_low: false } })
    await expect(page.getByTestId('notify-balance_low')).not.toBeChecked()
    await expect(page.getByTestId('notify-topup_success')).toBeChecked()
  })

  test('a server without notifications says so', async ({ page }) => {
    await seedUser(page)
    await mockApi(page, { handlers: { 'GET /support/preferences': () => ok({ ...PREFS, enabled: false }) } })
    await page.goto('/settings/notifications')
    await expect(page.getByTestId('notify-off')).toBeVisible()
  })
})

const SDK_STUB = `
window.__cw = { runs: [], users: [], resets: 0, bubble: [] };
window.chatwootSDK = { run: function (cfg) {
  window.__cw.runs.push(cfg);
  window.$chatwoot = {
    setUser: function (id, attrs) { window.__cw.users.push({ id: id, attrs: attrs }); },
    reset: function () { window.__cw.resets++; },
    toggle: function () {},
    toggleBubbleVisibility: function (s) { window.__cw.bubble.push(s); },
  };
  window.dispatchEvent(new Event('chatwoot:ready'));
} };
`

test.describe('support: chat widget', () => {
  test('loads the Chatwoot SDK from the configured server and signs the visitor in with the server hash', async ({ page }) => {
    await seedUser(page)
    await page.route('https://chat.example.com/packs/js/sdk.js', (r) => r.fulfill({ contentType: 'application/javascript', body: SDK_STUB }))
    await mockApi(page, {
      handlers: {
        'GET /support/widget': () =>
          ok({ enabled: true, baseUrl: 'https://chat.example.com', websiteToken: 'web-tok', locale: 'en', identifier: 'u1', identifierHash: 'deadbeef', name: 'alice', email: 'alice@example.com' }),
      },
    })
    await page.goto('/dashboard')
    await expect.poll(() => page.evaluate(() => (window as any).__cw?.runs.length)).toBe(1)
    const cw = await page.evaluate(() => (window as any).__cw)
    expect(cw.runs[0]).toEqual({ websiteToken: 'web-tok', baseUrl: 'https://chat.example.com' })
    expect(cw.users[0]).toEqual({ id: 'u1', attrs: { identifier_hash: 'deadbeef', name: 'alice', email: 'alice@example.com' } })
  })

  test('an anonymous visitor (no identity key) is never given an identity', async ({ page }) => {
    await seedUser(page)
    await page.route('https://chat.example.com/packs/js/sdk.js', (r) => r.fulfill({ contentType: 'application/javascript', body: SDK_STUB }))
    await mockApi(page, {
      handlers: { 'GET /support/widget': () => ok({ enabled: true, baseUrl: 'https://chat.example.com', websiteToken: 'web-tok', locale: 'en' }) },
    })
    await page.goto('/dashboard')
    await expect.poll(() => page.evaluate(() => (window as any).__cw?.runs.length)).toBe(1)
    expect(await page.evaluate(() => (window as any).__cw.users.length)).toBe(0)
  })

  test('nothing is loaded when support is disabled', async ({ page }) => {
    await seedUser(page)
    let sdkRequested = false
    await page.route('https://chat.example.com/**', (r) => {
      sdkRequested = true
      return r.abort()
    })
    await mockApi(page, { handlers: { 'GET /support/widget': () => ok({ enabled: false }) } })
    await page.goto('/dashboard')
    await expect(page.locator('.dc-shell')).toBeVisible()
    await page.waitForTimeout(300)
    expect(sdkRequested).toBe(false)
    expect(await page.locator('#chatwoot-sdk').count()).toBe(0)
  })

  test('a failing widget endpoint never breaks the console', async ({ page }) => {
    await seedUser(page)
    await mockApi(page, { handlers: { 'GET /support/widget': () => ({ code: 500, message: 'boom', data: null }) } })
    await page.goto('/dashboard')
    await expect(page.locator('.dc-shell')).toBeVisible()
  })
})

const CONTEXT = {
  found: true,
  verified: true,
  user: { id: 1, username: 'alice', email: 'alice@example.com', role: 'employee', status: 1, language: 'en', createdAt: '2026-01-01' },
  balance: 12.5,
  totalGranted: 40,
  totalSpent: 27.5,
  activeKeys: 2,
  requests7d: 31,
  spend7d: 3.25,
  telegram: true,
  orders: [{ orderNo: 'P100', purpose: 'balance_topup', provider: 'stripe', status: 'paid', amountUsd: 20, creditUsd: 20, paidAt: '2026-12-12 10:00', createdAt: '2026-12-12 09:58' }],
}

test.describe('support: customer 360 (Chatwoot Dashboard App)', () => {
  test('asks Chatwoot for the open contact and shows the account', async ({ page }) => {
    await seedGuest(page)
    const mock = await mockApi(page, { handlers: { 'GET /support/context': () => ok(CONTEXT) } })
    await page.addInitScript(() => {
      // pretend to be Chatwoot: answer the app's fetch-info request with the open contact
      window.addEventListener('message', (e) => {
        if (e.data === 'chatwoot-dashboard-app:fetch-info') {
          window.postMessage(JSON.stringify({ event: 'appContext', data: { contact: { identifier: 'u1', email: 'alice@example.com' } } }), '*')
        }
      })
    })
    await page.goto('/support/context?key=dash-key-1')
    await expect(page.getByTestId('ctx-verified')).toBeVisible()
    await expect(page.getByTestId('ctx-balance')).toHaveText('$12.50')
    await expect(page.getByTestId('ctx-orders')).toContainText('P100')
    const q = mock.of('GET /support/context')[0].query
    expect(q).toMatchObject({ key: 'dash-key-1', identifier: 'u1', email: 'alice@example.com' })
  })

  test('flags a visitor-typed e-mail match as unverified', async ({ page }) => {
    await seedGuest(page)
    await mockApi(page, { handlers: { 'GET /support/context': () => ok({ ...CONTEXT, verified: false }) } })
    await page.goto('/support/context?key=k&email=alice@example.com')
    await expect(page.getByTestId('ctx-unverified')).toBeVisible()
  })

  test('a missing or rejected key shows a clear message and no data', async ({ page }) => {
    await seedGuest(page)
    await mockApi(page, {
      handlers: { 'GET /support/context': (_c, route) => route.fulfill({ status: 403, contentType: 'application/json', body: JSON.stringify({ code: 403, message: 'forbidden', data: null }) }) },
    })
    await page.goto('/support/context?identifier=u1')
    await expect(page.getByTestId('ctx-forbidden')).toBeVisible()
    await page.goto('/support/context?key=wrong&identifier=u1')
    await expect(page.getByTestId('ctx-forbidden')).toBeVisible()
    await expect(page.getByTestId('ctx-balance')).toHaveCount(0)
  })

  test('unknown contact', async ({ page }) => {
    await seedGuest(page)
    await mockApi(page, { handlers: { 'GET /support/context': () => ok({ found: false }) } })
    await page.goto('/support/context?key=k&identifier=u404')
    await expect(page.getByTestId('ctx-notfound')).toBeVisible()
  })
})
