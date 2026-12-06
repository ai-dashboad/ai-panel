# AI Panel Promo (Remotion + HyperFrames)

Motion graphics, VO, and stills for the GitHub README. Copy matches **honest delivery** (BYOK upstream).

Pipeline follows OpenMontage-style split: **HyperFrames TTS clocks the edit**, Remotion owns motion + footage + captions/FX.

## Compositions

| ID | Purpose |
| --- | --- |
| `ResaleExplainer` | **Main** voiced explainer (~2.3 min) → `docs/media/ai-panel-promo.mp4` |
| `AIPanelPromo` | Short motion cut with transitions / particles / BGM (~31s) |
| `HeroStill` / `FeatureStill` / `OgStill` | README & OG PNGs → `docs/media/` |

## Preview

```bash
cd ai-panel-promo
npm i
npm run voice   # needs .venv-tts with kokoro-onnx (see PRODUCTION.md)
npm run dev
# http://localhost:3333/ResaleExplainer
```

## Export into the repo

```bash
npx remotion still HeroStill ../docs/media/hero.png
npx remotion still FeatureStill ../docs/media/features.png
npx remotion still OgStill ../docs/media/og.png
npx remotion render ResaleExplainer ../docs/media/ai-panel-promo.mp4
ffmpeg -y -i ../docs/media/ai-panel-promo.mp4 -t 7 -vf "fps=10,scale=880:-1:flags=lanczos" -loop 0 ../docs/media/ai-panel-demo.gif
```

See [`PRODUCTION.md`](PRODUCTION.md) and [`docs/media/README.md`](../docs/media/README.md).
