# AI Panel — docs & marketing site

Static site for **https://docs.ai.dtok.io** (landing page + documentation), English by default with Simplified Chinese under `/zh/`.

- Landing: custom Astro page (`src/components/landing/`), plain CSS, no UI framework on the client.
- Docs: [Astro Starlight](https://starlight.astro.build) (sidebar, Pagefind search, code copy buttons, dark/light).
- Console: https://ai.dtok.io · Live demo: https://demo.ai.dtok.io · Repo: https://github.com/ai-dashboad/ai-panel

Content must stay honest: see `../docs/DELIVERY.md` before claiming any feature. Payment adapters
(Stripe / Alipay / WeChat / USDT) are described **only** on the Payments docs page, as operator-configurable.

## Layout

```
ai-panel-site/
├── astro.config.mjs          # Starlight config: locales, sidebar, head tags
├── src/
│   ├── config.ts             # URLs, install command, image name (edit here)
│   ├── i18n/{en,zh}.ts       # Landing page copy
│   ├── components/landing/   # Landing sections, diagram, snippets
│   ├── components/docs/      # Starlight overrides (nav links, footer)
│   ├── content/docs/docs/    # English docs      → /docs/…
│   ├── content/docs/zh/docs/ # Chinese docs      → /zh/docs/…
│   ├── pages/index.astro     # /      (en landing)
│   ├── pages/zh/index.astro  # /zh/   (zh landing)
│   └── styles/               # tokens (shared theme), landing, docs, banner
├── public/                   # favicon, og.png, robots.txt, lang-suggest.js, screens/, install.sh (generated)
├── scripts/
│   ├── sync-install.mjs      # prebuild: puts install.sh into public/
│   ├── check-links.mjs       # postbuild: internal link + #anchor checker over dist/
│   ├── make-og.mjs           # regenerates og.png / favicon-32.png / apple-touch-icon.png
│   └── capture-screens.mjs   # optional: console screenshots → public/screens/{en,zh}/*.webp
├── Dockerfile, nginx.conf, security-headers.conf
```

## Develop / build

Requires Node 22.

```bash
cd ai-panel-site
npm install
npm run dev        # http://localhost:4321
npm run build      # prebuild (install.sh) → astro build → link check
npm run preview    # serve dist/
npm run check      # astro check (types)
```

`npm run build` fails if any internal link or `#anchor` in `dist/` is broken.

### `install.sh`

`/install.sh` (what `curl -fsSL https://docs.ai.dtok.io/install.sh | bash` downloads) is **not** committed.
`scripts/sync-install.mjs` produces `public/install.sh` in this order:

1. `../deploy/install.sh` (monorepo checkout),
2. `https://raw.githubusercontent.com/ai-dashboad/ai-panel/main/deploy/install.sh` (needed on Coolify,
   where the build context is only `/ai-panel-site`; override with `AI_PANEL_INSTALL_URL`, disable with `AI_PANEL_SKIP_REMOTE=1`),
3. a previously generated real file, else a stub that prints "installer coming soon" and exits 1.

The build never fails because of the installer. The workflow below also redeploys when `deploy/install.sh` changes.

### Screenshots

`public/screens/{en,zh}/{providers,models,api-keys,usage,users}.webp` are real console captures from a
**demo-seeded** instance (sample data only). Missing files fall back to the English image, then to a placeholder.
To refresh them against a running instance:

```bash
AI_PANEL_URL=http://localhost:8080 AI_PANEL_USER=admin AI_PANEL_PASS=… node scripts/capture-screens.mjs
```

(uses the Playwright installed in `../ai-panel-web`). Never capture a production instance. Re-check the images
for error toasts or empty tables before committing.

## Deploy on Coolify

1. **New Resource → Application** from the same Git repo (`ai-dashboad/ai-panel`, branch `main`).
2. **Build pack:** Dockerfile. **Base directory:** `/ai-panel-site`. **Dockerfile location:** `/Dockerfile`.
3. **Ports exposed:** `80`. **Domain:** `https://docs.ai.dtok.io` (DNS A/CNAME → your Coolify server; Coolify issues TLS).
4. Health check path: `/healthz`.
5. Auto-deploy: enable **Auto Deploy** in the application's Advanced settings, set **Watch Paths** to
   `ai-panel-site/**` and `deploy/install.sh`, then in the application's **Webhooks** page set a *GitHub Webhook Secret*
   and add a GitHub repository webhook (`push` events, `application/json`) pointing at Coolify's
   `/webhooks/source/github/events/manual` endpoint with that same secret. No GitHub Actions workflow is needed.

   `ai-panel-site` is served over a DNS-only record (no Cloudflare proxy) because Cloudflare's free Universal SSL does not
   cover second-level hosts like `docs.ai.dtok.io`; certificates come from Let's Encrypt on the origin.

Local container test:

```bash
docker build -t ai-panel-site .
docker run --rm -p 8088:80 ai-panel-site   # http://localhost:8088
```

nginx serves clean URLs, gzip, `Cache-Control: immutable` for `/_astro/*`, `no-cache` for HTML and `/install.sh`
(as `text/plain`), a custom 404, and security headers (CSP, nosniff, frame deny, HSTS, …). The CSP allows
`'unsafe-inline'` scripts/styles because Starlight and the landing page use tiny inline theme/init snippets.

## SEO & i18n

- `hreflang` (`en`, `zh-CN`, `x-default`), canonical URLs, Open Graph/Twitter cards, JSON-LD (`SoftwareApplication`, `FAQPage` on the landing page), `sitemap-index.xml`, `robots.txt`.
- First-time visitors whose browser language is Chinese see a dismissible banner suggesting `/zh/` (no forced redirect);
  the choice is remembered in `localStorage` (`aip-lang`).
- Theme: dark/light toggle, defaults to the system setting, shared between landing and docs (`starlight-theme`).

## Adding a doc page

Create `src/content/docs/docs/<slug>.md(x)` and the Chinese twin under `src/content/docs/zh/docs/`, then add the slug to the
sidebar in `astro.config.mjs`. Keep claims aligned with `../docs/DELIVERY.md`.
