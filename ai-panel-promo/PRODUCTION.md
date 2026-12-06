# AI Panel Explainer Production Pipeline

How **Playwright** (real UI), **HyperFrames** (voice + timing), and **Remotion** (master edit) work together for the model-resale walkthrough.

## Role split (do not mix)

| Layer | Tool | Owns | Does NOT own |
| --- | --- | --- | --- |
| A. Product footage | Playwright `e2e/promo-record*.spec.ts` | Real Vue pages as MP4/WebM clips per beat | Narration, titles, diagrams |
| B. Voice & timing | HyperFrames `tts` + `transcribe` | `narration.wav`, word-level `transcript.json`, beat boundaries | Final layout / React motion |
| C. Master timeline | Remotion `ResaleExplainer` | Title cards, flow diagrams, overlay callouts, syncing A+B, captions, export | Re-implementing the product UI |

**Rule:** Narration is the clock. Visuals wait for the voice (HyperFrames convention). Remotion beat lengths come from `transcript.json` / `beats.json`, not from guessing frame counts.

## End-to-end flow

```
STORYBOARD.md  +  SCRIPT.md
        │
        ▼
hyperframes tts  →  public/audio/narration.wav
        │
        ▼
hyperframes transcribe  →  public/audio/transcript.json
        │
        ▼
node scripts/build-beats.mjs  →  src/data/beats.json
        │
        ├──► Playwright per-beat record → public/footage/*.webm
        │
        ▼
Remotion Studio: ResaleExplainer
        │
        ▼
npx remotion render ResaleExplainer out/ai-panel-resale-explainer.mp4
```

## Commands

```bash
cd ai-panel-promo

# 0) One-time: Kokoro Python env for HyperFrames TTS
python3 -m venv .venv-tts
source .venv-tts/bin/activate
pip install kokoro-onnx soundfile

# 1) Per-beat TTS → concat WAV → beats.json (exact VO boundaries)
export HYPERFRAMES_PYTHON=./.venv-tts/bin/python
npm run voice

# 2) Record real UI clips (workers + vite must be up)
cd ../ai-panel-web && npm run test:e2e -- --project=chromium

# 3) Preview / render
cd ../ai-panel-promo
npm run dev          # open /ResaleExplainer
# npx remotion render ResaleExplainer out/ai-panel-resale-explainer.mp4
```

Optional: `npm run voice:transcribe` if you want captions from Whisper (Chinese accuracy varies; beat timing already comes from per-paragraph TTS).

## Why keep Remotion as the editor

- Existing scene components (gateway / pricing diagrams) stay in React.
- `OffthreadVideo` embeds Playwright footage without rewriting Vue as HTML.
- HyperFrames shines at TTS + timestamps; remotion-to-hyperframes is optional later if you want an all-HTML pipeline.

## Target length

Resale explainer: **~2.5–3.5 minutes** (vs ~20s silent UI walkthrough).
Each beat ≈ 12–25s of VO + matching B-roll or motion graphic.
