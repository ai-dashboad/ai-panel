import { expect, test } from '@playwright/test'
import { FULL_CONFIG, LOGIN_RESULT, fail, fillCredentials, mockApi, ok, seedGuest, storedToken } from './auth-helpers'

test.describe('login page: capability discovery', () => {
  test.beforeEach(async ({ page }) => {
    await seedGuest(page)
  })

  for (const [name, config] of [
    ['config request fails (HTTP 500)', 'fail'],
    ['config is empty', {}],
  ] as const) {
    test(`password-only login when ${name}`, async ({ page }) => {
      const api = await mockApi(page, {
        config,
        handlers: {
          'POST /auth/login': (c) =>
            c.body.password === 'secret-pass' ? ok(LOGIN_RESULT) : fail(401, 'Invalid credentials'),
        },
      })
      await page.goto('/login')
      await expect(page.getByRole('button', { name: /sign in$/i })).toBeVisible()
      await expect(page.getByTestId('passkey-btn')).toHaveCount(0)
      await expect(page.getByTestId('qr-panel')).toHaveCount(0)
        // the link is always there: without email reset it leads to the "ask an administrator" help card
      await expect(page.getByTestId('forgot-link')).toBeVisible()
      await expect(page.locator('[data-testid^="oauth-"]')).toHaveCount(0)
      // Registration link stays when the config does not say registration is off.
      await expect(page.getByRole('link', { name: /create one/i })).toBeVisible()

      // Wrong password: inline error, stays on /login (no global logout redirect), no token stored.
      await fillCredentials(page, 'alice', 'nope-nope')
      await page.getByRole('button', { name: /sign in$/i }).click()
      await expect(page.getByTestId('login-error')).toContainText(/invalid username or password/i)
      await expect(page).toHaveURL(/\/login$/)
      expect(await storedToken(page)).toBe('')

      await page.getByLabel(/^password$/i).fill('secret-pass')
      await page.getByRole('button', { name: /sign in$/i }).click()
      await page.waitForURL(/\/dashboard/)
      expect(await storedToken(page)).toBe('jwt-e2e-token')
      expect(api.of('POST /auth/login')).toHaveLength(2)
    })
  }

  test('all capabilities appear when /auth/config enables them', async ({ page }) => {
    await mockApi(page, { config: FULL_CONFIG })
    await page.goto('/login')
    await expect(page.getByTestId('forgot-link')).toBeVisible()
    await expect(page.getByTestId('passkey-btn')).toBeVisible()
    for (const [id, name] of [
      ['github', 'GitHub'],
      ['google', 'Google'],
      ['discord', 'Discord'],
    ]) {
      const btn = page.getByTestId(`oauth-${id}`)
      await expect(btn).toBeVisible()
      await expect(btn).toContainText(`Continue with ${name}`)
      await expect(btn).toHaveAttribute('href', `/api/v1/auth/oauth/${id}/start?redirect=%2Fdashboard`)
    }
    await expect(page.getByTestId('qr-panel')).toBeVisible()
    // registration:false hides the sign-up link
    await expect(page.getByRole('link', { name: /create one/i })).toHaveCount(0)
  })

  test('only advertised capabilities show (partial config)', async ({ page }) => {
    await mockApi(page, { config: { oauth: [{ id: 'github', name: 'GitHub' }], passwordReset: false } })
    await page.goto('/login')
    await expect(page.getByTestId('oauth-github')).toBeVisible()
    await expect(page.getByTestId('oauth-google')).toHaveCount(0)
    await expect(page.getByTestId('passkey-btn')).toHaveCount(0)
    await expect(page.getByTestId('qr-panel')).toHaveCount(0)
    // the link is always there: without email reset it leads to the "ask an administrator" help card
    await expect(page.getByTestId('forgot-link')).toBeVisible()
  })

  test('passkey button is hidden when the browser has no WebAuthn', async ({ page }) => {
    await page.addInitScript(() => {
      // @ts-expect-error simulate an old browser
      delete window.PublicKeyCredential
    })
    await mockApi(page, { config: FULL_CONFIG })
    await page.goto('/login')
    await expect(page.getByTestId('forgot-link')).toBeVisible()
    await expect(page.getByTestId('passkey-btn')).toHaveCount(0)
  })
})

test.describe('login: throttling and captcha', () => {
  test.beforeEach(async ({ page }) => {
    await seedGuest(page)
  })

  test('429 shows a countdown and locks the form until it ends', async ({ page }) => {
    const api = await mockApi(page, {
      handlers: { 'POST /auth/login': () => fail(429, 'Too many attempts', { retryAfter: 3 }) },
    })
    await page.goto('/login')
    await fillCredentials(page)
    const submit = page.getByRole('button', { name: /sign in$/i })
    await submit.click()

    const alert = page.getByTestId('lock-alert')
    await expect(alert).toContainText(/try again in 3s/i)
    await expect(submit).toBeDisabled()
    await expect(alert).toContainText(/try again in [12]s/i, { timeout: 3000 })
    await expect(alert).toHaveCount(0, { timeout: 5000 })
    await expect(submit).toBeEnabled()
    expect(api.of('POST /auth/login')).toHaveLength(1)
  })

  test('4301 renders Turnstile (script loaded from config siteKey) and retries with the token', async ({ page }) => {
    // Mock the Cloudflare script: a stub widget with a "solve" button that yields a token.
    let scriptRequests = 0
    await page.route('https://challenges.cloudflare.com/turnstile/v0/api.js**', (route) => {
      scriptRequests++
      return route.fulfill({
        contentType: 'application/javascript',
        body: `window.__ts = { renders: [], resets: 0 };
window.turnstile = {
  render(el, opts) {
    window.__ts.renders.push(opts.sitekey);
    const b = document.createElement('button');
    b.type = 'button'; b.textContent = 'solve-captcha';
    b.onclick = () => opts.callback('captcha-token-' + (window.__ts.renders.length + window.__ts.resets));
    el.appendChild(b);
    return 'widget-1';
  },
  reset() { window.__ts.resets++; },
  remove() {},
};`,
      })
    })
    const api = await mockApi(page, {
      config: { captcha: { provider: 'turnstile', siteKey: 'test-site-key' } },
      handlers: {
        'POST /auth/login': (c) => {
          if (!c.body.captchaToken) return fail(4301, 'Captcha required', { captchaRequired: true })
          return c.body.password === 'secret-pass' ? ok(LOGIN_RESULT) : fail(401, 'Invalid credentials')
        },
      },
    })
    await page.goto('/login')
    // No widget (and no script) until the server asks for it.
    await expect(page.getByTestId('turnstile')).toHaveCount(0)
    expect(scriptRequests).toBe(0)

    await fillCredentials(page)
    await page.getByRole('button', { name: /sign in$/i }).click()
    await expect(page.getByTestId('turnstile')).toBeVisible()
    await expect(page.getByText(/complete the verification/i)).toBeVisible()
    expect(await page.evaluate(() => (window as any).__ts.renders)).toEqual(['test-site-key'])

    // Solving the captcha retries the pending attempt automatically.
    await page.getByRole('button', { name: 'solve-captcha' }).click()
    await page.waitForURL(/\/dashboard/)
    const logins = api.of('POST /auth/login')
    expect(logins).toHaveLength(2)
    expect(logins[0].body.captchaToken).toBeUndefined()
    expect(logins[1].body).toMatchObject({ usernameOrEmail: 'alice', password: 'secret-pass', captchaToken: 'captcha-token-1' })
  })

  test('a failed captcha retry resets the widget and shows the credential error', async ({ page }) => {
    await page.route('https://challenges.cloudflare.com/turnstile/v0/api.js**', (route) =>
      route.fulfill({
        contentType: 'application/javascript',
        body: `window.__ts = { resets: 0 };
window.turnstile = { render(el, o) { const b = document.createElement('button'); b.type='button'; b.textContent='solve-captcha'; b.onclick = () => o.callback('t'); el.appendChild(b); return 'w'; }, reset() { window.__ts.resets++; }, remove() {} };`,
      }),
    )
    await mockApi(page, {
      config: { captcha: { provider: 'turnstile', siteKey: 'k' } },
      handlers: {
        'POST /auth/login': (c) => (c.body.captchaToken ? fail(401, 'Invalid credentials') : fail(4301, 'Captcha required')),
      },
    })
    await page.goto('/login')
    await fillCredentials(page, 'alice', 'wrong-pass')
    await page.getByRole('button', { name: /sign in$/i }).click()
    await page.getByRole('button', { name: 'solve-captcha' }).click()
    await expect(page.getByTestId('login-error')).toContainText(/invalid username or password/i)
    await expect.poll(() => page.evaluate(() => (window as any).__ts.resets)).toBe(1)
    await expect(page).toHaveURL(/\/login$/)
  })
})

test.describe('login: MFA step', () => {
  test.beforeEach(async ({ page }) => {
    await seedGuest(page)
  })

  const mfaLogin = () => ok({ mfaRequired: true, mfaToken: 'mfa-token-1', methods: ['totp', 'recovery'] })

  test('TOTP code: focused, digits only, auto-submits at 6 digits', async ({ page }) => {
    const api = await mockApi(page, {
      handlers: {
        'POST /auth/login': mfaLogin,
        'POST /auth/mfa/verify': (c) => (c.body.code === '123456' ? ok(LOGIN_RESULT) : fail(401, 'Invalid code')),
      },
    })
    await page.goto('/login')
    await fillCredentials(page)
    await page.getByRole('button', { name: /sign in$/i }).click()

    const code = page.getByLabel(/authentication code/i)
    await expect(page.getByTestId('mfa-step')).toBeVisible()
    await expect(code).toBeFocused()
    expect(await storedToken(page)).toBe('') // no session before MFA completes

    // Non-digits are dropped; 6 digits submit without pressing anything.
    await code.pressSequentially('12ab3')
    await expect(code).toHaveValue('123')
    await code.pressSequentially('999')
    await expect(page.getByText(/not valid/i)).toBeVisible()
    await expect(code).toHaveValue('')
    await expect(code).toBeFocused()
    expect(api.of('POST /auth/mfa/verify')[0].body).toEqual({ mfaToken: 'mfa-token-1', code: '123999' })

    await code.pressSequentially('123456')
    await page.waitForURL(/\/dashboard/)
    expect(await storedToken(page)).toBe('jwt-e2e-token')
    expect(api.of('POST /auth/mfa/verify')[1].body).toEqual({ mfaToken: 'mfa-token-1', code: '123456' })
  })

  test('recovery code can be used instead', async ({ page }) => {
    const api = await mockApi(page, {
      handlers: {
        'POST /auth/login': mfaLogin,
        'POST /auth/mfa/verify': (c) => (c.body.recoveryCode === 'abcde-12345' ? ok(LOGIN_RESULT) : fail(401, 'bad')),
      },
    })
    await page.goto('/login')
    await fillCredentials(page)
    await page.getByRole('button', { name: /sign in$/i }).click()
    await page.getByTestId('mfa-toggle').click()
    const rec = page.getByLabel(/recovery code/i)
    await expect(rec).toBeFocused()
    await rec.fill('wrong-code')
    await page.getByRole('button', { name: /verify$/i }).click()
    await expect(page.getByText(/recovery code is not valid/i)).toBeVisible()
    await rec.fill('  abcde-12345 ')
    await page.getByRole('button', { name: /verify$/i }).click()
    await page.waitForURL(/\/dashboard/)
    expect(api.of('POST /auth/mfa/verify').at(-1)!.body).toEqual({ mfaToken: 'mfa-token-1', recoveryCode: 'abcde-12345' })
  })

  test('can go back to the password step', async ({ page }) => {
    await mockApi(page, { handlers: { 'POST /auth/login': mfaLogin } })
    await page.goto('/login')
    await fillCredentials(page)
    await page.getByRole('button', { name: /sign in$/i }).click()
    await page.getByRole('button', { name: /back to sign in/i }).click()
    await expect(page.getByLabel(/username or email/i)).toBeVisible()
  })
})

test.describe('login: passkey', () => {
  test('navigator.credentials.get round trip', async ({ page }) => {
    await seedGuest(page)
    await page.addInitScript(() => {
      const buf = (...n: number[]) => new Uint8Array(n).buffer
      ;(window as any).__getArgs = null
      navigator.credentials.get = async (opts: any) => {
        ;(window as any).__getArgs = {
          challenge: Array.from(new Uint8Array(opts.publicKey.challenge)),
          allow: opts.publicKey.allowCredentials.map((c: any) => Array.from(new Uint8Array(c.id))),
          rpId: opts.publicKey.rpId,
          uv: opts.publicKey.userVerification,
        }
        return {
          id: 'cred-id',
          rawId: buf(1, 2, 3),
          type: 'public-key',
          authenticatorAttachment: 'platform',
          getClientExtensionResults: () => ({}),
          response: {
            authenticatorData: buf(251, 255),
            clientDataJSON: buf(123, 125),
            signature: buf(250),
            userHandle: null,
          },
        } as any
      }
    })
    const api = await mockApi(page, {
      config: { passkey: true },
      handlers: {
        // challenge "AQID" = [1,2,3]; credential id "_-A" = [255,224]
        'POST /auth/passkey/login/begin': () =>
          ok({ sessionId: 'sess-1', options: { publicKey: { challenge: 'AQID', rpId: 'localhost', allowCredentials: [{ id: '_-A', type: 'public-key' }], userVerification: 'required' } } }),
        'POST /auth/passkey/login/finish': () => ok(LOGIN_RESULT),
      },
    })
    await page.goto('/login')
    await page.getByLabel(/username or email/i).fill('alice')
    await page.getByTestId('passkey-btn').click()
    await page.waitForURL(/\/dashboard/)

    expect(api.of('POST /auth/passkey/login/begin')[0].body).toEqual({ usernameOrEmail: 'alice' })
    expect(await page.evaluate(() => (window as any).__getArgs)).toEqual({
      challenge: [1, 2, 3],
      allow: [[255, 224]],
      rpId: 'localhost',
      uv: 'required', // the server's userVerification is passed through untouched
    })
    const finish = api.of('POST /auth/passkey/login/finish')[0].body
    expect(finish.sessionId).toBe('sess-1')
    expect(finish.credential).toMatchObject({
      id: 'cred-id',
      rawId: 'AQID',
      type: 'public-key',
      response: { authenticatorData: '-_8', clientDataJSON: 'e30', signature: '-g' },
    })
    expect(finish.credential.response.userHandle).toBeUndefined()
  })

  test('cancelling the browser prompt is not an error', async ({ page }) => {
    await seedGuest(page)
    await page.addInitScript(() => {
      navigator.credentials.get = async () => {
        throw new DOMException('cancelled', 'NotAllowedError')
      }
    })
    await mockApi(page, {
      config: { passkey: true },
      handlers: { 'POST /auth/passkey/login/begin': () => ok({ sessionId: 's', options: { challenge: 'AQID' } }) },
    })
    await page.goto('/login')
    await page.getByTestId('passkey-btn').click()
    await expect(page.getByText(/passkey sign-in was cancelled/i)).toBeVisible()
    await expect(page.getByTestId('login-error')).toHaveCount(0)
  })
})

test.describe('login: OAuth', () => {
  test.beforeEach(async ({ page }) => {
    await seedGuest(page)
  })

  test('/login/callback consumes the token fragment and clears it from the URL', async ({ page }) => {
    const api = await mockApi(page)
    // Record every URL the document ever had, to prove the token never stays in the address bar.
    await page.addInitScript(() => {
      ;(window as any).__urls = []
      const rec = () => (window as any).__urls.push(location.href)
      const rs = history.replaceState.bind(history)
      const ps = history.pushState.bind(history)
      history.replaceState = (...a: Parameters<History['replaceState']>) => (rs(...a), rec())
      history.pushState = (...a: Parameters<History['pushState']>) => (ps(...a), rec())
    })
    await page.goto('/login/callback#token=oauth-jwt&expiresAt=2030-01-01T00%3A00%3A00Z&redirect=%2Fusage')
    await page.waitForURL(/\/usage$/)
    expect(page.url()).not.toContain('oauth-jwt')
    expect(page.url()).not.toContain('#')
    expect(await storedToken(page)).toBe('oauth-jwt')
    const urls: string[] = await page.evaluate(() => (window as any).__urls)
    // (the router's own initial replaceState still carries the fragment; every later write must not)
    expect(urls.slice(1).filter((u) => u.includes('oauth-jwt') || u.includes('#'))).toEqual([])
    expect(urls.some((u) => u.endsWith('/login/callback'))).toBe(true)
    // The profile is loaded with the new token.
    expect(api.of('GET /users/me').length).toBeGreaterThan(0)
  })

  test('an off-site redirect in the fragment is ignored', async ({ page }) => {
    await mockApi(page)
    await page.goto('/login/callback#token=t1&redirect=https%3A%2F%2Fevil.example%2Fx')
    await page.waitForURL(/\/dashboard$/)
  })

  test('/login/callback with mfaToken enters the MFA step and scrubs the token', async ({ page }) => {
    const api = await mockApi(page, {
      handlers: { 'POST /auth/mfa/verify': () => ok(LOGIN_RESULT) },
    })
    await page.goto('/login/callback#mfaToken=oauth-mfa&redirect=%2Fusage')
    await expect(page.getByTestId('mfa-step')).toBeVisible()
    await expect(page).toHaveURL(/\/login$/)
    expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain('oauth-mfa')
    await page.getByLabel(/authentication code/i).pressSequentially('654321')
    await page.waitForURL(/\/usage$/)
    expect(api.of('POST /auth/mfa/verify')[0].body).toEqual({ mfaToken: 'oauth-mfa', code: '654321' })
  })

  test('/login/callback without a usable fragment shows an error', async ({ page }) => {
    await mockApi(page)
    await page.goto('/login/callback')
    await expect(page.getByText(/could not complete the sign-in/i)).toBeVisible()
  })

  for (const code of ['oauth_denied', 'oauth_failed', 'oauth_email_unverified', 'oauth_email_exists', 'oauth_disabled', 'oauth_already_linked']) {
    test(`/login?error=${code} shows a localized message and cleans the URL`, async ({ page }) => {
      await mockApi(page)
      await page.goto(`/login?error=${code}`)
      const alert = page.getByTestId('oauth-error')
      await expect(alert).toBeVisible()
      await expect(alert).not.toContainText('oauth_') // never a raw key
      await expect(alert).not.toContainText('auth.oauthError')
      await expect(page).toHaveURL(/\/login$/)
    })
  }

  test('unknown oauth error codes fall back to a generic message', async ({ page }) => {
    await mockApi(page)
    await page.goto('/login?error=oauth_weird')
    await expect(page.getByTestId('oauth-error')).toContainText(/sign-in with the provider failed/i)
  })

  test('oauth start link carries the post-login redirect', async ({ page }) => {
    await mockApi(page, { config: { oauth: [{ id: 'github', name: 'GitHub' }] } })
    await page.goto('/login?redirect=%2Fusage')
    await expect(page.getByTestId('oauth-github')).toHaveAttribute(
      'href',
      '/api/v1/auth/oauth/github/start?redirect=%2Fusage',
    )
  })
})
