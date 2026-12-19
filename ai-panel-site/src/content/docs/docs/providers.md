---
title: Providers & BYOK
description: Bring your own upstream provider keys, build key pools, discover models and choose a routing mode.
---

AI Panel does not provide model capacity. Real completions need **upstream keys that you own**, configured under **Providers**.

## Add a provider

1. Open **Providers** (admin).
2. Pick a preset (OpenAI, Anthropic, DeepSeek, OpenRouter and other OpenAI-compatible APIs are common choices) or add a custom provider with its base URL and protocol (`openai` or `anthropic`).
3. Add one or more **API keys** to the provider's key pool. Optionally set a daily quota per key — the alerting uses it to warn you before a key runs dry.
4. Use **discover models** where available to pull the provider's model list, then enable the models you want in **Models**.
5. Save. The gateway reloads provider config; use **reload** if you changed things out of band.

Upstream keys stay on your server. Employees only ever receive Panel `sk-…` keys.

:::tip
A provider that is enabled but has **no active keys** raises a `critical` alert (see [Console tour → Alerts](/docs/console-tour/#alerts)).
:::

## Models and groups

Each model belongs to a provider and has a type (chat, image, video, embedding), input / output prices, optional cache prices and optional peak / off-peak prices. Models can be placed into **groups** that carry a **price multiplier**. See [Users, keys & billing](/docs/users-keys-billing/) for how those multiply into the final charge.

## Routing modes

Set the mode in the console routing settings (`direct`, `routing`, `aggregation`):

| Mode | Behavior |
| --- | --- |
| `direct` (default) | Use the model's own provider only. |
| `routing` | Try the configured default provider, then the failover list, then the model's provider. |
| `aggregation` | Prefer providers of the models in the default group, then the model's provider, then the failover list and default provider. |

Candidates are tried in order, so a failing upstream falls through to the next one.

## No upstream key yet?

A fresh install has none. Chat requests then fail with:

```text
No upstream key available — configure Providers API keys
```

That is the intended honest behavior. (`AI_PANEL_DEMO_CHAT=1` returns canned replies instead — for demos only, never on a real install.)

## Self-hosted models

Any OpenAI-compatible server (vLLM, Ollama's OpenAI endpoint, LiteLLM, …) can be added as a custom provider with its base URL. The repository's `docs/self-hosted-models.md` has background notes.
