#!/usr/bin/env node
/**
 * Screenshots of the real console (demo seed) → public/shots/{en,zh}/NN-name.jpg (1440x900 @1.5x, jpeg).
 *   BASE=http://127.0.0.1:18080 node scripts/shoot.mjs
 * Start a demo instance first:  AI_PANEL_MODE=demo ... gateway  (see PRODUCTION.md)
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { createRequire } from 'node:module'

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '..')
const require = createRequire(path.join(root, '../ai-panel-web/package.json'))
const { chromium } = require('@playwright/test')

const BASE = process.env.BASE || 'http://127.0.0.1:18080'
const PAGES = [
  ['01-dashboard', '/dashboard'],
  ['02-models', '/models'],
  ['03-providers', '/providers'],
  ['04-keys', '/api-keys'],
  ['05-users', '/admin/users'],
  ['06-pool', '/admin/pool'],
  ['07-usage', '/usage'],
  ['08-recharge', '/recharge'],
  ['09-skus', '/delivery/skus'],
  ['10-orders', '/delivery/orders'],
  ['11-connect', '/connect'],
  ['12-pricing', '/pricing'],
]

const login = await (
  await fetch(`${BASE}/api/v1/auth/login`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ usernameOrEmail: 'demo', password: 'demo123' }),
  })
).json()
const token = login.data.token
const userInfo = login.data.user

// The page derives the endpoint URL from its own host; show a neutral hostname instead of 127.0.0.1:port.
const SHOW = process.env.SHOW_HOST || 'ai.example.com'
const target = new URL(BASE)
const browser = await chromium.launch({
  args: [`--host-resolver-rules=MAP ${SHOW} ${target.hostname}:${target.port || 80}`],
})
for (const [lng, code] of [['en', 'en'], ['zh', 'zh-CN']]) {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1.5, locale: code })
  await ctx.addInitScript(
    ({ token, code, userInfo }) => {
      localStorage.setItem(
        'ai-panel-user',
        JSON.stringify({ state: { token, userInfo, language: code, languageExplicit: true, theme: 'dark' }, version: 0 }),
      )
      localStorage.setItem('setupComplete', '1')
    },
    { token, code, userInfo },
  )
  const page = await ctx.newPage()
  // marketing shots: no demo ribbon (the data is still the demo seed)
  await page.addInitScript(() => {
    const st = document.createElement('style')
    st.textContent = '[class*="demo-banner" i],[data-testid="demo-banner"]{display:none!important}'
    document.addEventListener('DOMContentLoaded', () => document.head.appendChild(st))
  })
  const out = path.join(root, 'public/shots', lng)
  fs.mkdirSync(out, { recursive: true })
  for (const [name, url] of PAGES) {
    await page.goto(`http://${SHOW}${url}`, { waitUntil: 'networkidle' }).catch(() => undefined)
    await page.waitForTimeout(1500)
    await page.screenshot({ path: path.join(out, `${name}.jpg`), type: 'jpeg', quality: 86 })
    console.log(lng, name)
  }
  await ctx.close()
}
await browser.close()
