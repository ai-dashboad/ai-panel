import { ApiError } from '@/api/request'

export interface AuthErrorInfo {
  code: number
  message: string
  retryAfter?: number
  captchaRequired: boolean
  demoReadOnly: boolean
}

/** Decide by `code` + `data`, never by message text (docs/AUTH_API.md). */
export function describeError(e: unknown): AuthErrorInfo {
  if (e instanceof ApiError) {
    const data = (e.data ?? {}) as { retryAfter?: unknown; captchaRequired?: unknown }
    const ra = Number(data.retryAfter)
    return {
      code: e.code,
      message: e.message,
      retryAfter: Number.isFinite(ra) && ra > 0 ? Math.ceil(ra) : undefined,
      captchaRequired: e.code === 4301 || data.captchaRequired === true,
      demoReadOnly: e.code === 403 && e.message.startsWith('Demo is read-only'),
    }
  }
  return {
    code: 0,
    message: e instanceof Error ? e.message : '',
    captchaRequired: false,
    demoReadOnly: false,
  }
}
