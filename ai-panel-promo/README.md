# AI Panel Promo (Remotion)

Motion graphics + stills for the GitHub README and social posts. Copy matches **honest delivery** (BYOK upstream).

## Compositions

| ID | Purpose |
| --- | --- |
| `AIPanelPromo` | Main silent promo (~31s, 1080p) → `docs/media/ai-panel-promo.mp4` |
| `HeroStill` / `FeatureStill` / `OgStill` | README & OG PNGs → `docs/media/` |
| `ResaleExplainer` | Longer VO walkthrough (optional; needs voice pipeline) |

## Preview

```bash
cd ai-panel-promo
npm i
npm run dev
# http://localhost:3333/AIPanelPromo
```

## Export into the repo

```bash
npx remotion still HeroStill ../docs/media/hero.png
npx remotion still FeatureStill ../docs/media/features.png
npx remotion still OgStill ../docs/media/og.png
npx remotion render AIPanelPromo ../docs/media/ai-panel-promo.mp4
ffmpeg -y -i ../docs/media/ai-panel-promo.mp4 -t 8 -vf "fps=12,scale=880:-1:flags=lanczos" -loop 0 ../docs/media/ai-panel-demo.gif
```

See [`docs/media/README.md`](../docs/media/README.md).
