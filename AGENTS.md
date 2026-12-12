# AI Panel - Agent Guide

Backend is **Go/Kratos** under `backend/`. Frontend is React + Ant Design under `ai-panel-web/`.

Do not reintroduce Java Spring modules or Eureka.

See `backend/README.md` and `backend/MIGRATION.md`.

## Releasing

A release is a commit to `main` that changes `VERSION` (automatic tagging + publishing). Follow
`docs/RELEASING.md` and `.cursor/rules/release.mdc`: changelog entry with every user-visible change,
`scripts/bump-version.sh`, commit `release: x.y.z`, push.

## Promo / media

- Narration: always Edge TTS `zh-CN-XiaoxiaoNeural` (`ai-panel-promo` `npm run voice`). See `.cursor/rules/promo-edge-tts.mdc`.
- Do not ship console footage that shows 500 toasts or empty “No Data” tables. Prefer Remotion graphic scenes until demo seed is promo-ready.
