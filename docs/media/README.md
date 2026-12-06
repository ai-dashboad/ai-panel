# Promo media

Generated from `ai-panel-promo/` (Remotion + HyperFrames TTS).

Visual direction: **Swiss Pulse** (OpenMontage `hyperframes-creative`) — near-black, `#0066FF`, grid + registration marks, no teal/particle spam.
Voice: Edge TTS `zh-CN-XiaoxiaoNeural` (switch with `EDGE_TTS_VOICE=zh-CN-XiaoyiNeural`).

| File | Use |
|------|-----|
| `ai-panel-demo.gif` | README animated preview (~6s) |
| `ai-panel-promo.mp4` | Voiced explainer (~50s, 1080p, AAC) — `ResaleExplainer` |
| `hero.png` / `features.png` / `og.png` | Stills |

```bash
cd ai-panel-promo
npm run voice
npx remotion render ResaleExplainer ../docs/media/ai-panel-promo.mp4
```
