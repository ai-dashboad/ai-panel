#!/usr/bin/env node
// Maintainer helper: captures console screenshots into public/screens/{en,zh}/*.webp
// from a RUNNING AI Panel (demo-seeded instance recommended — never capture real data).
//
//   AI_PANEL_URL=http://localhost:18080 AI_PANEL_USER=admin AI_PANEL_PASS=... node scripts/capture-screens.mjs
//
// Uses the Playwright already installed in ../ai-panel-web (no extra dependency here).
import { createRequire } from 'node:module';
import { mkdirSync, writeFileSync } from 'node:fs';
import sharp from 'sharp';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const require = createRequire(resolve(root, '..', 'ai-panel-web', 'package.json'));
const { chromium } = require('playwright');

const BASE = process.env.AI_PANEL_URL || 'http://localhost:8080';
const USER = process.env.AI_PANEL_USER || 'admin';
const PASS = process.env.AI_PANEL_PASS || 'password123';

const PAGES = [
  ['dashboard', '/dashboard'],
  ['providers', '/providers'],
  ['models', '/models'],
  ['api-keys', '/api-keys'],
  ['usage', '/usage'],
  ['users', '/admin/users'],
];
const LANGS = [
  ['en', 'en-US'],
  ['zh', 'zh-CN'],
];

const browser = await chromium.launch();
try {
  for (const [dir, locale] of LANGS) {
    const out = resolve(root, 'public', 'screens', dir);
    mkdirSync(out, { recursive: true });
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      deviceScaleFactor: 1,
      locale,
      colorScheme: 'dark',
    });
    await ctx.addInitScript(() => localStorage.setItem('setupComplete', '1'));
    const page = await ctx.newPage();
    await page.goto(`${BASE}/login`, { waitUntil: 'networkidle' });
    await page.locator('input').first().fill(USER);
    await page.locator('input[type="password"]').first().fill(PASS);
    await page.locator('button[type="submit"], button.ant-btn-primary').first().click();
    await page.waitForURL(/\/(setup|dashboard)/, { timeout: 20000 });
    if (page.url().includes('/setup')) await page.goto(`${BASE}/dashboard`, { waitUntil: 'networkidle' });
    for (const [id, path] of PAGES) {
      await page.goto(`${BASE}${path}`, { waitUntil: 'networkidle' });
      await page.waitForTimeout(900);
      const png = await page.screenshot();
      writeFileSync(resolve(out, `${id}.webp`), await sharp(png).webp({ quality: 82 }).toBuffer());
      console.log(`captured ${dir}/${id}.webp`);
    }
    await ctx.close();
  }
} finally {
  await browser.close();
}
