#!/usr/bin/env node
// Internal link + anchor checker for the built site (dist/).
//   node scripts/check-links.mjs          (also runs as `postbuild`)
// Checks every <a href>, <link href>, <img src>, <script src> that points at this site:
//   - target file exists in dist (clean URLs resolve to dir/index.html)
//   - #fragment exists as an id in the target page
// External URLs are not fetched. Exit code 1 on any failure (set LINKCHECK_SOFT=1 to only warn).
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, resolve, extname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const dist = join(root, 'dist');
const SITE = 'https://docs.ai.dtok.io';

if (!existsSync(dist)) {
  console.error('[check-links] dist/ not found — run `npm run build` first');
  process.exit(1);
}

const walk = (dir) =>
  readdirSync(dir).flatMap((n) => {
    const p = join(dir, n);
    return statSync(p).isDirectory() ? walk(p) : [p];
  });

const files = walk(dist);
const pages = files.filter((f) => f.endsWith('.html'));

function resolveTarget(pathname) {
  let p = decodeURIComponent(pathname);
  if (!p.startsWith('/')) p = '/' + p;
  const direct = join(dist, p);
  if (extname(p) && existsSync(direct) && statSync(direct).isFile()) return direct;
  const idx = join(dist, p, 'index.html');
  if (existsSync(idx)) return idx;
  if (existsSync(join(dist, p + '.html'))) return join(dist, p + '.html');
  return null;
}

const idCache = new Map();
function idsOf(file) {
  if (!idCache.has(file)) {
    const html = readFileSync(file, 'utf8');
    const ids = new Set();
    for (const m of html.matchAll(/\sid="([^"]+)"/g)) ids.add(m[1]);
    for (const m of html.matchAll(/\sname="([^"]+)"/g)) ids.add(m[1]);
    idCache.set(file, ids);
  }
  return idCache.get(file);
}

const errors = [];
let checked = 0;

for (const page of pages) {
  const html = readFileSync(page, 'utf8');
  const rel = '/' + page.slice(dist.length + 1).replace(/index\.html$/, '');
  const pageUrl = new URL(rel, SITE);
  const re = /<(?:a|link|img|script|source)\b[^>]*?\s(?:href|src)="([^"]*)"/g;
  for (const m of html.matchAll(re)) {
    let href = m[1].replace(/&amp;/g, '&');
    if (!href || /^(mailto:|tel:|javascript:|data:)/.test(href)) continue;
    let u;
    try {
      u = new URL(href, pageUrl);
    } catch {
      errors.push(`${rel}: bad URL "${href}"`);
      continue;
    }
    if (u.origin !== SITE) continue; // external
    if (rel === '/404.html' && /^\/(zh\/)?404\/?$/.test(u.pathname)) continue; // language picker on the 404 page
    checked++;
    const target = resolveTarget(u.pathname);
    if (!target) {
      errors.push(`${rel}: broken link -> ${u.pathname}`);
      continue;
    }
    if (u.hash && u.hash.length > 1 && target.endsWith('.html')) {
      const id = decodeURIComponent(u.hash.slice(1));
      if (!idsOf(target).has(id)) errors.push(`${rel}: missing anchor -> ${u.pathname}${u.hash}`);
    }
  }
}

// hreflang sanity for landing pages
for (const f of ['index.html', 'zh/index.html']) {
  const html = readFileSync(join(dist, f), 'utf8');
  for (const needle of ['hreflang="en"', 'hreflang="zh-CN"', 'rel="canonical"']) {
    if (!html.includes(needle)) errors.push(`/${f}: missing ${needle}`);
  }
}

console.log(`[check-links] ${pages.length} pages, ${checked} internal references checked`);
if (errors.length) {
  const uniq = [...new Set(errors)];
  console.error(`[check-links] ${uniq.length} problem(s):\n  - ` + uniq.join('\n  - '));
  if (process.env.LINKCHECK_SOFT !== '1') process.exit(1);
} else {
  console.log('[check-links] OK');
}
