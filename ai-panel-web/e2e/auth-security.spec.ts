import { expect, test, type Page } from '@playwright/test'
import { fail, mockApi, ok, seedSession, type Handler } from './auth-helpers'

const CODES = Array.from({ length: 10 }, (_, i) => `rc${String(i).padStart(2, '0')}-abcde`)
const NEW_CODES = Array.from({ length: 10 }, (_, i) => `nw${String(i).padStart(2, '0')}-fghij`)
const SECRET = 'JBSWY3DPEHPK3PXP'

interface State {
  hasPassword: boolean
  totpEnabled: boolean
  recoveryCodesRemaining: number
  passkeys: { id: string; name: string; createdAt: string; lastUsedAt: string | null }[]
  oauth: { provider: string; displayName: string; linkedAt: string }[]
}

function baseState(over: Partial<State> = {}): State {
  return { hasPassword: true, totpEnabled: false, recoveryCodesRemaining: 0, passkeys: [], oauth: [], ...over }
}

function securityHandlers(state: State): Record<string, Handler> {
  return {
    'GET /users/me/security': () => ok(state),
    'GET /users/me/security/events': () =>
      ok([
        { at: '2026-12-12T10:00:00Z', method: 'password', ip: '203.0.113.5', userAgent: 'Mozilla/5.0 Chrome/130', newDevice: true, success: true },
        { at: '2026-12-11T09:00:00Z', method: 'passkey', ip: '198.51.100.7', userAgent: 'Safari', newDevice: false, success: true },
        { at: '2026-12-10T08:00:00Z', method: 'password', ip: '192.0.2.1', userAgent: 'curl', newDevice: false, success: false },
      ]),
    'POST /users/me/2fa/totp/setup': (c) =>
      c.body.password === 'pw-ok'
        ? ok({ secret: SECRET, otpauthUrl: `otpauth://totp/AI%20Panel:alice?secret=${SECRET}&issuer=AI%20Panel` })
        : fail(401, 'Invalid password'),
    'POST /users/me/2fa/totp/enable': (c) => {
      if (c.body.code !== '123456') return fail(401, 'Invalid code')
      state.totpEnabled = true
      state.recoveryCodesRemaining = 10
      return ok({ recoveryCodes: CODES })
    },
    'POST /users/me/2fa/totp/disable': (c) => {
      if (c.body.password !== 'pw-ok' || c.body.code !== '123456') return fail(401, 'bad')
      state.totpEnabled = false
      state.recoveryCodesRemaining = 0
      return ok({})
    },
    'POST /users/me/2fa/recovery-codes/regenerate': (c) => {
      if (c.body.password !== 'pw-ok' || c.body.code !== '123456') return fail(401, 'bad')
      state.recoveryCodesRemaining = 10
      return ok({ recoveryCodes: NEW_CODES })
    },
  }
}

const CONFIG = {
  totp: true,
  passkey: true,
  oauth: [
    { id: 'github', name: 'GitHub' },
    { id: 'google', name: 'Google' },
  ],
}

async function openSecurity(page: Page) {
  await page.goto('/settings/security')
  await expect(page.getByTestId('security-panel')).toBeVisible()
}

test.describe('settings: security', () => {
  test.beforeEach(async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await seedSession(page)
  })

  test('route + sidebar entry open the Security tab', async ({ page }) => {
    await mockApi(page, { config: CONFIG, handlers: securityHandlers(baseState()) })
    await page.goto('/settings')
    await expect(page.getByRole('tab', { name: /^security$/i })).toHaveAttribute('aria-selected', 'false')
    await page.getByRole('menuitem', { name: /security$/i }).click()
    await expect(page).toHaveURL(/\/settings\/security$/)
    await expect(page.getByRole('tab', { name: /^security$/i })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByTestId('security-panel')).toBeVisible()
    // the existing change-password form is still there
    await expect(page.getByRole('heading', { name: /change password/i })).toBeVisible()
    await page.getByRole('tab', { name: /^profile$/i }).click()
    await expect(page).toHaveURL(/\/settings$/)
  })

  test('TOTP wizard: password -> QR + secret -> code -> 10 recovery codes (copy/download, shown once)', async ({ page }) => {
    const state = baseState()
    const api = await mockApi(page, { config: CONFIG, handlers: securityHandlers(state) })
    await openSecurity(page)
    await expect(page.getByTestId('totp-status')).toHaveText(/not enabled/i)

    await page.getByTestId('totp-enable').click()
    const dialog = page.getByRole('dialog')
    // Step 1: wrong password keeps us on step 1 with an inline error (and does NOT log us out)
    await dialog.getByLabel(/current password/i).fill('wrong')
    await dialog.getByRole('button', { name: /next$/i }).click()
    await expect(dialog.getByText(/password is incorrect/i)).toBeVisible()
    await expect(page).toHaveURL(/\/settings\/security$/)
    await dialog.getByLabel(/current password/i).fill('pw-ok')
    await dialog.getByRole('button', { name: /next$/i }).click()

    // Step 2: secret + QR (otpauth)
    await expect(dialog.getByTestId('totp-secret')).toHaveText(SECRET)
    await expect(dialog.getByTestId('qr-svg')).toBeVisible()
    await dialog.getByLabel(/6-digit code/i).pressSequentially('12ab3456')
    await expect(dialog.getByLabel(/6-digit code/i)).toHaveValue('123456')
    await dialog.getByLabel(/6-digit code/i).fill('000000')
    await dialog.getByRole('button', { name: /verify and enable/i }).click()
    await expect(dialog.getByText(/code is not valid/i)).toBeVisible()
    await dialog.getByLabel(/6-digit code/i).fill('123456')
    await dialog.getByRole('button', { name: /verify and enable/i }).click()

    // Step 3: recovery codes, shown once, cannot be dismissed by accident
    const codes = dialog.getByTestId('recovery-codes')
    await expect(codes).toBeVisible()
    await expect(codes.locator('li')).toHaveCount(10)
    await expect(codes).toContainText(/shown only once/i)
    await expect(codes.locator('li').first()).toHaveText(CODES[0])
    await expect(dialog.getByTestId('recovery-done')).toBeDisabled()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('recovery-codes')).toBeVisible()

    await dialog.getByTestId('recovery-copy').click()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(CODES.join('\n'))
    const [download] = await Promise.all([page.waitForEvent('download'), dialog.getByTestId('recovery-download').click()])
    expect(download.suggestedFilename()).toBe('ai-panel-recovery-codes.txt')

    await dialog.getByTestId('recovery-saved').check()
    await dialog.getByTestId('recovery-done').click()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(page.getByTestId('totp-status')).toHaveText(/enabled/i)
    await expect(page.getByTestId('recovery-remaining')).toContainText('10')
    expect(api.of('POST /users/me/2fa/totp/setup')[0].body).toEqual({ password: 'wrong' })
    expect(api.of('POST /users/me/2fa/totp/enable').at(-1)!.body).toEqual({ code: '123456' })
  })

  test('regenerate recovery codes and disable 2FA', async ({ page }) => {
    const state = baseState({ totpEnabled: true, recoveryCodesRemaining: 3 })
    const api = await mockApi(page, { config: CONFIG, handlers: securityHandlers(state) })
    await openSecurity(page)
    await expect(page.getByTestId('totp-status')).toHaveText(/enabled/i)
    await expect(page.getByTestId('recovery-remaining')).toContainText('3')

    await page.getByTestId('totp-regen').click()
    let dialog = page.getByRole('dialog')
    await dialog.getByLabel(/current password/i).fill('pw-ok')
    await dialog.getByLabel(/authentication code/i).fill('123456')
    await dialog.getByRole('button', { name: /regenerate recovery codes/i }).click()
    await expect(dialog.getByTestId('recovery-codes').locator('li')).toHaveCount(10)
    await expect(dialog.getByTestId('recovery-codes').locator('li').first()).toHaveText(NEW_CODES[0])
    await dialog.getByTestId('recovery-saved').check()
    await dialog.getByTestId('recovery-done').click()
    await expect(page.getByTestId('recovery-remaining')).toContainText('10')
    expect(api.of('POST /users/me/2fa/recovery-codes/regenerate')[0].body).toEqual({ password: 'pw-ok', code: '123456' })

    await page.getByTestId('totp-disable').click()
    dialog = page.getByRole('dialog')
    await dialog.getByLabel(/current password/i).fill('pw-ok')
    await dialog.getByLabel(/authentication code/i).fill('123456')
    await dialog.getByRole('button', { name: /disable$/i }).click()
    await expect(page.getByTestId('totp-status')).toHaveText(/not enabled/i)
    expect(api.of('POST /users/me/2fa/totp/disable')[0].body).toEqual({ password: 'pw-ok', code: '123456' })
  })

  test('TOTP card is hidden when the server does not offer TOTP and it is off', async ({ page }) => {
    await mockApi(page, { config: { oauth: [] }, handlers: securityHandlers(baseState()) })
    await openSecurity(page)
    await expect(page.getByTestId('totp-enable')).toHaveCount(0)
    await expect(page.getByText('Two-factor authentication')).toHaveCount(0)
  })

  test('passkeys: list, add via navigator.credentials.create, delete with password', async ({ page }) => {
    await page.addInitScript(() => {
      navigator.credentials.create = async (opts: any) => {
        ;(window as any).__createArgs = {
          challenge: Array.from(new Uint8Array(opts.publicKey.challenge)),
          userId: Array.from(new Uint8Array(opts.publicKey.user.id)),
          exclude: (opts.publicKey.excludeCredentials || []).length,
          uv: opts.publicKey.authenticatorSelection?.userVerification,
          attestation: opts.publicKey.attestation,
        }
        const buf = (...n: number[]) => new Uint8Array(n).buffer
        return {
          id: 'new-cred',
          rawId: buf(9, 9),
          type: 'public-key',
          getClientExtensionResults: () => ({}),
          response: { attestationObject: buf(1, 2, 3), clientDataJSON: buf(123), getTransports: () => ['internal'] },
        } as any
      }
    })
    const state = baseState({
      passkeys: [{ id: 'pk1', name: 'Work laptop', createdAt: '2026-11-01T00:00:00Z', lastUsedAt: null }],
    })
    const api = await mockApi(page, {
      config: CONFIG,
      handlers: {
        ...securityHandlers(state),
        'POST /users/me/passkeys/register/begin': () =>
          ok({ sessionId: 'reg-1', options: { publicKey: { challenge: 'AQID', user: { id: 'BAU', name: 'alice', displayName: 'Alice' }, rp: { name: 'x' }, pubKeyCredParams: [], authenticatorSelection: { userVerification: 'required' }, attestation: 'none' } } }),
        'POST /users/me/passkeys/register/finish': (c) => {
          state.passkeys.push({ id: 'pk2', name: c.body.name, createdAt: '2026-12-12T00:00:00Z', lastUsedAt: null })
          return ok({ id: 'pk2' })
        },
        'DELETE /users/me/passkeys/pk1': (c) => {
          if (c.body.password !== 'pw-ok') return fail(401, 'bad password')
          state.passkeys = state.passkeys.filter((p) => p.id !== 'pk1')
          return ok({})
        },
      },
    })
    await openSecurity(page)
    const list = page.getByTestId('passkey-list')
    await expect(list).toContainText('Work laptop')
    await expect(list).toContainText(/never used/i)

    await page.getByTestId('passkey-add').click()
    await page.getByRole('dialog').getByLabel(/^name$/i).fill('Phone')
    await page.getByRole('dialog').getByRole('button', { name: /continue/i }).click()
    await expect(list).toContainText('Phone')
    expect(await page.evaluate(() => (window as any).__createArgs)).toEqual({ challenge: [1, 2, 3], userId: [4, 5], exclude: 0, uv: 'required', attestation: 'none' })
    const fin = api.of('POST /users/me/passkeys/register/finish')[0].body
    expect(fin).toMatchObject({ sessionId: 'reg-1', name: 'Phone', credential: { id: 'new-cred', rawId: 'CQk', response: { attestationObject: 'AQID', clientDataJSON: 'ew', transports: ['internal'] } } })

    await page.getByRole('button', { name: /delete passkey work laptop/i }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(/current password/i).fill('nope')
    await dialog.getByRole('button', { name: /delete$/i }).click()
    await expect(dialog.getByText(/password or code is incorrect/i)).toBeVisible()
    await dialog.getByLabel(/current password/i).fill('pw-ok')
    await dialog.getByRole('button', { name: /delete$/i }).click()
    await expect(list).not.toContainText('Work laptop')
    expect(api.of('DELETE /users/me/passkeys/pk1').at(-1)!.body).toEqual({ password: 'pw-ok' })
  })

  test('linked accounts: unlink, link starts the provider flow, recent sign-ins listed', async ({ page }) => {
    const state = baseState({ oauth: [{ provider: 'github', displayName: 'GitHub', linkedAt: '2026-10-01T00:00:00Z' }] })
    const api = await mockApi(page, {
      config: CONFIG,
      handlers: {
        ...securityHandlers(state),
        'DELETE /users/me/oauth/github': () => {
          state.oauth = []
          return ok({})
        },
        'POST /users/me/oauth/google/link/start': () => ok({ url: '/provider-consent?state=s1' }),
      },
    })
    await openSecurity(page)
    // only unlinked providers offer "Link"
    await expect(page.getByTestId('oauth-link-github')).toHaveCount(0)
    await expect(page.getByTestId('oauth-link-google')).toBeVisible()
    await expect(page.getByTestId('oauth-list')).toContainText('GitHub')

    // recent activity
    const table = page.getByTestId('events-table')
    await expect(table).toContainText('203.0.113.5')
    await expect(table).toContainText(/new device/i)
    await expect(table).toContainText(/failed/i)
    await expect(table).toContainText('Passkey')

    await page.getByTestId('oauth-unlink-github').click()
    await page.getByRole('button', { name: /unlink$/i }).last().click()
    await expect(page.getByTestId('oauth-list')).toHaveCount(0)
    await expect(page.getByTestId('oauth-link-github')).toBeVisible()
    expect(api.of('DELETE /users/me/oauth/github')).toHaveLength(1)

    await page.getByTestId('oauth-link-google').click()
    await page.waitForURL(/\/provider-consent\?state=s1/)
    // the backend is told where to return to after the provider round trip
    expect(api.of('POST /users/me/oauth/google/link/start')[0].body).toEqual({ redirect: '/settings/security' })
  })

  test('returning from a successful link: toast, refreshed list, clean URL', async ({ page }) => {
    const state = baseState({ oauth: [{ provider: 'google', displayName: 'Google', linkedAt: '2026-12-12T00:00:00Z' }] })
    const api = await mockApi(page, { config: CONFIG, handlers: securityHandlers(state) })
    await page.goto('/settings/security?oauth_linked=google')
    await expect(page.getByText(/google linked/i)).toBeVisible()
    await expect(page.getByTestId('oauth-list')).toContainText('Google')
    await expect(page).toHaveURL(/\/settings\/security$/)
    expect(api.of('GET /users/me/security').length).toBeGreaterThan(0)
  })

  for (const code of ['oauth_already_linked', 'oauth_denied', 'oauth_failed', 'oauth_disabled', 'oauth_email_unverified', 'oauth_weird']) {
    test(`returning from a failed link (?oauth_error=${code}) shows a localized error and cleans the URL`, async ({ page }) => {
      await mockApi(page, { config: CONFIG, handlers: securityHandlers(baseState()) })
      await page.goto(`/settings/security?oauth_error=${code}`)
      const toast = page.locator('.ant-message-error')
      await expect(toast).toBeVisible()
      await expect(toast).not.toContainText('oauth_')
      await expect(toast).not.toContainText('security.')
      if (code === 'oauth_already_linked') await expect(toast).toContainText(/already linked to another user/i)
      await expect(page).toHaveURL(/\/settings\/security$/)
      await expect(page.getByTestId('security-panel')).toBeVisible()
    })
  }

  test('removing the last sign-in method (409) is explained for passkeys and OAuth', async ({ page }) => {
    const state = baseState({
      hasPassword: false,
      passkeys: [{ id: '7', name: 'Only key', createdAt: '2026-11-01T00:00:00Z', lastUsedAt: null }],
      oauth: [{ provider: 'github', displayName: 'GitHub', linkedAt: '2026-10-01T00:00:00Z' }],
    })
    const api = await mockApi(page, {
      config: CONFIG,
      handlers: {
        ...securityHandlers(state),
        'DELETE /users/me/passkeys/7': () => fail(409, 'last sign-in method'),
        'DELETE /users/me/oauth/github': () => fail(409, 'last sign-in method'),
      },
    })
    await openSecurity(page)
    // password-less account: the passkey delete confirmation asks for a code and sends {code}
    await page.getByRole('button', { name: /delete passkey only key/i }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(/authentication code/i).fill('123456')
    await dialog.getByRole('button', { name: /delete$/i }).click()
    await expect(dialog.getByText(/your only sign-in method.*add a password/i)).toBeVisible()
    expect(api.of('DELETE /users/me/passkeys/7')[0].body).toEqual({ code: '123456' })
    await dialog.getByRole('button', { name: /cancel/i }).click()

    await page.getByTestId('oauth-unlink-github').click()
    await page.getByRole('button', { name: /unlink$/i }).last().click()
    await expect(page.locator('.ant-message-error')).toContainText(/your only sign-in method.*add a password/i)
    await expect(page.getByTestId('oauth-list')).toContainText('GitHub')
  })

  test('an unlink the server refuses is explained', async ({ page }) => {
    const state = baseState({ hasPassword: false, oauth: [{ provider: 'github', displayName: 'GitHub', linkedAt: '2026-10-01T00:00:00Z' }] })
    await mockApi(page, {
      config: CONFIG,
      handlers: { ...securityHandlers(state), 'DELETE /users/me/oauth/github': () => fail(400, 'only login method') },
    })
    await openSecurity(page)
    await page.getByTestId('oauth-unlink-github').click()
    await page.getByRole('button', { name: /unlink$/i }).last().click()
    await expect(page.getByText(/may be your only sign-in method/i)).toBeVisible()
    await expect(page.getByTestId('oauth-list')).toContainText('GitHub')
  })

  test('load failure offers a retry and does not break the password form', async ({ page }) => {
    let broken = true
    await mockApi(page, {
      config: CONFIG,
      handlers: {
        ...securityHandlers(baseState()),
        'GET /users/me/security': () => (broken ? fail(500, 'boom') : ok(baseState())),
      },
    })
    await page.goto('/settings/security')
    await expect(page.getByText(/could not load your security settings/i)).toBeVisible()
    await expect(page.getByRole('heading', { name: /change password/i })).toBeVisible()
    broken = false
    await page.getByRole('button', { name: /^retry$/i }).click()
    await expect(page.getByTestId('security-panel')).toBeVisible()
  })
})
