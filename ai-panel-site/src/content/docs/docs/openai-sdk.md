---
title: OpenAI SDK
description: Use the official OpenAI Python and JavaScript SDKs with AI Panel.
---

Any OpenAI SDK works: change `base_url` and use a Panel key.

## Python

```python
from openai import OpenAI

client = OpenAI(
    api_key="sk-YOUR_PANEL_KEY",
    base_url="https://YOUR_HOST/v1",
)

resp = client.chat.completions.create(
    model="gpt-4o-mini",
    messages=[{"role": "user", "content": "Hello"}],
)
print(resp.choices[0].message.content)
```

## JavaScript / TypeScript

```ts
import OpenAI from "openai";

const client = new OpenAI({
  apiKey: process.env.AI_PANEL_KEY,
  baseURL: "https://YOUR_HOST/v1",
});

const res = await client.chat.completions.create({
  model: "gpt-4o-mini",
  messages: [{ role: "user", content: "Hello" }],
});
console.log(res.choices[0].message.content);
```

## Streaming

```python
stream = client.chat.completions.create(
    model="gpt-4o-mini",
    messages=[{"role": "user", "content": "Write a haiku"}],
    stream=True,
)
for chunk in stream:
    print(chunk.choices[0].delta.content or "", end="")
```

If streaming stalls behind your own reverse proxy, disable response buffering — see [Deploy](/docs/deploy/#option-c-reverse-proxy-in-front).

## Embeddings and images

```python
client.embeddings.create(model="text-embedding-3-small", input="hello")
client.images.generate(model="YOUR_IMAGE_MODEL", prompt="a calm lakeside cabin at dusk")
```

Only models present in your catalog and backed by a provider you configured will work.

## Anthropic SDK

Use the Anthropic SDK with `base_url="https://YOUR_HOST"` (no `/v1`) and send the key as a bearer token (`auth_token=`), because the gateway authenticates with `Authorization: Bearer`.

```python
import anthropic

client = anthropic.Anthropic(base_url="https://YOUR_HOST", auth_token="sk-YOUR_PANEL_KEY")
msg = client.messages.create(model="claude-sonnet-4", max_tokens=256,
                             messages=[{"role": "user", "content": "Hello"}])
print(msg.content[0].text)
```
