---
title: OpenAI SDK
description: 在官方 OpenAI Python 与 JavaScript SDK 中使用 AI Panel。
---

任何 OpenAI SDK 都可以：修改 `base_url`，并使用 Panel 密钥。

## Python

```python
from openai import OpenAI

client = OpenAI(
    api_key="sk-YOUR_PANEL_KEY",
    base_url="https://YOUR_HOST/v1",
)

resp = client.chat.completions.create(
    model="gpt-4o-mini",
    messages=[{"role": "user", "content": "你好"}],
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
  messages: [{ role: "user", content: "你好" }],
});
console.log(res.choices[0].message.content);
```

## 流式输出

```python
stream = client.chat.completions.create(
    model="gpt-4o-mini",
    messages=[{"role": "user", "content": "写一首俳句"}],
    stream=True,
)
for chunk in stream:
    print(chunk.choices[0].delta.content or "", end="")
```

如果在你自己的反向代理后流式输出卡住，请关闭响应缓冲，见[部署](/zh/docs/deploy/#方式-c前置反向代理)。

## Embeddings 与图像

```python
client.embeddings.create(model="text-embedding-3-small", input="hello")
client.images.generate(model="YOUR_IMAGE_MODEL", prompt="a calm lakeside cabin at dusk")
```

只有存在于你目录中、并且由你已配置的渠道支持的模型才能调用成功。

## Anthropic SDK

Anthropic SDK 使用 `base_url="https://YOUR_HOST"`（不带 `/v1`），并以 bearer 令牌（`auth_token=`）发送密钥，因为网关通过 `Authorization: Bearer` 鉴权。

```python
import anthropic

client = anthropic.Anthropic(base_url="https://YOUR_HOST", auth_token="sk-YOUR_PANEL_KEY")
msg = client.messages.create(model="claude-sonnet-4", max_tokens=256,
                             messages=[{"role": "user", "content": "你好"}])
print(msg.content[0].text)
```
