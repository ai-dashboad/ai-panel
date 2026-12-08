/**
 * 浏览器端 OpenTelemetry（OTLP/HTTP → SigNoz，经 https://otel.dtok.io）。
 *
 * - 失败静默：监控自己挂了不能挡页面，也不能让构建失败。
 * - 采样率 ~0.1（ParentBased + TraceIdRatio）。
 * - `app.bootstrap` / `client.error` 走 AlwaysOn 专用 provider，保证进 SigNoz。
 *
 * 环境变量：
 *   VITE_OTEL_ENABLED=false   关闭
 *   VITE_OTEL_ENDPOINT        覆盖基址，默认 https://otel.dtok.io（自动补 /v1/traces）
 *   VITE_OTEL_SAMPLE_RATE     覆盖采样率，默认 0.1
 */
import { SpanStatusCode, trace, type Tracer } from '@opentelemetry/api'
import { ZoneContextManager } from '@opentelemetry/context-zone'
import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-http'
import { registerInstrumentations } from '@opentelemetry/instrumentation'
import { DocumentLoadInstrumentation } from '@opentelemetry/instrumentation-document-load'
import { FetchInstrumentation } from '@opentelemetry/instrumentation-fetch'
import { XMLHttpRequestInstrumentation } from '@opentelemetry/instrumentation-xml-http-request'
import { resourceFromAttributes } from '@opentelemetry/resources'
import {
  AlwaysOnSampler,
  BatchSpanProcessor,
  ParentBasedSampler,
  TraceIdRatioBasedSampler,
} from '@opentelemetry/sdk-trace-base'
import { WebTracerProvider } from '@opentelemetry/sdk-trace-web'

const SERVICE_NAME = 'ai-panel-web'
const DEFAULT_ENDPOINT = 'https://otel.dtok.io'
const DEFAULT_SAMPLE_RATE = 0.1

function resolveTracesUrl(): string {
  const raw = (import.meta.env.VITE_OTEL_ENDPOINT as string | undefined)?.trim() || DEFAULT_ENDPOINT
  const base = raw.replace(/\/+$/, '')
  return base.endsWith('/v1/traces') ? base : `${base}/v1/traces`
}

function resolveSampleRate(): number {
  const n = Number(import.meta.env.VITE_OTEL_SAMPLE_RATE)
  return Number.isFinite(n) && n >= 0 && n <= 1 ? n : DEFAULT_SAMPLE_RATE
}

let started = false
let forcedTracer: Tracer | null = null

export function initObservability(): void {
  if (started || typeof window === 'undefined') return
  if (String(import.meta.env.VITE_OTEL_ENABLED).toLowerCase() === 'false') return
  started = true

  try {
    const tracesUrl = resolveTracesUrl()
    const resource = resourceFromAttributes({
      'service.name': SERVICE_NAME,
      'service.version': (import.meta.env.VITE_APP_VERSION as string | undefined) || '0.0.0',
      'deployment.environment.name': import.meta.env.MODE,
    })
    const provider = new WebTracerProvider({
      resource,
      sampler: new ParentBasedSampler({ root: new TraceIdRatioBasedSampler(resolveSampleRate()) }),
      spanProcessors: [new BatchSpanProcessor(new OTLPTraceExporter({ url: tracesUrl }))],
    })
    provider.register({ contextManager: new ZoneContextManager() })

    const forcedProvider = new WebTracerProvider({
      resource,
      sampler: new AlwaysOnSampler(),
      spanProcessors: [new BatchSpanProcessor(new OTLPTraceExporter({ url: tracesUrl }))],
    })
    forcedTracer = forcedProvider.getTracer(SERVICE_NAME)

    const ignoreUrls = [new RegExp(`^${tracesUrl.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`)]
    registerInstrumentations({
      tracerProvider: trace.getTracerProvider(),
      instrumentations: [
        new DocumentLoadInstrumentation(),
        new FetchInstrumentation({ ignoreUrls }),
        new XMLHttpRequestInstrumentation({ ignoreUrls }),
      ],
    })

    try {
      const boot = forcedTracer.startSpan('app.bootstrap')
      boot.setAttribute('client.source', 'init')
      boot.end()
    } catch {
      /* no-op */
    }

    window.addEventListener('error', (ev) => {
      captureApiError(ev.error || ev.message, { source: 'window.error', filename: ev.filename })
    })
    window.addEventListener('unhandledrejection', (ev) => {
      captureApiError(ev.reason, { source: 'unhandledrejection' })
    })
  } catch (err) {
    if (import.meta.env.DEV) console.warn('[otel] init failed', err)
  }
}

/** Record an API error as a short exception span, or no-op if OTEL is off / fails. */
export function captureApiError(error: unknown, context?: Record<string, unknown>): void {
  try {
    const tracer = forcedTracer ?? trace.getTracer(SERVICE_NAME)
    const span = tracer.startSpan('client.error')
    const err = error instanceof Error ? error : new Error(String(error))
    span.recordException(err)
    span.setStatus({ code: SpanStatusCode.ERROR, message: err.message })
    if (context) {
      for (const [key, value] of Object.entries(context)) {
        if (value === undefined) continue
        span.setAttribute(
          `client.${key}`,
          typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean'
            ? value
            : JSON.stringify(value),
        )
      }
    }
    span.end()
  } catch {
    // no-op
  }
}

initObservability()
