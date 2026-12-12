/** Cloudflare Turnstile loader. Only the public siteKey (from /auth/config) is ever used. */

export interface TurnstileApi {
  render: (
    el: HTMLElement | string,
    opts: {
      sitekey: string
      callback?: (token: string) => void
      'expired-callback'?: () => void
      'error-callback'?: () => void
      theme?: 'auto' | 'light' | 'dark'
      appearance?: string
    },
  ) => string
  reset: (widgetId?: string) => void
  remove: (widgetId?: string) => void
}

declare global {
  interface Window {
    turnstile?: TurnstileApi
  }
}

export const TURNSTILE_SRC = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'

let loading: Promise<TurnstileApi> | null = null

export function loadTurnstile(): Promise<TurnstileApi> {
  if (window.turnstile) return Promise.resolve(window.turnstile)
  if (loading) return loading
  loading = new Promise<TurnstileApi>((resolve, reject) => {
    const fail = () => {
      loading = null
      document.getElementById('turnstile-script')?.remove()
      reject(new Error('turnstile script failed to load'))
    }
    const s = document.createElement('script')
    s.id = 'turnstile-script'
    s.src = TURNSTILE_SRC
    s.async = true
    s.defer = true
    s.onload = () => (window.turnstile ? resolve(window.turnstile) : fail())
    s.onerror = fail
    document.head.appendChild(s)
  })
  return loading
}
