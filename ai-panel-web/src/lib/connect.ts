/**
 * Client-side config generators for the Connect page.
 *
 * Security: everything here is a pure function of (public URLs, model ids, API key).
 * The key is NEVER sent anywhere by this module. Do not add network calls here.
 */

export type ShellOs = 'unix' | 'windows'

export interface ConnectModels {
  claude: string
  openai: string
  gemini: string
  other: string
  /** ANTHROPIC_DEFAULT_{OPUS,SONNET,HAIKU}_MODEL suggestions (may be empty). */
  tiers: { opus: string; sonnet: string; haiku: string }
}

export interface ConnectCtx {
  /** Site origin without trailing slash, e.g. https://ai.example.com */
  baseUrl: string
  /** <base>/v1 — OpenAI-compatible root */
  openaiBase: string
  /** <base> — Claude Code appends /v1/messages itself */
  anthropicBase: string
  apiKey: string
  models: ConnectModels
}

/** Env var that holds the key for tools that read it from the environment (Codex, OpenCode). */
export const KEY_ENV = 'AI_PANEL_API_KEY'

/** MCP server row shape used by Connect export (matches GET /mcp). */
export interface ConnectMcpServer {
  name: string
  transport?: string
  command?: string
  args?: unknown
  url?: string
  env?: unknown
}

/** Claude Desktop / Cursor-style mcp.json from enabled panel MCP servers. */
export function mcpServersJson(servers: ConnectMcpServer[]): string {
  const mcpServers: Record<string, Record<string, unknown>> = {}
  for (const s of servers) {
    const name = (s.name || '').trim()
    if (!name) continue
    const transport = (s.transport || 'stdio').toLowerCase()
    const entry: Record<string, unknown> = {}
    if (transport === 'sse' || transport === 'http') {
      if (s.url) entry.url = s.url
      entry.type = transport === 'http' ? 'http' : 'sse'
    } else {
      if (s.command) entry.command = s.command
      if (Array.isArray(s.args)) entry.args = s.args
      else if (typeof s.args === 'string' && s.args.trim()) {
        try {
          entry.args = JSON.parse(s.args)
        } catch {
          entry.args = s.args.split(/\s+/).filter(Boolean)
        }
      }
    }
    if (s.env && typeof s.env === 'object' && !Array.isArray(s.env)) entry.env = s.env
    else if (typeof s.env === 'string' && s.env.trim()) {
      try {
        entry.env = JSON.parse(s.env)
      } catch {
        /* ignore */
      }
    }
    mcpServers[name] = entry
  }
  return JSON.stringify({ mcpServers }, null, 2)
}

// ---------- shell helpers ----------

const q = (v: string) => `"${v.replace(/(["\\$`])/g, '\\$1')}"`
const psq = (v: string) => `"${v.replace(/(["`$])/g, '`$1')}"`

export function envExports(os: ShellOs, vars: Record<string, string>): string {
  const entries = Object.entries(vars).filter(([, v]) => v !== '')
  if (os === 'windows') return entries.map(([k, v]) => `$env:${k} = ${psq(v)}`).join('\n')
  return entries.map(([k, v]) => `export ${k}=${q(v)}`).join('\n')
}

/** Persist for future terminals. macOS/Linux: append to a profile; Windows: user-scope env. */
export function envPersist(os: ShellOs, vars: Record<string, string>): string {
  const entries = Object.entries(vars).filter(([, v]) => v !== '')
  if (os === 'windows') {
    return entries
      .map(([k, v]) => `[Environment]::SetEnvironmentVariable("${k}", ${psq(v)}, "User")`)
      .join('\n')
  }
  return ['# ~/.zshrc (macOS) or ~/.bashrc (Linux)', ...entries.map(([k, v]) => `export ${k}=${q(v)}`)].join('\n')
}

// ---------- Claude Code ----------

export function claudeVars(ctx: ConnectCtx, withModels: boolean): Record<string, string> {
  const vars: Record<string, string> = {
    ANTHROPIC_BASE_URL: ctx.anthropicBase,
    ANTHROPIC_AUTH_TOKEN: ctx.apiKey,
  }
  if (withModels) {
    const { claude, tiers } = ctx.models
    vars.ANTHROPIC_MODEL = claude
    vars.ANTHROPIC_DEFAULT_OPUS_MODEL = tiers.opus
    vars.ANTHROPIC_DEFAULT_SONNET_MODEL = tiers.sonnet || claude
    vars.ANTHROPIC_DEFAULT_HAIKU_MODEL = tiers.haiku
  }
  return vars
}

export function claudeSettingsJson(ctx: ConnectCtx, withModels: boolean): string {
  const env = Object.fromEntries(Object.entries(claudeVars(ctx, withModels)).filter(([, v]) => v !== ''))
  return JSON.stringify({ env }, null, 2)
}

// ---------- Codex CLI ----------

export const CODEX_PROVIDER_ID = 'aipanel'

export function codexToml(ctx: ConnectCtx): string {
  const lines = [
    `model = ${JSON.stringify(ctx.models.openai)}`,
    `model_provider = ${JSON.stringify(CODEX_PROVIDER_ID)}`,
    '',
    `[model_providers.${CODEX_PROVIDER_ID}]`,
    'name = "AI Panel"',
    `base_url = ${JSON.stringify(ctx.openaiBase)}`,
    'wire_api = "responses"',
    `env_key = ${JSON.stringify(KEY_ENV)}`,
  ]
  return lines.join('\n') + '\n'
}

// ---------- Gemini CLI ----------

export function geminiVars(ctx: ConnectCtx): Record<string, string> {
  return {
    GOOGLE_GEMINI_BASE_URL: ctx.baseUrl,
    GEMINI_API_KEY: ctx.apiKey,
    GEMINI_MODEL: ctx.models.gemini,
  }
}

// ---------- OpenCode ----------

/** Current opencode.ai/docs schema (`providers.<id>.package/settings/env/models`). */
export function opencodeJson(ctx: ConnectCtx): string {
  const ids = [ctx.models.claude, ctx.models.openai, ctx.models.gemini, ctx.models.other].filter(
    (v, i, a) => v && a.indexOf(v) === i,
  )
  const models = Object.fromEntries(ids.map((id) => [id, {}]))
  const cfg = {
    $schema: 'https://opencode.ai/config.json',
    providers: {
      aipanel: {
        name: 'AI Panel',
        env: [KEY_ENV],
        package: '@opencode/ai/providers/openai-compatible',
        settings: { baseURL: ctx.openaiBase },
        models,
      },
    },
    ...(ids[0] ? { model: `aipanel/${ctx.models.openai || ids[0]}` } : {}),
  }
  return JSON.stringify(cfg, null, 2)
}

/** Older opencode releases used `provider` + `npm` + `options`. Kept as a fallback tab. */
export function opencodeLegacyJson(ctx: ConnectCtx): string {
  const ids = [ctx.models.claude, ctx.models.openai, ctx.models.gemini, ctx.models.other].filter(
    (v, i, a) => v && a.indexOf(v) === i,
  )
  const models = Object.fromEntries(ids.map((id) => [id, { name: id }]))
  return JSON.stringify(
    {
      $schema: 'https://opencode.ai/config.json',
      provider: {
        aipanel: {
          npm: '@ai-sdk/openai-compatible',
          name: 'AI Panel',
          options: { baseURL: ctx.openaiBase, apiKey: `{env:${KEY_ENV}}` },
          models,
        },
      },
    },
    null,
    2,
  )
}

// ---------- GUI clients ----------

export interface FieldRow {
  /** i18n key suffix under connect:fields.* */
  labelKey: 'baseUrl' | 'apiKey' | 'model' | 'provider'
  value: string
  secret?: boolean
}

export function guiFields(ctx: ConnectCtx): FieldRow[] {
  return [
    { labelKey: 'baseUrl', value: ctx.openaiBase },
    { labelKey: 'apiKey', value: ctx.apiKey, secret: true },
    { labelKey: 'model', value: ctx.models.openai || ctx.models.claude || ctx.models.other },
  ]
}

// ---------- SDK / curl ----------

export function curlOpenAI(ctx: ConnectCtx, os: ShellOs): string {
  const model = ctx.models.openai || ctx.models.other || ctx.models.claude
  if (os === 'windows') {
    return [
      `$body = @{ model = "${model}"; max_tokens = 16; messages = @(@{ role = "user"; content = "ping" }) } | ConvertTo-Json -Depth 5`,
      `Invoke-RestMethod -Method Post -Uri "${ctx.openaiBase}/chat/completions" \``,
      `  -Headers @{ Authorization = "Bearer ${ctx.apiKey}" } \``,
      `  -ContentType "application/json" -Body $body`,
    ].join('\n')
  }
  return [
    `curl ${q(ctx.openaiBase + '/chat/completions')} \\`,
    `  -H "Authorization: Bearer ${ctx.apiKey}" \\`,
    '  -H "Content-Type: application/json" \\',
    `  -d '${JSON.stringify({ model, max_tokens: 16, messages: [{ role: 'user', content: 'ping' }] })}'`,
  ].join('\n')
}

/** Use `Authorization: Bearer` (accepted by every panel build) rather than x-api-key (newer builds only). */
export function curlAnthropic(ctx: ConnectCtx, os: ShellOs): string {
  const model = ctx.models.claude || ctx.models.other
  const body = { model, max_tokens: 16, messages: [{ role: 'user', content: 'ping' }] }
  if (os === 'windows') {
    return [
      `$body = '${JSON.stringify(body)}'`,
      `Invoke-RestMethod -Method Post -Uri "${ctx.anthropicBase}/v1/messages" \``,
      `  -Headers @{ Authorization = "Bearer ${ctx.apiKey}"; "anthropic-version" = "2023-06-01" } \``,
      `  -ContentType "application/json" -Body $body`,
    ].join('\n')
  }
  return [
    `curl ${q(ctx.anthropicBase + '/v1/messages')} \\`,
    `  -H "Authorization: Bearer ${ctx.apiKey}" \\`,
    '  -H "anthropic-version: 2023-06-01" \\',
    '  -H "Content-Type: application/json" \\',
    `  -d '${JSON.stringify(body)}'`,
  ].join('\n')
}

export function pythonOpenAI(ctx: ConnectCtx): string {
  const model = ctx.models.openai || ctx.models.other || ctx.models.claude
  return [
    'from openai import OpenAI',
    '',
    'client = OpenAI(',
    `    base_url=${JSON.stringify(ctx.openaiBase)},`,
    `    api_key=${JSON.stringify(ctx.apiKey)},`,
    ')',
    'resp = client.chat.completions.create(',
    `    model=${JSON.stringify(model)},`,
    '    messages=[{"role": "user", "content": "ping"}],',
    ')',
    'print(resp.choices[0].message.content)',
  ].join('\n')
}

export function pythonAnthropic(ctx: ConnectCtx): string {
  const model = ctx.models.claude || ctx.models.other
  return [
    'import anthropic',
    '',
    '# auth_token => "Authorization: Bearer ..." (accepted by every AI Panel build), not x-api-key',
    'client = anthropic.Anthropic(',
    `    base_url=${JSON.stringify(ctx.anthropicBase)},`,
    `    auth_token=${JSON.stringify(ctx.apiKey)},`,
    ')',
    'msg = client.messages.create(',
    `    model=${JSON.stringify(model)},`,
    '    max_tokens=64,',
    '    messages=[{"role": "user", "content": "ping"}],',
    ')',
    'print(msg.content[0].text)',
  ].join('\n')
}

export function nodeOpenAI(ctx: ConnectCtx): string {
  const model = ctx.models.openai || ctx.models.other || ctx.models.claude
  return [
    "import OpenAI from 'openai'",
    '',
    'const client = new OpenAI({',
    `  baseURL: ${JSON.stringify(ctx.openaiBase)},`,
    `  apiKey: ${JSON.stringify(ctx.apiKey)},`,
    '})',
    'const resp = await client.chat.completions.create({',
    `  model: ${JSON.stringify(model)},`,
    "  messages: [{ role: 'user', content: 'ping' }],",
    '})',
    'console.log(resp.choices[0].message.content)',
  ].join('\n')
}

export function nodeAnthropic(ctx: ConnectCtx): string {
  const model = ctx.models.claude || ctx.models.other
  return [
    "import Anthropic from '@anthropic-ai/sdk'",
    '',
    '// authToken => "Authorization: Bearer ..." (accepted by every AI Panel build), not x-api-key',
    'const client = new Anthropic({',
    `  baseURL: ${JSON.stringify(ctx.anthropicBase)},`,
    `  authToken: ${JSON.stringify(ctx.apiKey)},`,
    '})',
    'const msg = await client.messages.create({',
    `  model: ${JSON.stringify(model)},`,
    '  max_tokens: 64,',
    "  messages: [{ role: 'user', content: 'ping' }],",
    '})',
    'console.log(msg.content)',
  ].join('\n')
}

// ---------- misc ----------

export const DEMO_PLACEHOLDER_KEY = 'sk-demo-placeholder-not-a-real-key'

export function maskKey(key: string): string {
  if (key.length <= 12) return '•'.repeat(key.length)
  return `${key.slice(0, 6)}…${key.slice(-4)}`
}

/** Mask every occurrence of the key inside a text block (preview only; copy uses the raw text). */
export function maskInText(text: string, key: string): string {
  return key ? text.split(key).join(maskKey(key)) : text
}

/**
 * A pasted key must look like a panel key: `sk-` + URL/shell-safe chars. The strict charset also
 * guarantees the key can be embedded in generated shell / JSON / TOML without escaping surprises.
 */
export function looksLikePanelKey(v: string): boolean {
  return /^sk-[A-Za-z0-9_.-]{8,}$/.test(v.trim())
}

// ---------- test connection (browser → user's own gateway, explicit click only) ----------

export type TestProtocol = 'openai' | 'anthropic'

export type TestResult =
  | { ok: true; status: number; latencyMs: number; reply: string; model: string }
  | {
      ok: false
      kind: 'network' | 'http' | 'business' | 'timeout' | 'parse'
      status?: number
      latencyMs: number
      detail: string
    }

/**
 * Tiny non-stream request using the key, sent straight to the gateway the user will
 * configure. This is the ONLY place the key leaves the browser, and only on explicit click.
 * Uses `Authorization: Bearer` + `Content-Type` only, so it needs no non-simple CORS headers
 * beyond what the gateway already allows.
 */
export async function runConnectionTest(
  ctx: ConnectCtx,
  protocol: TestProtocol,
  model: string,
  fetchImpl: typeof fetch = fetch,
  timeoutMs = 30_000,
): Promise<TestResult> {
  const url = protocol === 'openai' ? `${ctx.openaiBase}/chat/completions` : `${ctx.anthropicBase}/v1/messages`
  const body = JSON.stringify({
    model,
    max_tokens: 8,
    stream: false,
    messages: [{ role: 'user', content: 'ping' }],
  })
  const ctrl = new AbortController()
  const timer = setTimeout(() => ctrl.abort(), timeoutMs)
  const started = performance.now()
  const lap = () => Math.round(performance.now() - started)
  try {
    const res = await fetchImpl(url, {
      method: 'POST',
      headers: { Authorization: `Bearer ${ctx.apiKey}`, 'Content-Type': 'application/json' },
      body,
      signal: ctrl.signal,
      credentials: 'omit',
      cache: 'no-store',
      referrerPolicy: 'no-referrer',
    })
    const text = await res.text()
    const latencyMs = lap()
    let json: Record<string, unknown> | null = null
    try {
      json = JSON.parse(text) as Record<string, unknown>
    } catch {
      /* not JSON */
    }
    if (!res.ok) {
      const errObj = json?.error as { message?: unknown } | undefined
      const msg =
        (typeof errObj?.message === 'string' && errObj.message) ||
        (json && typeof json.message === 'string' && json.message) ||
        text.slice(0, 300)
      return { ok: false, kind: 'http', status: res.status, latencyMs, detail: msg }
    }
    if (!json) {
      return { ok: false, kind: 'parse', status: res.status, latencyMs, detail: text.slice(0, 300) }
    }
    // The gateway answers business errors (quota, unknown model …) as HTTP 200 + {code, message}.
    if (typeof json.code === 'number' && json.code !== 200 && json.code !== 0) {
      return {
        ok: false,
        kind: 'business',
        status: res.status,
        latencyMs,
        detail: `${json.code}: ${String(json.message ?? '')}`,
      }
    }
    return { ok: true, status: res.status, latencyMs, reply: extractReply(json), model }
  } catch (e) {
    const latencyMs = lap()
    if (e instanceof DOMException && e.name === 'AbortError') {
      return { ok: false, kind: 'timeout', latencyMs, detail: `${timeoutMs}ms` }
    }
    return { ok: false, kind: 'network', latencyMs, detail: e instanceof Error ? e.message : String(e) }
  } finally {
    clearTimeout(timer)
  }
}

function extractReply(json: Record<string, unknown>): string {
  const choices = json.choices as Array<{ message?: { content?: unknown } }> | undefined
  const openai = choices?.[0]?.message?.content
  if (typeof openai === 'string') return openai.slice(0, 120)
  const content = json.content as Array<{ text?: unknown }> | undefined
  const anth = content?.[0]?.text
  if (typeof anth === 'string') return anth.slice(0, 120)
  return ''
}
