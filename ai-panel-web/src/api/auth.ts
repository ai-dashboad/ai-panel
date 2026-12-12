import axios from 'axios'
import { ApiError, del, get, post } from './request'
import type {
  AuthConfig,
  LoginData,
  LoginResult,
  MfaVerifyRequest,
  PasskeyBeginResponse,
  PasswordLoginRequest,
  QrCreateResponse,
  QrDevice,
  QrStatusResponse,
  RecoveryCodesResponse,
  SecurityEvent,
  SecurityOverview,
  TotpSetupResponse,
} from '@/types/auth'

/**
 * Auth endpoints (contract: docs/AUTH_API.md).
 * Every call here is silent (no global toast) and never triggers the global 401 logout redirect:
 * on these endpoints a 401 means "wrong credentials / code", which the pages render inline.
 */
const quiet = { skipErrorToast: true, skipAuthRedirect: true } as const

/** Normalizes transport-level failures (HTTP 4xx/5xx with an envelope) to ApiError. */
async function call<T>(fn: () => Promise<T>): Promise<T> {
  try {
    return await fn()
  } catch (e) {
    if (e instanceof ApiError) throw e
    if (axios.isAxiosError(e) && e.response) {
      const body = e.response.data as { code?: number; message?: string; data?: unknown } | undefined
      let data = body?.data
      if (e.response.status === 429) {
        const ra = Number(e.response.headers?.['retry-after'])
        if (Number.isFinite(ra) && ra > 0 && !(data && typeof data === 'object' && 'retryAfter' in data)) {
          data = { ...(data as object | undefined), retryAfter: ra }
        }
      }
      throw new ApiError(body?.message || e.message, body?.code ?? e.response.status, data)
    }
    throw e
  }
}

const p = <T>(url: string, data?: unknown) => call(() => post<T>(url, data, quiet))
const g = <T>(url: string, params?: Record<string, string>) => call(() => get<T>(url, { ...quiet, params }))

export const authApi = {
  config: () => call(() => get<AuthConfig>('/auth/config', quiet)),

  login: (data: PasswordLoginRequest) => p<LoginData>('/auth/login', data),
  mfaVerify: (data: MfaVerifyRequest) => p<LoginResult>('/auth/mfa/verify', data),

  forgotPassword: (data: { email: string; captchaToken?: string }) =>
    p<{ ok: boolean }>('/auth/password/forgot', data),
  resetPassword: (data: { token: string; newPassword: string }) =>
    p<{ ok: boolean }>('/auth/password/reset', data),

  passkeyLoginBegin: (data: { usernameOrEmail?: string }) =>
    p<PasskeyBeginResponse>('/auth/passkey/login/begin', data),
  passkeyLoginFinish: (data: { sessionId: string; credential: unknown }) =>
    p<LoginResult>('/auth/passkey/login/finish', data),

  qrCreate: () => p<QrCreateResponse>('/auth/qr/create'),
  qrStatus: (code: string, pollToken: string) => g<QrStatusResponse>('/auth/qr/status', { code, pollToken }),
  qrScan: (code: string) => p<{ device: QrDevice }>('/auth/qr/scan', { code }),
  qrApprove: (code: string) => p<unknown>('/auth/qr/approve', { code }),
  qrDeny: (code: string) => p<unknown>('/auth/qr/deny', { code }),

  // Authenticated management (/users/me/…)
  security: () => g<SecurityOverview>('/users/me/security'),
  securityEvents: () => g<SecurityEvent[]>('/users/me/security/events'),
  totpSetup: (password: string) => p<TotpSetupResponse>('/users/me/2fa/totp/setup', { password }),
  totpEnable: (code: string) => p<RecoveryCodesResponse>('/users/me/2fa/totp/enable', { code }),
  totpDisable: (data: { password: string; code: string }) => p<unknown>('/users/me/2fa/totp/disable', data),
  regenerateRecoveryCodes: (data: { password: string; code: string }) =>
    p<RecoveryCodesResponse>('/users/me/2fa/recovery-codes/regenerate', data),

  passkeyRegisterBegin: (data: { name?: string }) =>
    p<PasskeyBeginResponse>('/users/me/passkeys/register/begin', data),
  passkeyRegisterFinish: (data: { sessionId: string; name: string; credential: unknown }) =>
    p<{ id: string | number }>('/users/me/passkeys/register/finish', data),
  passkeyDelete: (id: string | number, body: { password?: string; code?: string }) =>
    call(() => del<unknown>(`/users/me/passkeys/${encodeURIComponent(String(id))}`, { ...quiet, data: body })),

  /** `redirect`: same-site path the callback returns to (`?oauth_linked=` / `?oauth_error=` are appended). */
  oauthLinkStart: (provider: string, redirect?: string) =>
    p<{ url: string }>(`/users/me/oauth/${encodeURIComponent(provider)}/link/start`, redirect ? { redirect } : {}),
  oauthUnlink: (provider: string) =>
    call(() => del<unknown>(`/users/me/oauth/${encodeURIComponent(provider)}`, quiet)),
}

export function oauthStartUrl(provider: string, redirect: string) {
  return `/api/v1/auth/oauth/${encodeURIComponent(provider)}/start?redirect=${encodeURIComponent(redirect)}`
}
