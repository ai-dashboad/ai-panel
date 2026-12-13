import { expect, test } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

/** Static checks: en / zh-CN / ja stay in sync, nothing is left untranslated, every literal key exists. */

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '..')
const localesDir = path.join(root, 'public/locales')
const LANGS = ['en', 'zh-CN', 'ja'] as const
const NAMESPACES = ['auth', 'security', 'nav', 'support'] as const

type Json = { [k: string]: string | Json }
const load = (lng: string, ns: string): Json => JSON.parse(fs.readFileSync(path.join(localesDir, lng, `${ns}.json`), 'utf8'))

function flatten(o: Json, prefix = ''): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [k, v] of Object.entries(o)) {
    if (typeof v === 'string') out[prefix + k] = v
    else Object.assign(out, flatten(v, `${prefix}${k}.`))
  }
  return out
}

/** Values that are legitimately identical across languages (brand names, protocol terms, examples). */
const SAME_OK = new Set(['brand', 'emailPh', 'security.method_totp'])
const SAME_OK_VALUES = /^(AI Gateway|you@example\.com|000000|Telegram|Webhook|Webhook URL)$/

test.describe('auth/security locale files', () => {
  for (const ns of NAMESPACES) {
    test(`${ns}: identical key sets in en, zh-CN, ja`, () => {
      const en = Object.keys(flatten(load('en', ns))).sort()
      for (const lng of ['zh-CN', 'ja']) {
        expect(Object.keys(flatten(load(lng, ns))).sort(), `${lng}/${ns}`).toEqual(en)
      }
    })

    test(`${ns}: zh-CN and ja are really translated (no English placeholders, same {{vars}})`, () => {
      const en = flatten(load('en', ns))
      for (const lng of ['zh-CN', 'ja']) {
        const tr = flatten(load(lng, ns))
        for (const [k, v] of Object.entries(tr)) {
          expect(v.trim(), `${lng}/${ns}.${k} is empty`).not.toBe('')
          if (ns === 'nav' && k !== 'security') continue // pre-existing keys, not part of this change
          if (v === en[k] && !SAME_OK.has(k) && !SAME_OK.has(`${ns}.${k}`) && !SAME_OK_VALUES.test(v)) {
            throw new Error(`${lng}/${ns}.${k} is identical to English: "${v}"`)
          }
          const vars = (s: string) => (s.match(/\{\{\w+\}\}/g) || []).sort().join(',')
          expect(vars(v), `${lng}/${ns}.${k} interpolation vars`).toBe(vars(en[k]))
        }
      }
    })
  }

  test('every literal t("auth.*" | "security.*" | "nav.security") used in src exists in all languages', () => {
    const files: string[] = []
    const walk = (d: string) => {
      for (const e of fs.readdirSync(d, { withFileTypes: true })) {
        const p = path.join(d, e.name)
        if (e.isDirectory()) walk(p)
        else if (/\.(ts|tsx)$/.test(e.name)) files.push(p)
      }
    }
    walk(path.join(root, 'src'))
    const keys = new Set<string>()
    for (const f of files) {
      const src = fs.readFileSync(f, 'utf8')
      for (const m of src.matchAll(/\bt\(\s*['"`]((?:auth|security|nav)\.[A-Za-z0-9_.]+)['"`]/g)) keys.add(m[1])
    }
    // keys built dynamically
    for (const c of ['oauth_denied', 'oauth_failed', 'oauth_email_unverified', 'oauth_email_exists', 'oauth_disabled', 'oauth_already_linked', 'unknown']) {
      keys.add(`auth.oauthError.${c}`)
      keys.add(`security.oauthLinkError.${c}`)
    }
    for (const m of ['password', 'passkey', 'qr', 'mfa', 'totp', 'recovery', 'oauth']) keys.add(`security.method_${m}`)
    expect(keys.size).toBeGreaterThan(80)

    const missing: string[] = []
    for (const lng of LANGS) {
      const cache: Record<string, Record<string, string>> = {}
      for (const key of keys) {
        const [ns, ...rest] = key.split('.')
        cache[ns] ??= flatten(load(lng, ns))
        if (!(rest.join('.') in cache[ns])) missing.push(`${lng}: ${key}`)
      }
    }
    expect(missing).toEqual([])
  })

  test('every literal t("support.*") used in src exists in all languages', () => {
    const files: string[] = []
    const walk = (d: string) => {
      for (const e of fs.readdirSync(d, { withFileTypes: true })) {
        const p = path.join(d, e.name)
        if (e.isDirectory()) walk(p)
        else if (/\.(ts|tsx)$/.test(e.name)) files.push(p)
      }
    }
    walk(path.join(root, 'src'))
    const keys = new Set<string>()
    for (const f of files) {
      const src = fs.readFileSync(f, 'utf8')
      for (const m of src.matchAll(/\bt\(\s*['"`]support\.([A-Za-z0-9_.]+)['"`]/g)) keys.add(m[1])
    }
    // keys built from a dynamic part
    for (const c of ['telegram', 'email']) keys.add(`admin.channels.${c}`)
    for (const c of ['telegram', 'email', 'webhook']) keys.add(`channel.${c}`)
    for (const c of ['sent', 'failed', 'skipped']) keys.add(`status.${c}`)
    for (const c of ['topup_success', 'balance_low', 'test']) keys.add(`event.${c}`)
    for (const c of ['topup_success', 'balance_low']) keys.add(`me.events.${c}`).add(`me.events.${c}_desc`)
    expect(keys.size).toBeGreaterThan(40)
    const missing: string[] = []
    for (const lng of LANGS) {
      const flat = flatten(load(lng, 'support'))
      for (const k of keys) if (!(k in flat)) missing.push(`${lng}: support.${k}`)
    }
    expect(missing).toEqual([])
  })

  test('security is registered as an i18n namespace', () => {
    const cfg = fs.readFileSync(path.join(root, 'src/i18n/config.ts'), 'utf8')
    expect(cfg).toContain("'security'")
    expect(cfg).toContain("'support'")
  })
})
