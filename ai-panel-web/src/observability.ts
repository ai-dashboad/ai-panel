/**
 * 浏览器端 OpenTelemetry（OTLP/HTTP → SigNoz）。
 *
 * - 主服务 `ai-panel-web`：fetch/XHR + AlwaysOn bootstrap/error
 * - RUM 服务 `ai-panel-web-rum`：仅 documentLoad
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
const RUM_SERVICE_NAME = 'ai-panel-web-rum'
// Off unless the image is built with VITE_OTEL_ENDPOINT. Self-hosted installs must never send browser
// traces to a third party (intranet / air-gapped deployments, privacy); the hosted site sets it at build time.
const DEFAULT_SAMPLE_RATE = 0.1

function resolveTracesUrl(): string {
  const raw = (import.meta.env.VITE_OTEL_ENDPOINT as string | undefined)?.trim() || ''
  if (!raw) return ''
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
  const tracesUrl = resolveTracesUrl()
  if (!tracesUrl) return
  started = true

  try {
    const version = (import.meta.env.VITE_APP_VERSION as string | undefined) || '0.0.0'
    const envName = import.meta.env.MODE
    const exporter = () => new OTLPTraceExporter({ url: tracesUrl })

    const resource = resourceFromAttributes({
      'service.name': SERVICE_NAME,
      'service.version': version,
      'deployment.environment.name': envName,
      'telemetry.signal.layer': 'browser-client',
    })
    const rumResource = resourceFromAttributes({
      'service.name': RUM_SERVICE_NAME,
      'service.version': version,
      'deployment.environment.name': envName,
      'telemetry.signal.layer': 'browser-rum',
    })

    const provider = new WebTracerProvider({
      resource,
      sampler: new ParentBasedSampler({ root: new TraceIdRatioBasedSampler(resolveSampleRate()) }),
      spanProcessors: [new BatchSpanProcessor(exporter())],
    })
    provider.register({ contextManager: new ZoneContextManager() })

    const rumProvider = new WebTracerProvider({
      resource: rumResource,
      sampler: new ParentBasedSampler({ root: new TraceIdRatioBasedSampler(resolveSampleRate()) }),
      spanProcessors: [new BatchSpanProcessor(exporter())],
    })

    const forcedProvider = new WebTracerProvider({
      resource,
      sampler: new AlwaysOnSampler(),
      spanProcessors: [new BatchSpanProcessor(exporter())],
    })
    forcedTracer = forcedProvider.getTracer(SERVICE_NAME)

    const ignoreUrls = [new RegExp(`^${tracesUrl.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`)]
    registerInstrumentations({
      tracerProvider: provider,
      instrumentations: [
        new FetchInstrumentation({ ignoreUrls }),
        new XMLHttpRequestInstrumentation({ ignoreUrls }),
      ],
    })
    registerInstrumentations({
      tracerProvider: rumProvider,
      instrumentations: [new DocumentLoadInstrumentation()],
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
