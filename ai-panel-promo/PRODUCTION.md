# AI Panel Explainer Production Pipeline

## Voice (required)

| Locale | Voice | Command |
| --- | --- | --- |
| Chinese | Edge `zh-CN-XiaoxiaoNeural` | `npm run voice:zh` |
| English | Edge `en-US-JennyNeural` | `npm run voice:en` |
| Both | | `npm run voice` |

Do not ship Kokoro VO unless explicitly requested (`npm run voice:kokoro`).

## Live console footage

Record against **https://ai.dtok.io** after demo seed is live (`AI_PANEL_DEMO_SEED=1`):

```bash
cd ai-panel-web
PLAYWRIGHT_BASE_URL=https://ai.dtok.io PROMO_RECORD=1 LOCALE=zh-cn \
  npx playwright test e2e/promo-record.spec.ts --project=chromium
PLAYWRIGHT_BASE_URL=https://ai.dtok.io PROMO_RECORD=1 LOCALE=en \
  npx playwright test e2e/promo-record.spec.ts --project=chromium
```

Writes `ai-panel-promo/public/footage/{zh,en}/*.webm`. Re-run `npm run voice` so beats pick up footage paths.

## Render

```bash
cd ai-panel-promo
npx remotion render ResaleExplainerZh ../docs/media/ai-panel-promo-zh.mp4
npx remotion render ResaleExplainer ../docs/media/ai-panel-promo.mp4
```

## Gate

Do not ship footage that shows `Request failed: 500` or empty Keys/Usage. Prefer graphic fallback (automatic when files missing).
