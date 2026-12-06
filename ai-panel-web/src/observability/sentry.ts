import * as Sentry from '@sentry/react'

type ObservabilityConfig = {
  sentryEnabled?: boolean
  sentryDsn?: string
  sentryTunnel?: string
  environment?: string
  release?: string
}

let initialized = false

export async function initObservability(): Promise<void> {
  if (initialized || typeof window === 'undefined') return
  initialized = true

  let cfg: ObservabilityConfig = {}
  try {
    const res = await fetch('/api/v1/public/observability', { credentials: 'same-origin' })
    if (res.ok) {
      const body = await res.json()
      cfg = (body?.data || body || {}) as ObservabilityConfig
    }
  } catch {
    // offline / API down — skip
  }

  const dsn = cfg.sentryDsn || (import.meta.env.VITE_SENTRY_DSN as string | undefined)
  if (!dsn || cfg.sentryEnabled === false) return

  const release =
    cfg.release ||
    (import.meta.env.VITE_SENTRY_RELEASE as string | undefined) ||
    (import.meta.env.VITE_APP_VERSION as string | undefined)
  Sentry.init({
    dsn,
    tunnel: cfg.sentryTunnel || '/api/v1/public/sentry-tunnel',
    environment: cfg.environment || import.meta.env.MODE || 'production',
    release: release || undefined,
    integrations: [Sentry.browserTracingIntegration()],
    tracesSampleRate: 1,
    // GlitchTip expects classic transaction envelopes (SDK 11 defaults to span streaming)
    traceLifecycle: 'static',
    // GlitchTip Logs — not always present on BrowserOptions typings
    enableLogs: true,
  } as Parameters<typeof Sentry.init>[0] & { enableLogs?: boolean; traceLifecycle?: string })
  Sentry.setTag('component', 'web')
  // GlitchTip Logs — one real boot log so Logs page has data
  try {
    Sentry.logger.info('ai-panel web observability ready', { component: 'web' })
  } catch {
    /* logger optional on older SDK builds */
  }
}

export function captureApiError(error: unknown, context?: Record<string, unknown>) {
  if (!initialized) return
  Sentry.withScope((scope) => {
    scope.setTag('source', 'api')
    if (context) {
      Object.entries(context).forEach(([k, v]) => scope.setExtra(k, v))
    }
    if (error instanceof Error) {
      Sentry.captureException(error)
    } else {
      Sentry.captureMessage(String(error), 'error')
    }
  })
}
