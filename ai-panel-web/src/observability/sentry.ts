/** Observability bootstrap — Sentry/GlitchTip removed; backend uses SigNoz OTEL. */

export async function initObservability(): Promise<void> {
  // no-op: browser APM deferred until public OTLP is available
}

export function captureApiError(_error: unknown, _context?: Record<string, unknown>) {
  // no-op
}
