# AI Panel Explainer Production Pipeline

Voice clocks the edit. Visuals follow.

## Voice (required)

**Always** use Edge TTS `zh-CN-XiaoxiaoNeural` for shipped promo audio:

```bash
cd ai-panel-promo
TTS_PROVIDER=edge EDGE_TTS_VOICE=zh-CN-XiaoxiaoNeural npm run voice
```

Do not ship Kokoro VO unless explicitly requested as offline fallback (`npm run voice:kokoro`).

## Visual layers

| Layer | Tool | Owns |
| --- | --- | --- |
| Motion graphics | Remotion scenes | Title cards, diagrams, Swiss Pulse frames |
| Real UI footage | Playwright | Console walkthrough clips — **only when demo data is healthy** |
| Edit | Remotion `ResaleExplainer` | Beat sync, export |

### Do not record / ship UI footage when

- Pages show `Request failed: 500` toasts
- Tables show **No Data** / empty health bars
- Menu language or IA does not match current Chinese console
- Providers / keys / usage are unseeded on the demo host

Until a **promo-ready seed** exists (models with descriptions, ≥1 Panel key, providers with keys, usage samples without 500s), keep all beats on **graphic** scenes (`voice/beats-markers.json` → `"visual": "graphic"`).

## Commands

```bash
cd ai-panel-promo
npm run voice
npx remotion render ResaleExplainer out/ai-panel-resale-explainer.mp4
# copy → ../docs/media/ai-panel-promo.mp4
```

Optional later (after seed + Chinese console smoke):

```bash
# Playwright record → public/footage/*.webm
# then set selected beats back to "footage" in voice/beats-markers.json
# npm run voice && remotion render …
```
