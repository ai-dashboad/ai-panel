# Narration script — open-source token relay & resale

Edge TTS: Chinese `zh-CN-XiaoxiaoNeural`, English `en-US-JennyNeural`. One paragraph per beat; the order must match
`voice/beats-markers.json`. On-screen captions and chapter text live in `src/copy.ts`. Keep the claims honest: online
payment channels are implemented but not verified against live accounts (see `docs/DELIVERY.md`), so the video says
"switch on a payment channel when you are ready".

| Beat | English | 中文 |
|---|---|---|
| hook | Run your own AI token relay. Open source, and ready to resell. | 自建一个 Token 中转站。开源，随时可以转卖。 |
| relay | One endpoint, compatible with OpenAI and Anthropic. Claude Code, Cursor and your SDKs only change the base URL. | 一个入口，同时兼容 OpenAI 和 Anthropic。Claude Code、Cursor 和各种 SDK，只要换个地址。 |
| upstream | Bring your own upstream keys. Pool several providers, and traffic fails over when one goes down. | 上游密钥自己带。多个渠道组成号池，某一个挂了，流量会自动切走。 |
| price | You set the sell price. Model cost, times a group multiplier, times a rate for each customer. Your margin is always visible. | 卖价你说了算。模型成本，乘分组倍率，再乘每个客户的倍率，利润一目了然。 |
| keys | Every customer gets their own key, with their own balance and limits. Revoke it any time. | 每个客户一把独立密钥，有自己的余额和限速，随时可以撤销。 |
| topup | Sell top-up packs. Fulfil orders by hand, or switch on a payment channel when you are ready. | 上架充值套餐。订单可以手动发货，准备好之后再打开在线支付。 |
| usage | Each call is metered and billed once, streaming included. See who used what, and what it cost. | 每一次调用都精确计量，流式也只结算一次。谁用了什么，花了多少，一眼看清。 |
| install | Install with one command on your own server. Offline bundles work inside an intranet, too. | 在自己的服务器上，一条命令安装。内网离线包也支持。 |
| close | AI Panel. Open source under the MIT license. Star it on GitHub, and start your token business. | AI Panel，MIT 协议开源。去 GitHub 点个 Star，开始你的 Token 生意。 |
