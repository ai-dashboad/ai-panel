---
title: Connect Cursor
description: Use AI Panel as an OpenAI-compatible endpoint in Cursor.
---

Cursor can use an OpenAI-compatible provider. AI Panel is one.

1. Open **Cursor → Settings → Models**.
2. Enable the **OpenAI API key** option and turn on **Override OpenAI Base URL**.
3. Set:

```text
OpenAI Base URL: https://YOUR_HOST/v1
OpenAI API Key:  sk-YOUR_PANEL_KEY
```

4. Add a model name that exists in your catalog, for example `gpt-4o-mini`, and select it.
5. Use **Verify** in the settings, or send a chat message.

The console's **API Keys** page can copy this snippet pre-filled with your real host and key.

:::note[Public URL]
Cursor may send some requests from its own servers rather than from your machine. Use a publicly reachable HTTPS URL; `localhost` and private LAN addresses generally won't work.
:::

## Tips

- The key is your **Panel** key (`sk-…` from API Keys), not an OpenAI key.
- Model names are matched against your Models catalog. If a name isn't there, the call fails — add the model or use an existing one.
- Cursor's custom-key path covers chat models; features that depend on Cursor's own hosted models are unaffected by your key.
- From a terminal, the same values work as `OPENAI_BASE_URL` / `OPENAI_API_KEY`.
