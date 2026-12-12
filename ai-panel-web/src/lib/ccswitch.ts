/**
 * CC Switch (farion1231/cc-switch) provider-import deep link.
 *
 * Format verified against the official site-integration guide
 * (docs/guides/deeplink-site-integration-guide-en.md, "applies to v4.0.10 and later"):
 *
 *   ccswitch://v1/import?resource=provider&app=<claude|codex|gemini|…>&name=…&endpoint=…&apiKey=…
 *                       [&apiFormat=anthropic|openai_chat|openai_responses|gemini_native]
 *                       [&model=…&haikuModel=…&sonnetModel=…&opusModel=…][&homepage=…][&notes=…]
 *
 * - `v1` and `/import` are fixed; parameter names are camelCase and case-sensitive.
 * - Values are URL-encoded (URLSearchParams does it; `+` in base64 would need %2B — we use no base64 params).
 * - Claude Code: endpoint WITHOUT /v1 for the anthropic format. Codex: endpoint with /v1.
 * - Gemini CLI: only `gemini_native` is allowed and `endpoint` becomes GOOGLE_GEMINI_BASE_URL.
 *
 * The link embeds the API key. It is handed to the local OS protocol handler only; it is never
 * fetched over the network by this app.
 */
import type { ConnectCtx } from './connect'

export type CcSwitchApp = 'claude' | 'codex' | 'gemini'

export interface CcSwitchParams {
  app: CcSwitchApp
  name: string
  endpoint: string
  apiKey: string
  apiFormat?: 'anthropic' | 'openai_chat' | 'openai_responses' | 'gemini_native'
  model?: string
  haikuModel?: string
  sonnetModel?: string
  opusModel?: string
  homepage?: string
  notes?: string
}

export function buildCcSwitchUrl(p: CcSwitchParams): string {
  const qs = new URLSearchParams()
  qs.set('resource', 'provider')
  qs.set('app', p.app)
  qs.set('name', p.name)
  qs.set('endpoint', p.endpoint)
  qs.set('apiKey', p.apiKey)
  const optional: Array<[string, string | undefined]> = [
    ['apiFormat', p.apiFormat],
    ['model', p.model],
    ['haikuModel', p.haikuModel],
    ['sonnetModel', p.sonnetModel],
    ['opusModel', p.opusModel],
    ['homepage', p.homepage],
    ['notes', p.notes],
  ]
  for (const [k, v] of optional) if (v) qs.set(k, v)
  // URLSearchParams encodes spaces as '+', which CC Switch also accepts, but %20 is unambiguous.
  return `ccswitch://v1/import?${qs.toString().replace(/\+/g, '%20')}`
}

export function ccSwitchForApp(app: CcSwitchApp, ctx: ConnectCtx, providerName: string): string {
  const { models } = ctx
  switch (app) {
    case 'claude':
      return buildCcSwitchUrl({
        app,
        name: providerName,
        endpoint: ctx.anthropicBase,
        apiKey: ctx.apiKey,
        apiFormat: 'anthropic',
        model: models.claude || undefined,
        opusModel: models.tiers.opus || undefined,
        sonnetModel: models.tiers.sonnet || models.claude || undefined,
        haikuModel: models.tiers.haiku || undefined,
        homepage: ctx.baseUrl,
      })
    case 'codex':
      return buildCcSwitchUrl({
        app,
        name: providerName,
        endpoint: ctx.openaiBase,
        apiKey: ctx.apiKey,
        apiFormat: 'openai_responses',
        model: models.openai || undefined,
        homepage: ctx.baseUrl,
      })
    case 'gemini':
      return buildCcSwitchUrl({
        app,
        name: providerName,
        endpoint: ctx.baseUrl,
        apiKey: ctx.apiKey,
        apiFormat: 'gemini_native',
        model: models.gemini || undefined,
        homepage: ctx.baseUrl,
      })
  }
}
