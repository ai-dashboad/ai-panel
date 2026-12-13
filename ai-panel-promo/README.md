# AI Panel promo (Remotion)

Renders the README promo video, stills and console screenshots for the "open-source token relay & resale" pitch.

| ID | Purpose |
| --- | --- |
| `PromoEn` / `PromoZh` | Voiced promo, ~68 s / ~63 s, 1920x1080 → `docs/media/ai-panel-promo*.mp4` |
| `HeroEn/Zh`, `OgEn/Zh`, `FeaturesEn/Zh` | Stills → `docs/media/` |

```bash
npm i
npm run dev      # Remotion studio
npm run render   # videos + stills
```

Everything is documented in [`PRODUCTION.md`](PRODUCTION.md); the narration is in [`SCRIPT.md`](SCRIPT.md).
