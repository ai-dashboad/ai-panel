#!/usr/bin/env node
// Publishes the installer at https://docs.ai.dtok.io/install.sh
//
// Source order (never fails the build):
//   1. ../deploy/install.sh                 (monorepo checkout / local dev / CI)
//   2. raw.githubusercontent.com .../main/deploy/install.sh   (Docker build with base dir = ai-panel-site)
//   3. an existing, non-stub public/install.sh
//   4. a stub that prints "installer coming soon"
import { copyFileSync, existsSync, readFileSync, writeFileSync, chmodSync, mkdirSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const src = resolve(root, '..', 'deploy', 'install.sh');
const dest = resolve(root, 'public', 'install.sh');
const REMOTE =
  process.env.AI_PANEL_INSTALL_URL ||
  'https://raw.githubusercontent.com/ai-dashboad/ai-panel/main/deploy/install.sh';
const MARK = 'AI Panel installer placeholder';

const STUB = `#!/bin/sh
# ${MARK}.
echo "AI Panel installer coming soon."
echo "Until then, follow https://docs.ai.dtok.io/docs/quick-start/ (docker compose)."
exit 0
`;

async function fetchRemote() {
  if (process.env.AI_PANEL_SKIP_REMOTE === '1') return null;
  try {
    const ctl = new AbortController();
    const t = setTimeout(() => ctl.abort(), 6000);
    const res = await fetch(REMOTE, { signal: ctl.signal });
    clearTimeout(t);
    if (!res.ok) return null;
    const body = await res.text();
    return body.startsWith('#!') ? body : null;
  } catch {
    return null;
  }
}

try {
  mkdirSync(dirname(dest), { recursive: true });
  if (existsSync(src)) {
    copyFileSync(src, dest);
    console.log('[sync-install] copied ../deploy/install.sh -> public/install.sh');
  } else {
    const remote = await fetchRemote();
    if (remote) {
      writeFileSync(dest, remote);
      console.log(`[sync-install] fetched installer from ${REMOTE}`);
    } else if (existsSync(dest) && !readFileSync(dest, 'utf8').includes(MARK)) {
      console.log('[sync-install] no installer source found; keeping existing public/install.sh');
    } else {
      writeFileSync(dest, STUB);
      console.log('[sync-install] installer not available yet; wrote "coming soon" stub');
    }
  }
  chmodSync(dest, 0o755);
} catch (err) {
  console.warn('[sync-install] warning:', err instanceof Error ? err.message : err);
}
