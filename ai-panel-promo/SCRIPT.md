# Narration Script — Model Resale Explainer

Spoken Chinese for HyperFrames TTS (`zf_xiaobei`). On-screen English labels stay as in the product UI.

Pronunciation notes for `voice/narration.txt`:
- API → A P I
- OpenAI → Open A I
- GPT → G P T

---

### hook
企业要用很多大模型，但员工不该各自申请密钥、各自对账。A I Panel，把多厂商模型聚合成一套可转售的内部能力。

### pain
今天的痛点很直接：Open A I、Anthropic、国产模型各管各的；密钥散落、价格不透明，也无法按团队做成本分摊。

### unify
A I Panel 提供统一网关：对外是 Open A I 兼容接口，对内统一鉴权、限流与路由。调用方只需要一把员工密钥。

### catalog
进入模型运营台。这里可以看到完整目录：厂商、分组、卖价与健康指标。这不是演示稿，而是真实控制台页面。

### pricing
关键是分组倍率。官方 Claude 池、Open A I 主池、国内聚合池、福利池，各自设定卖价系数。成本价乘以倍率，就是员工可见的转售价。

### providers
上游由 Provider 配置承接。在这里管理各厂商通道与密钥池，决定请求最终打到哪条线路。

### keys
给员工或业务系统签发 A P I Key。权限、模型白名单、限流都可以单独控制——转售从“看得见”变成“用得了”。

### route
一次请求的链路：校验密钥，匹配模型与分组，主线路失败时走降级，最后按实际用量计费。稳定与成本，都在这一跳里闭环。

### usage
用量与账单看板，让财务和负责人看清：谁在用、用了哪些模型、花了多少。使用量演示数据可来自 mock，运营动作仍然落在真实页面。

### close
从目录定价，到密钥发放，再到路由计费——A I Panel 把模型转售做成一条可运营的生产线。打开控制台，从第一个模型分组开始。
