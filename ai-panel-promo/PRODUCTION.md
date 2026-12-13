# Production pipeline

Output: two 1080p promos (`PromoEn`, `PromoZh`), README stills and an animated GIF, all written to `../docs/media/`.

## 1. Console screenshots (real UI, demo seed)

The chapters show the real console. Start a demo instance, then shoot (needs the web build in `ai-panel-web/dist`):

```bash
(cd ../ai-panel-web && npm run build)
cd ../backend && go build -o /tmp/gw ./cmd/gateway
DATABASE_DRIVER=sqlite DATABASE_DSN="file:/tmp/demo-shot.db?cache=shared&_fk=1" AI_PANEL_MODE=demo \
  HTTP_ADDR=:18080 WEB_ROOT=$PWD/../ai-panel-web/dist JWT_SECRET=anything-long-enough-for-a-demo /tmp/gw &
cd ../ai-panel-promo && npm run shoot      # writes public/shots/{en,zh}/NN-name.jpg
```

The script maps the page to `ai.example.com`, so no local address shows in the Connect page. Copy the shots you want in
the README to `../docs/screenshots/{en,zh}` (1600 px wide).

## 2. Voice (Edge TTS, required)

| Locale | Voice | Command |
| --- | --- | --- |
| Chinese | `zh-CN-XiaoxiaoNeural` | `npm run voice:zh` |
| English | `en-US-JennyNeural` | `npm run voice:en` |

```bash
python3 -m venv .venv-tts && .venv-tts/bin/pip install edge-tts
EDGE_TTS_PYTHON=$PWD/.venv-tts/bin/python npm run voice
```

`build-voice.mjs` synthesises one clip per paragraph of `voice/narration*.txt`, concatenates them into
`public/audio/narration.<locale>.wav` and writes `src/data/beats.<locale>.json`; every scene lasts exactly as long as its
sentence. Do not ship Kokoro voice. Edit wording in `voice/narration*.txt` and `src/copy.ts` together.

## 3. Render

```bash
npm run dev          # studio at http://localhost:3000
npm run render       # both videos + stills
```

GIF for the README: cut ~2 s from each chapter of the rendered mp4 with ffmpeg (`fps=10,scale=800`, palettegen /
paletteuse) and concatenate.

## Gate

No error toasts or empty tables in a shot; no secrets or real hostnames; claims match `docs/DELIVERY.md`.
