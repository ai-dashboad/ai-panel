#!/usr/bin/env node
// Renders the OG image and favicons from inline SVG using sharp.
//   npm run og
// Outputs: public/og.png (1200x630), public/apple-touch-icon.png (180), public/favicon-32.png
// Fonts come from the machine running the script (the PNGs are committed, so CI never needs this).
import sharp from 'sharp';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const pub = (f) => resolve(root, 'public', f);
const FONT = "Inter, 'Helvetica Neue', Helvetica, Arial, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif";

const mark = (x, y, s) => `
  <g transform="translate(${x} ${y}) scale(${s / 32})">
    <rect width="32" height="32" rx="9" fill="url(#brand)"/>
    <path d="M9.5 22.5 14.2 9.5h3.6l4.7 13h-3.1l-.9-2.7h-4.5l-.9 2.7H9.5Zm5.3-5.2h2.4L16 13.6l-1.2 3.7Z" fill="#fff"/>
    <circle cx="24.4" cy="9.6" r="1.7" fill="#fff" fill-opacity=".85"/>
  </g>`;

const node = (x, y, w, label, hl = false) => `
  <rect x="${x}" y="${y}" width="${w}" height="46" rx="10" fill="${hl ? '#5865f2' : '#2b2d31'}" stroke="${hl ? '#8b93ff' : '#3f4147'}"/>
  <text x="${x + w / 2}" y="${y + 29}" text-anchor="middle" font-family="${FONT}" font-size="19" font-weight="600" fill="#f2f3f5">${label}</text>`;

const og = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630" viewBox="0 0 1200 630">
  <defs>
    <linearGradient id="brand" x1="0" y1="0" x2="32" y2="32" gradientUnits="userSpaceOnUse"><stop stop-color="#7983f5"/><stop offset="1" stop-color="#4752c4"/></linearGradient>
    <radialGradient id="glow1" cx="18%" cy="8%" r="60%"><stop stop-color="#5865f2" stop-opacity=".55"/><stop offset="1" stop-color="#5865f2" stop-opacity="0"/></radialGradient>
    <radialGradient id="glow2" cx="95%" cy="100%" r="55%"><stop stop-color="#8b5cf6" stop-opacity=".35"/><stop offset="1" stop-color="#8b5cf6" stop-opacity="0"/></radialGradient>
    <pattern id="grid" width="48" height="48" patternUnits="userSpaceOnUse"><path d="M48 0H0V48" fill="none" stroke="#ffffff" stroke-opacity=".045"/></pattern>
    <linearGradient id="gt" x1="0" x2="1"><stop stop-color="#aab1ff"/><stop offset="1" stop-color="#7983f5"/></linearGradient>
    <marker id="a" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0 10 5 0 10z" fill="#8b93ff"/></marker>
  </defs>
  <rect width="1200" height="630" fill="#17181b"/>
  <rect width="1200" height="630" fill="url(#grid)"/>
  <rect width="1200" height="630" fill="url(#glow1)"/>
  <rect width="1200" height="630" fill="url(#glow2)"/>

  ${mark(72, 64, 56)}
  <text x="140" y="104" font-family="${FONT}" font-size="34" font-weight="700" fill="#f2f3f5">AI Panel</text>

  <text x="72" y="236" font-family="${FONT}" font-size="64" font-weight="800" fill="#f2f3f5" letter-spacing="-1.5">Self-hosted AI API</text>
  <text x="72" y="312" font-family="${FONT}" font-size="64" font-weight="800" fill="url(#gt)" letter-spacing="-1.5">gateway for your team</text>
  <text x="72" y="372" font-family="${FONT}" font-size="30" font-weight="500" fill="#b5bac1">自托管 AI API 网关 · 一个入口，自带上游密钥</text>

  <!-- flow -->
  ${node(72, 436, 232, 'Claude Code · Cursor')}
  <path d="M310 459H372" stroke="#8b93ff" stroke-width="2.5" stroke-dasharray="6 6" marker-end="url(#a)"/>
  ${node(380, 436, 224, 'AI Panel gateway', true)}
  <path d="M610 459H672" stroke="#8b93ff" stroke-width="2.5" stroke-dasharray="6 6" marker-end="url(#a)"/>
  ${node(680, 436, 250, 'Your providers (BYOK)')}

  <text x="72" y="568" font-family="${FONT}" font-size="26" font-weight="600" fill="#949ba4">docs.ai.dtok.io</text>
  <text x="1128" y="568" text-anchor="end" font-family="${FONT}" font-size="24" font-weight="600" fill="#8b93ff">Open source · MIT</text>
</svg>`;

await sharp(Buffer.from(og)).png({ compressionLevel: 9 }).toFile(pub('og.png'));

const logo = readFileSync(resolve(root, 'src/assets/logo.svg'));
await sharp(logo, { density: 512 }).resize(32, 32).png().toFile(pub('favicon-32.png'));
// apple-touch: opaque background with padding
const icon = await sharp(logo, { density: 512 }).resize(132, 132).png().toBuffer();
await sharp({ create: { width: 180, height: 180, channels: 4, background: '#17181b' } })
  .composite([{ input: icon, gravity: 'center' }])
  .png()
  .toFile(pub('apple-touch-icon.png'));

writeFileSync(pub('og.svg'), og);
console.log('wrote public/og.png, og.svg, apple-touch-icon.png, favicon-32.png');
