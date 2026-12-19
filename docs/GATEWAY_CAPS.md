# Gateway capability governance

How the gateway fits client requests to real upstream limits, and how operators
maintain that data.

## Pieces

| Piece | Role |
|-------|------|
| `t_model` catalog | Models offered through the gateway (`maxOutputTokens`, `features`) |
| `t_upstream_model_cap` | Physical upstream ceilings + features / param allowlists |
| `t_sys_dict_*` | Aliases, context policy, param profiles, feature vocabulary |
| Embed `backend/internal/modelcaps/caps.json` | Seed source; runtime fallback when DB miss |

## Request path

1. **Alias** — `model_alias` dict maps client model name → public catalog id  
2. **Model mapping** — existing public → upstream rewrite  
3. **Capability gate** — vision / tools / JSON vs upstream (or catalog) features  
4. **Param strip** — same-protocol passthrough drops keys outside allowlist  
5. **Fit `max_tokens`** — catalog + upstream MaxOut + remaining context + provider fallback  
6. **Context policy** — `context_policy.mode`: `soft` (default) or `fail_closed`  
7. **Key Base URL** — optional per-key endpoint override  

Structured logs: `alias_hit`, `capability_rejected`, `params_stripped`,
`max_tokens_fitted`, `context_rejected`, `endpoint_override`.

## Install / seed

On first boot (`SeedIfEmpty`):

- `EnsureSysDict` — well-known types/items  
- `EnsureUpstreamCaps` — load embed rows as `source=seed`  

Admin → **System dict** → Resync refreshes seed rows only (`source=custom` is never overwritten).

Refresh embed file:

```bash
bash scripts/sync-model-caps.sh [tag]
```

Then Resync from the admin UI (or restart after clearing `gateway_flag.caps_source_ref`).

## Admin

- `/admin/dict` — dictionary items + upstream caps  
- Providers → key form — optional **Key Base URL**  

## Mapping editor linkage

When editing a model mapping (Providers → Model Mappings):

1. Debounced `GET /api/v1/admin/upstream-caps/lookup?provider=&model=` loads MaxIn / MaxOut / features
   (DB first, embed fallback).
2. **Sync catalog MaxOut** calls `POST /api/v1/models/{modelId}/apply-upstream-cap` with the
   exact public model id and upstream name; catalog `max_output_tokens` is tightened to
   `min(current, upstream MaxOut)` (never raised).
3. A **client output budget** tip shows the recommended local ceiling so coding clients can
   cap `max_tokens` before the request hits the gateway Fit path.

Connect → **Output budget** shows the same catalog ceiling for the selected model with a
copyable `MAX_OUTPUT_TOKENS` example. Models admin edit dialog shows a read-only
“upstream suggested MaxOut” when a cap row exists.

Do not name third-party client switchers or unrelated gateways in UI copy.

## Rollback note

Migration v7 adds tables/columns. Rolling back the binary restores the previous
program behaviour only if you also restore a DB backup; dropping the new tables
loses admin edits to caps/dict.
