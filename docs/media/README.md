# Promo media

Generated from `ai-panel-promo/` (Remotion + HyperFrames TTS).

| File | Use |
|------|-----|
| `ai-panel-demo.gif` | README animated preview (~7s) |
| `ai-panel-promo.mp4` | Full **voiced** explainer (~2.3 min, 1080p, AAC) — `ResaleExplainer` |
| `hero.png` | README / landing hero still |
| `features.png` | “What ships today” feature grid |
| `og.png` | Open Graph / social share (1200×630) |

Regenerate:

```bash
cd ai-panel-promo
npm run voice   # HyperFrames Kokoro TTS → narration.wav + beats.json
npx remotion still HeroStill ../docs/media/hero.png
npx remotion still FeatureStill ../docs/media/features.png
npx remotion still OgStill ../docs/media/og.png
npx remotion render ResaleExplainer ../docs/media/ai-panel-promo.mp4
ffmpeg -y -i ../docs/media/ai-panel-promo.mp4 -t 7 -vf "fps=10,scale=880:-1:flags=lanczos" -loop 0 ../docs/media/ai-panel-demo.gif
```

Preview: `cd ai-panel-promo && npm run dev` → http://localhost:3333/ResaleExplainer
