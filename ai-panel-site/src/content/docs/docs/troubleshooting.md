---
title: Troubleshooting
description: Common errors — no upstream key, 401, insufficient quota, streaming stalls, HTTPS and login problems.
---

## Read the error body first

Gateway errors come as a JSON envelope. The HTTP status is not always the whole story, so check `code` and `message`:

```json
{ "code": 4102, "message": "valid API key required", "data": null, "timestamp": 1797054016000 }
```

| `code` | Meaning | Fix |
| --- | --- | --- |
| `400` | Bad request, e.g. `model required` | Send a JSON body with a `model`. |
| `401` / `4102` | Panel key missing or invalid | Send `Authorization: Bearer sk-…` with a key from **API Keys**. Check it is enabled. |
| `403` | Not allowed | The user lacks permission or the model isn't allowed. |
| `4001` / `4002` | Model not found / unavailable | The model isn't in your catalog, is disabled, or no provider serves it. Compare with `GET /v1/models`. |
| `4201` | Insufficient quota | Allocate balance to the user (**Users & Quota**). |
| `503` / “No upstream key available” | No usable provider key | Add an upstream key in **Providers** and make sure the provider is enabled. |

## Symptoms

**Everything returns “No upstream key available”.** Normal on a fresh install. Add a provider key — [Providers & BYOK](/docs/providers/).

**Claude Code gets 401.** Use `ANTHROPIC_AUTH_TOKEN` (sends `Authorization: Bearer`). `ANTHROPIC_BASE_URL` has no trailing `/v1`.

**OpenAI SDK 404s.** `base_url` **must** end in `/v1`.

**Streaming hangs or arrives all at once.** A proxy is buffering. Caddy: `flush_interval -1`. nginx: `proxy_buffering off;`. Also raise read timeouts; the gateway's own request timeout is 120 seconds.

**The login page loads but sign-in fails after a restart.** `JWT_SECRET` changed (or was unset and the fallback differed). Sessions signed with the old secret are invalid; sign in again and keep the secret stable.

**Forgot the admin password.**

```bash
ai-panel passwd            # prints a new random password once
# or: docker exec -u 10001 ai-panel-gateway /app/gateway admin-reset-password --user admin
```

**HTTPS certificate not issued.** DNS for the domain must point at the server and ports 80/443 must be open to the internet; Caddy retries automatically. `ai-panel logs caddy` shows why.

**Container is unhealthy.** `ai-panel logs gateway`. Common causes: invalid `DATABASE_DSN`/driver pair, an unwritable `/data` volume, or a port conflict.

**“database is locked” or similar with SQLite.** Keep a single gateway instance per SQLite file. For multiple instances use MySQL.

**Demo data appeared on my real install.** `AI_PANEL_DEMO_SEED` was `1`. Set it to `0` and remove the sample users; demo data already written is not removed automatically.

**Console says an update is available but Upgrade now does nothing.** The Watchtower API isn't configured (for example outside the installer). Upgrade manually — [Upgrading](/docs/upgrading/).

## Still stuck?

Collect `ai-panel version`, `ai-panel status` and the last 100 lines of `ai-panel logs gateway` (remove secrets) and open an [issue](https://github.com/ai-dashboad/ai-panel/issues).
