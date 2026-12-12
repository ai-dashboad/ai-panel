---
title: 渠道与自带密钥（BYOK）
description: 配置你自己的上游服务商密钥、构建密钥池、发现模型并选择路由模式。
---

AI Panel 不转售模型额度。真正出字需要在 **Providers** 中配置**你自己拥有的上游密钥**。

## 添加渠道

1. 打开 **Providers**（管理员）。
2. 选择预设（常见如 OpenAI、Anthropic、DeepSeek、OpenRouter 及其他 OpenAI 兼容 API），或添加自定义渠道并填写 Base URL 与协议（`openai` 或 `anthropic`）。
3. 向该渠道的密钥池添加一个或多个 **API 密钥**。可为每个密钥设置每日额度 —— 告警会用它在密钥耗尽前提醒你。
4. 如可用，使用**发现模型**拉取渠道的模型列表，然后在 **Models** 中启用需要的模型。
5. 保存。网关会重新加载渠道配置；若在界面外改动了数据，可使用 **reload**。

上游密钥只保存在你的服务器上，员工拿到的永远只有 Panel 的 `sk-…` 密钥。

:::tip
已启用但**没有可用密钥**的渠道会触发 `critical` 告警（见[控制台导览 → 告警](/zh/docs/console-tour/#告警)）。
:::

## 模型与分组

每个模型归属于某个渠道，具有类型（chat、image、video、embedding）、输入 / 输出价格，以及可选的缓存价与峰谷价。模型可放入带**价格倍率**的**分组**。这些倍率如何相乘得到最终扣费，见[用户、密钥与计费](/zh/docs/users-keys-billing/)。

## 路由模式

在控制台路由设置中选择模式（`direct`、`routing`、`aggregation`）：

| 模式 | 行为 |
| --- | --- |
| `direct`（默认） | 仅使用模型自己的渠道。 |
| `routing` | 先试默认渠道，再试故障切换列表，最后是模型自己的渠道。 |
| `aggregation` | 优先使用默认分组内各模型所属的渠道，其次是模型自己的渠道，然后是故障切换列表和默认渠道。 |

候选渠道按顺序依次尝试，上游失败时会落到下一个。

## 还没有上游密钥？

全新安装就是这样。此时对话请求会失败并提示：

```text
No upstream key available — configure Providers API keys
```

这是有意为之的如实行为。（`AI_PANEL_DEMO_CHAT=1` 会返回预置回复 —— 仅用于演示，切勿用于真实安装。）

## 自托管模型

任何 OpenAI 兼容服务（vLLM、Ollama 的 OpenAI 端点、LiteLLM 等）都可以作为自定义渠道，填上它的 Base URL 即可。仓库里的 `docs/self-hosted-models.md` 有背景说明。
