# modelcaps — upstream token ceilings

Gateway helper that fits client `max_tokens` to what the **real upstream** will
accept after Panel model mapping. Not the sellable catalog (`t_model`).

## Fit rules

1. Catalog `MaxOutputTokens` (what we sell / advertise)
2. Embedded upstream `MaxOut` for `provider` + mapped model id
3. Provider hard fallback (e.g. Groq 16384) when the table has no row
4. Remaining context: when `MaxIn` and a prompt estimate are known,
   `min(…, MaxIn − prompt − pad)` — never a non-positive budget

Unknown limits are skipped; fitting never turns into a hard request error.

## Refresh

```bash
bash scripts/sync-model-caps.sh
bash scripts/sync-model-caps.sh v1.113.5   # optional newer dataset tag
```

Commit `caps.json` and note `source_ref` in `CHANGELOG.md`.

## API

```go
n, changed := modelcaps.Fit(modelcaps.Budget{
    Requested: requested, CatalogMax: publicMaxOut,
    ProviderCode: "groq", UpstreamModel: "qwen/qwen3.8-27b",
    PromptTokens: promptEst,
})
```
