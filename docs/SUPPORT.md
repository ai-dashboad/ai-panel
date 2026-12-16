# 客户沟通与通知(设计方案)

> 状态:**设计稿,未实现**。确认后按分期开发。
> 范围:充值客户的多渠道沟通(Telegram / Discord / 邮件 / 网页)、系统主动通知、AI 自动答疑。
> 适用:对外卖 token 的中转站,以及企业内部使用两种场景。

## 1. 原则

- **不自建收件箱**。收发消息、坐席、历史记录交给第三方客服系统(首选 Chatwoot 自托管)。
- Panel 只做**集成层**:身份与订单数据同步、主动通知、联系方式绑定、AI 机器人、事件出站。
- 客服后端用适配器抽象,以后换 Crisp 等不影响业务代码。
- 聊天里**不发送完整 API Key**,不做敏感操作(重置 Key、改邮箱),一律跳转到控制台确认。
- 未验证身份的聊天对象拿不到任何个人数据。

## 2. 分工

| 谁 | 做什么 |
|---|---|
| 客服系统(Chatwoot) | 多渠道收发、坐席分配、快捷回复、移动端、会话历史 |
| **Panel 集成层** | 身份同步、客户 360 页、通知中心、绑定码、AI 机器人、事件 webhook |
| 渠道 | Telegram、Discord、邮件、网页挂件 |

## 3. 选型

| 方案 | 适合 | 备注 |
|---|---|---|
| **Chatwoot 自托管(采用)** | 要数据自己握着,和 Panel 同样 Docker 自托管 | 网页挂件、邮件、Telegram 原生支持;**Discord 无原生渠道**(实现前需再核实),需轻量中继;有 API、Webhook、Agent Bot、Dashboard App |
| Crisp / Tawk.to | 零运维 SaaS | 数据在对方云上,企业内部场景有合规顾虑;作为后续可选适配器 |
| 飞书 / 钉钉 / 企微 / Slack | 企业内部 | 仅作为通知出口(群 webhook),不当对外客服 |

## 4. 集成层功能

### 4.1 客户身份同步
- 已登录用户在控制台点“联系客服”,挂件使用 HMAC 签名身份(Chatwoot `identifier_hash`),无需重复输入,也防止冒充。
- 同步到客服系统的属性:用户名、邮箱、余额**区间**(如 `<$5` / `$5~$50`)、最近充值时间、订单数、套餐。
- 不同步精确余额,不同步任何 Key。

### 4.2 客户 360 侧边栏
- 在 Chatwoot **Dashboard App**(坐席界面右侧内嵌页)里放 Panel 签名页面:余额、最近订单、用量、风险标记。
- 签名令牌短时有效,仅坐席侧可用。

### 4.3 通知中心(多出口)
| 事件 | 来源 |
|---|---|
| 充值到账 | `payment` 回调成功 |
| 余额不足 | 复用 `alerts` 检查任务 |
| 发货完成 / 失败 | `delivery` |
| 渠道故障、模型下线 | `channel` 健康检查 |
| 订阅到期 | `subscription` |

出口(可配置、可组合):Telegram 机器人、Discord(webhook 或机器人)、邮件、Slack / 飞书 / 钉钉 / 企微 webhook、通用 webhook。

规则:
- 每个事件只发一个渠道,按优先级降级(个人渠道 → 邮件)。
- 限频与合并(如余额不足 24 小时内只提醒一次)。
- 必须可退订:设置页按事件和渠道开关;机器人支持 `/stop`。
- 模板支持 en / zh-CN / ja,变量中不含密钥。
- 业务代码只发事件到事件总线,不直接调用任何渠道。

### 4.4 联系方式绑定
- **有账号用户**:在“通知设置”页生成一次性绑定码(10 分钟有效、绑定到该用户),发给机器人或点深链 `t.me/<bot>?start=<code>` 完成验证。绑定必须从已登录网页发起,防社工。
- **平台买家(闲鱼 / 淘宝等,无 Panel 账号)**:发货消息模板里附带“绑定码 / 机器人链接”,绑定后只能查询该订单,不授予账户权限。
- Discord 复用现有 OAuth(`OAuthIdentity` 中已有 Discord 用户 id)。

### 4.5 AI 机器人(带标注)
- 使用 Chatwoot Agent Bot:新会话先交给机器人,每条回复标注“AI 回复”。
- 模型走本站网关,使用**专用低额度 Key + 月度费用上限**。
- 知识范围仅限公开文档、价格页、接入文档、常见报错;**不接账户数据**。需要余额 / 订单时引导去控制台或转人工。
- 防护:提示词注入隔离、单会话回复轮数上限、命中“退款 / 封号 / 投诉”等关键词立即转人工并通知坐席。

### 4.6 Discord（二期已实现）
- 通知:机器人私信；出口优先级 Discord DM → Telegram → 邮件。
- 绑定:优先复用已登录的 Discord OAuth（一键写入 `t_contact_identity`）；否则绑定码 + `/start <code>`（Interactions 或 Bot Gateway DM）。
- 双向客服:Panel 进程内轻量中继，Discord DM ↔ Chatwoot API Inbox；映射表 `t_support_channel_thread`（migration v8）。
- Interactions URL:`POST /api/v1/support/discord/interactions`（Ed25519 验签）；Chatwoot 出站:`POST /api/v1/support/chatwoot/webhook`（可选 HMAC）。
- Developer Portal:开启 Message Content Intent；按需 Server Members；demo 模式不发信、不启 Gateway。

## 5. 数据与配置

新增迁移(纯增量):
- `contact_identity`:user_id 或 order_ref、渠道、external_id、verified_at、语言、是否同意通知。
- ~~`notification_template`~~:一期不建表,文案(en / zh-CN / ja)在代码 `templates.go` 中;可编辑模板放到后续期。
- `notification_log`:事件、目标、状态、重试次数,用于排查“为什么没收到”。

配置:
- 后台新增“客服与通知”设置页(风格与“在线支付”设置一致)。
- 客服后端地址与令牌、机器人 token、webhook 地址与签名密钥,**统一使用现有 `secretbox` 加密存储**,不进环境变量和日志。
- 演示模式(`pkg/demo` 只读)禁止发信。

## 6. 安全与合规

- Telegram 用 `secret_token` 请求头校验 webhook;Discord 校验 Ed25519 签名;入站邮件校验 HMAC。
- 所有入站接口过现有限流,按 external_id 去重防重放。
- 机器人 token 支持一键轮换,旧 webhook 立即失效。
- 聊天含个人信息:保留期可配(如 180 天后脱敏),支持导出与删除。
- Telegram / Discord 回调需要公网 HTTPS,自托管文档需写清配置步骤。

## 7. 分期

| 期 | 内容 |
|---|---|
| **一期** | “客服与通知”设置页;Chatwoot 对接(网页挂件 + 身份签名);客户属性同步;客户 360 侧边栏;充值到账 / 余额不足通知(Telegram + 邮件 + 通用 webhook);绑定流程 |
| **二期** | ~~Discord 通知与中继~~（已交付）;AI 机器人;发货消息绑定码;Slack / 飞书 / 钉钉 webhook 出口 |
| **三期** | 通知偏好页与通知日志页;数据保留期与导出;出站事件 webhook;Crisp 等其他适配器 |

每期都带后端单测和 Playwright;按 `docs/RELEASING.md` 发版,新迁移上线前先备份数据库,CHANGELOG 注明回滚只恢复程序、不恢复数据。

## 8. 待确认

- Chatwoot 是否与 Panel 同机部署(`deploy/install.sh` 是否内置可选 compose profile)。
- Discord 中继是否放在 Panel 进程内,还是单独的小服务。
- AI 机器人的月度费用上限默认值。
- 一期通知出口是否需要加 Discord。

## 9. 一期实现说明(0.7.0)

**迁移 v4(纯增量)**:`t_support_setting`、`t_contact_identity`、`t_contact_bind_code`、`t_notification_pref`、`t_notification_log`。上线前先备份数据库;回滚只恢复程序,不恢复数据。

**后台**:控制台 → 管理 → “客服与通知”(`/admin/support`)。密钥(Chatwoot API token、身份密钥、Bot token、webhook URL 与签名密钥)用 `secretbox` 加密,接口只返回掩码。

**接入 Chatwoot**
1. 在 Chatwoot 创建 Website 收件箱,把 Website token 填入;开启 Identity validation 并把 HMAC token 填入“身份验证密钥”(不填则访客保持匿名)。
2. 个人资料 → Access token 填入“API access token”,用于同步客户属性(只同步余额档位,不同步具体金额)。
3. Chatwoot → 设置 → 应用 → Dashboard Apps,新增一项,URL 用后台页面显示的“客户 360 Dashboard App”地址(含密钥,务必保密;可一键重新生成)。

**接入 Telegram**:用 @BotFather 创建机器人,填入 token,点“验证并设置 webhook”。Telegram 要求公网 HTTPS,公开地址不对时在“公开基础地址”里指定。用户在 设置 → 通知 点“绑定 Telegram”,把一次性绑定码(10 分钟有效,单次使用)发给机器人;机器人支持 `/stop`、`/resume`、`/help`。

**邮件**:使用面板已有的 SMTP 配置,Telegram 不可用时作为兜底。

**通用 webhook**:每个事件都会 POST JSON(含 `msg_type`/`content.text`,可直接用于飞书、钉钉、Slack 兼容入口),请求头 `X-AIPanel-Timestamp` 与 `X-AIPanel-Signature: sha256=hex(HMAC(secret, ts + "." + body))`。

**事件**:`topup_success`(充值到账)、`balance_low`(余额不足,每天最多一次);用户可按事件关闭;去重保存在 `t_notification_log`。

## 10. 二期实现说明（Discord + 调用问题通知）

**迁移 v8**:`t_support_channel_thread`（channel + external_thread_id 唯一）。回滚只恢复程序,不恢复线程映射数据。

**接入 Discord**
1. Discord Developer Portal 创建 Application / Bot,复制 Bot Token、Application Public Key(hex)、Application ID。
2. 管理 → 客服与通知 → Discord:启用、填 Token / Public Key,保存。
3. 将页面上的 Interactions URL 填回 Portal → Interactions Endpoint URL;按需开启 Message Content Intent 与 Bot Gateway(同进程收 DM)。
4. 中继:配置 Chatwoot API Inbox ID 与可选 Webhook Secret;把 Chatwoot webhook 指到页面上的 Chatwoot Webhook URL;打开「中继」开关。

**用户绑定**:设置 → 通知 → Discord。若账号已用 Discord OAuth 登录,可一键「用作通知联系人」;否则生成绑定码,在 Discord 执行 `/start <code>`。

**调用问题事件**(网关限频发布):`call_quota`、`call_unsupported`、`call_context`、`call_upstream`。模板 en/zh-CN/ja,不含 Key,带控制台深链。
