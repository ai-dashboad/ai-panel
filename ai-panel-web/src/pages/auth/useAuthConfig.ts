import { useEffect, useState } from 'react'
import { authApi } from '@/api/auth'
import type { AuthConfig } from '@/types/auth'

/** Everything off: what the login page shows when `/auth/config` is unavailable. */
export const EMPTY_AUTH_CONFIG: AuthConfig = {}

let cached: AuthConfig | null = null

function sanitize(raw: unknown): AuthConfig {
  if (!raw || typeof raw !== 'object') return EMPTY_AUTH_CONFIG
  const c = raw as AuthConfig
  return {
    registration: typeof c.registration === 'boolean' ? c.registration : undefined,
    registrationMode: typeof c.registrationMode === 'string' ? c.registrationMode : undefined,
    inviteRequired: c.inviteRequired === true,
    passwordReset: c.passwordReset === true,
    passkey: c.passkey === true,
    qr: c.qr === true,
    totp: c.totp === true,
    oauth: Array.isArray(c.oauth) ? c.oauth.filter((o) => o && typeof o.id === 'string' && o.id) : [],
    captcha: c.captcha && typeof c.captcha.siteKey === 'string' && c.captcha.siteKey ? c.captcha : null,
  }
}

/** Loads GET /auth/config once per page load; any failure degrades to password-only login. */
export function useAuthConfig(): { config: AuthConfig; loaded: boolean } {
  const [config, setConfig] = useState<AuthConfig>(cached ?? EMPTY_AUTH_CONFIG)
  const [loaded, setLoaded] = useState(cached !== null)

  useEffect(() => {
    if (cached) return
    let cancelled = false
    authApi
      .config()
      .then((res) => {
        cached = sanitize(res.data)
      })
      .catch(() => {
        // Do not cache failures: a retry on next mount is cheap.
        cached = null
      })
      .finally(() => {
        if (cancelled) return
        setConfig(cached ?? EMPTY_AUTH_CONFIG)
        setLoaded(true)
      })
    return () => {
      cancelled = true
    }
  }, [])

  return { config, loaded }
}

/** Test helper: forget the cached config (page reloads do this anyway). */
export function resetAuthConfigCache() {
  cached = null
}
