# Locales (Crowdin / i18next)

- Path: `/locales/{{lng}}/{{ns}}.json`
- Source language: `en`
- Supported: `en`, `zh-CN`, `ja` (+ add folders for more)
- Namespaces: alerts, common, keys, layout, models, nav, orders, pool, providers, recharge, settings, usage
- Crowdin: map `public/locales/en/**/*.json` as sources; translations land in `zh-CN`, `ja`, …
- Hot update: set `VITE_I18N_LOAD_PATH` to Crowdin OTA / CDN URL template, e.g. `https://cdn.example/locales/{{lng}}/{{ns}}.json`
