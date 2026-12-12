---
title: 接入 Cursor
description: 在 Cursor 中把 AI Panel 当作 OpenAI 兼容端点使用。
---

Cursor 可以使用 OpenAI 兼容的服务商，AI Panel 就是其中之一。

1. 打开 **Cursor → Settings → Models**。
2. 启用 **OpenAI API key**，并打开 **Override OpenAI Base URL**。
3. 填写：

```text
OpenAI Base URL: https://YOUR_HOST/v1
OpenAI API Key:  sk-YOUR_PANEL_KEY
```

4. 添加一个存在于你目录中的模型名，例如 `gpt-4o-mini`，并选中它。
5. 在设置里点 **Verify**，或直接发一条对话消息。

控制台 **API Keys** 页面可以复制已填好真实地址和密钥的这份配置。

:::note[需要公网地址]
Cursor 的部分请求可能由它自己的服务器发出，而不是你的电脑。请使用公网可达的 HTTPS 地址；`localhost` 与内网地址通常无法使用。
:::

## 提示

- 密钥是 **Panel** 密钥（API Keys 里的 `sk-…`），不是 OpenAI 的密钥。
- 模型名会与你的 Models 目录匹配。名称不在目录里会调用失败 —— 请先添加该模型或改用已有模型。
- 自定义密钥只覆盖对话模型；依赖 Cursor 自家托管模型的功能不受影响。
- 在终端里，同样的值可以作为 `OPENAI_BASE_URL` / `OPENAI_API_KEY` 使用。
