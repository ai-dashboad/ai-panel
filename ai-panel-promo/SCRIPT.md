# Narration Script — Model Resale Explainer

Spoken Chinese for HyperFrames TTS (`zf_xiaobei`). On-screen English labels stay as in the product UI.

Pronunciation notes for `voice/narration.txt`:
- API → A P I
- OpenAI → Open A I
- GPT → G P T
- BYOK → B Y O K

---

### hook
企业要接很多大模型，但不该让每个人各自申请厂商密钥、各自对账。A I Panel，把多厂商能力收成一套可运营的内部网关——上游 Key 由你自备。

### pain
今天的痛点很直接：Open A I、Anthropic、国产模型各管各的；密钥散落、价格不透明，也无法按团队做成本分摊。

### unify
A I Panel 提供统一网关：对外是 Open A I 兼容接口，对内统一鉴权、限流与路由。客户端只要一把 Panel 员工密钥。

### catalog
进入模型运营台。这里可以看到完整目录：厂商、分组、卖价与健康指标。这不是演示稿，而是真实控制台页面。

### pricing
关键是分组倍率。官方 Claude 池、Open A I 主池、国内聚合池，各自设定卖价系数。再乘用户计费倍率，就是员工可见的扣费价。

### providers
上游由 Provider 配置承接。在这里粘贴你自己的厂商通道与密钥池，决定请求最终打到哪条线路——B Y O K，自备上游。

### keys
给员工或业务系统签发 A P I Key。权限、模型白名单、限流都可以单独控制。Claude Code、Cursor 还能一键下载配置。

### route
一次请求的链路：校验密钥，匹配模型与分组，主线路失败时走降级，最后按实际用量计费。稳定与成本，都在这一跳里闭环。

### usage
用量与账单看板，让财务和负责人看清：谁在用、用了哪些模型、花了多少。计费公式是：成本乘分组倍率，再乘用户 billing rate。

### close
从上游接入，到密钥发放，再到路由计费。A I Panel 把模型能力做成一条可运营的生产线。打开控制台，从第一个 Provider 和模型分组开始。
