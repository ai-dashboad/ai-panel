package data

import (
	"fmt"
	"math/rand"
	"time"

	"gorm.io/gorm"
)

// demoPlatforms are the extra delivery platforms (and their SKUs) owned by the
// demo seed; they are deleted + recreated on every reset.
var demoPlatforms = []string{"taobao", "xianyu"}

type demoOrderLog struct {
	action, status, message string
	at                      time.Time
}

type demoOrder struct {
	order ExternalOrder
	logs  []demoOrderLog
}

type demoSession struct {
	sess  Session
	turns []SessionTurn
}

type demoContent struct {
	platforms []PlatformConfig
	skus      []ProductSKU
	orders    []demoOrder
	mcp       []MCPServer
	skills    []Skill
	prompts   []Prompt
	sessions  []demoSession
	subs      []SubscriptionRequest
}

func (c *demoContent) write(tx *gorm.DB) error {
	if len(c.platforms) > 0 {
		if err := tx.Create(&c.platforms).Error; err != nil {
			return err
		}
	}
	if len(c.skus) > 0 {
		if err := tx.Create(&c.skus).Error; err != nil {
			return err
		}
	}
	for i := range c.orders {
		o := &c.orders[i]
		if err := tx.Create(&o.order).Error; err != nil {
			return err
		}
		for _, l := range o.logs {
			if err := tx.Create(&DeliveryLog{OrderID: o.order.ID, Action: l.action, Status: l.status, Message: l.message, CreatedAt: l.at}).Error; err != nil {
				return err
			}
		}
	}
	if len(c.mcp) > 0 {
		if err := tx.Create(&c.mcp).Error; err != nil {
			return err
		}
	}
	if len(c.skills) > 0 {
		if err := tx.Create(&c.skills).Error; err != nil {
			return err
		}
	}
	if len(c.prompts) > 0 {
		if err := tx.Create(&c.prompts).Error; err != nil {
			return err
		}
	}
	for i := range c.sessions {
		s := &c.sessions[i]
		if err := tx.Create(&s.sess).Error; err != nil {
			return err
		}
		for j := range s.turns {
			s.turns[j].SessionID = s.sess.ID
		}
		if err := tx.Create(&s.turns).Error; err != nil {
			return err
		}
	}
	if len(c.subs) > 0 {
		if err := tx.Create(&c.subs).Error; err != nil {
			return err
		}
	}
	return nil
}

func demoAlertEvents(now time.Time, accts map[int64]*demoAcct, users map[string]DemoUserDef, quota, used map[string]int64) []AlertEvent {
	pct := func(code string) float64 {
		if quota[code] <= 0 {
			return 100
		}
		return float64(quota[code]-used[code]) * 100 / float64(quota[code])
	}
	ev := []AlertEvent{
		{Level: "warn", Source: "provider", Title: "上游额度不足：Google AI",
			Message: "google 剩余 61200 / 800000（7.7%），日配额将于 00:00 UTC 重置", Delivered: true, CreatedAt: now.Add(-24*24*time.Hour - 2*time.Hour)},
		{Level: "critical", Source: "provider", Title: "上游降级：Anthropic",
			Message: "anthropic 近 1 小时错误率 27.6%（529 overloaded / 429），已自动切换至 OpenAI。", Delivered: true, CreatedAt: now.Truncate(24*time.Hour).AddDate(0, 0, -17).Add(14*time.Hour + 35*time.Minute)},
		{Level: "info", Source: "pool", Title: "模型池预算已补充",
			Message: "Q4 预算追加已批准，模型池额度已更新。", Delivered: true, CreatedAt: now.Add(-13 * 24 * time.Hour)},
		{Level: "warn", Source: "provider", Title: "上游额度不足：Moonshot",
			Message: fmt.Sprintf("moonshot 剩余 %d / %d（%.1f%%）", quota["moonshot"]-used["moonshot"], quota["moonshot"], pct("moonshot")), Delivered: true, CreatedAt: now.Add(-2 * time.Hour)},
	}
	if u, ok := users["xiaoyu"]; ok {
		if a := accts[u.ID]; a != nil {
			ev = append(ev, AlertEvent{Level: "warn", Source: "employee", Title: "员工额度不足：张小雨",
				Message: fmt.Sprintf("xiaoyu 剩余 $%.2f（阈值 $5.00）", a.balance), Delivered: true, CreatedAt: now.Add(-95 * time.Minute)})
		}
	}
	return ev
}

func buildDemoContent(db *gorm.DB, now time.Time, rng *rand.Rand, users map[string]DemoUserDef, keyIDs map[string]string) *demoContent {
	c := &demoContent{}
	ago := func(days int, hours int) time.Time {
		return now.Add(-time.Duration(days)*24*time.Hour - time.Duration(hours)*time.Hour)
	}

	// ---- platforms + SKUs ----
	c.platforms = []PlatformConfig{
		{Platform: "taobao", Name: "淘宝店铺", AppKey: "tb278401938", WebhookURL: "https://demo.ai.dtok.io/api/v1/webhooks/taobao",
			DeliveryTemplate: "您的 API Key：{api_key}\n接口地址：{api_base}", AutoCreateUser: true, AutoDelivery: true, Enabled: true, CreatedAt: ago(33, 0), UpdatedAt: ago(5, 0)},
		{Platform: "xianyu", Name: "闲鱼店铺", AppKey: "xy918273645", WebhookURL: "https://demo.ai.dtok.io/api/v1/webhooks/xianyu",
			DeliveryTemplate: "您的 API Key：{api_key}\n接口地址：{api_base}", AutoCreateUser: true, AutoDelivery: false, Enabled: true, CreatedAt: ago(30, 0), UpdatedAt: ago(9, 0)},
	}
	mkSKU := func(platform, sku, name, desc string, price float64, tokens int64, days, sort int) ProductSKU {
		return ProductSKU{Platform: platform, SKU: sku, Name: name, Description: desc, Category: "addon", PriceCNY: price,
			Badge: "", SortOrder: sort, QuotaType: "tokens", QuotaTokens: tokens, ValidityDays: days, Enabled: true,
			CreatedAt: ago(33, 0), UpdatedAt: ago(5, 0)}
	}
	c.skus = []ProductSKU{
		mkSKU("taobao", "api-starter-5m", "入门包 · 500 万 Tokens", "全模型可用，有效期 30 天", 29, 5_000_000, 30, 10),
		mkSKU("taobao", "api-team-50m", "团队包 · 5000 万 Tokens", "优先路由，有效期 30 天", 199, 50_000_000, 30, 20),
		mkSKU("taobao", "api-pro-200m", "专业包 · 2 亿 Tokens", "独立限流，有效期 60 天", 699, 200_000_000, 60, 30),
		mkSKU("xianyu", "api-starter-5m", "入门包 · 500 万 Tokens", "全模型可用，有效期 30 天", 25, 5_000_000, 30, 10),
		mkSKU("xianyu", "api-team-50m", "团队包 · 5000 万 Tokens", "优先路由，有效期 30 天", 179, 50_000_000, 30, 20),
	}

	// ---- orders ----
	var recharge []ProductSKU
	_ = db.Where("platform = ? AND enabled = ?", RechargePlatform, true).Order("sort_order asc, id asc").Find(&recharge).Error
	findSKU := func(code string, fallback int) *ProductSKU {
		for i := range recharge {
			if recharge[i].SKU == code {
				return &recharge[i]
			}
		}
		if len(recharge) == 0 {
			return nil
		}
		return &recharge[fallback%len(recharge)]
	}
	uid := func(name string) *int64 {
		u := users[name].ID
		return &u
	}
	type plan struct {
		days, hour int
		platform   string
		sku        string
		qty        int
		user       string // seeded user (empty = external buyer)
		nick       string
		email      string
		status     string
		fail       string
		msg        string
	}
	plans := []plan{
		{29, 3, RechargePlatform, "gpt-plus-month", 1, "demo", "", "", "delivered", "", "请帮我开通到注册邮箱。"},
		{27, 6, "taobao", "api-starter-5m", 1, "", "tb_小周同学", "zhou.xiaotong@163.com", "delivered", "", ""},
		{25, 2, RechargePlatform, "codex-pack-500", 1, "siyuan", "", "", "delivered", "", ""},
		{22, 5, "xianyu", "api-team-50m", 1, "", "xy_码农阿凯", "kai.ma@outlook.com", "delivered", "", "需要开票"},
		{20, 1, RechargePlatform, "gpt-pro-100", 1, "", "ravi_k", "ravi.kumar@gmail.com", "delivered", "", ""},
		{17, 4, "taobao", "api-team-50m", 2, "", "tb_南城夜雨", "nan.cheng@qq.com", "delivered", "", ""},
		{15, 7, RechargePlatform, "grok-half", 1, "yilin", "", "", "failed", "账号核验失败：邮箱与订阅人不一致", ""},
		{13, 2, RechargePlatform, "gpt-plus-year", 1, "", "mia_wong", "mia.wong@gmail.com", "delivered", "", "年付套餐"},
		{11, 5, "taobao", "api-starter-5m", 3, "", "tb_阿哲88", "zhe.liu@126.com", "delivered", "", ""},
		{9, 1, RechargePlatform, "codex-pack-250", 1, "demo", "", "", "delivered", "", ""},
		{7, 6, "xianyu", "api-starter-5m", 1, "", "xy_dana_s", "dana.song@gmail.com", "cancelled", "", "不需要了，抱歉"},
		{6, 3, RechargePlatform, "gpt-pro-200", 1, "", "tomas_h", "tomas.huang@outlook.com", "failed", "上游席位开通超时（已重试 2 次）", ""},
		{5, 8, "taobao", "api-pro-200m", 1, "", "tb_俊杰科技", "junjie.corp@aliyun.com", "delivered", "", "对公采购"},
		{3, 2, RechargePlatform, "gpt-plus-month", 2, "demo", "", "", "processing", "", "两个人的席位"},
		{2, 5, "xianyu", "api-team-50m", 1, "", "xy_ivan_c", "ivan.chen@gmail.com", "processing", "", ""},
		{1, 4, RechargePlatform, "finished-account", 1, "minghao", "", "", "pending", "", ""},
		{0, 9, RechargePlatform, "codex-pack-1000", 1, "", "noor_a", "noor.ahmed@gmail.com", "pending", "", ""},
		{0, 3, "taobao", "api-starter-5m", 1, "", "tb_小鱼干", "yugan.xu@qq.com", "pending", "", ""},
	}
	skuPrice := map[string]float64{}
	for _, s := range c.skus {
		skuPrice[s.Platform+"|"+s.SKU] = s.PriceCNY
	}
	for i, p := range plans {
		created := ago(p.days, 0).Truncate(24 * time.Hour).Add(time.Duration(p.hour)*time.Hour + time.Duration(rng.Intn(50))*time.Minute)
		if created.After(now) {
			created = now.Add(-time.Duration(5+i) * time.Minute)
		}
		var price float64
		code := p.sku
		raw := ""
		if p.platform == RechargePlatform {
			s := findSKU(p.sku, i)
			if s == nil {
				continue
			}
			price, code = s.PriceCNY, s.SKU
			raw = fmt.Sprintf(`{"skuName":%q,"category":%q,"badge":%q}`, s.Name, s.Category, s.Badge)
		} else {
			price = skuPrice[p.platform+"|"+p.sku]
		}
		o := ExternalOrder{
			Platform: p.platform, SKU: code, Quantity: p.qty, Amount: round(price*float64(p.qty), 2),
			Status: p.status, BuyerMessage: p.msg, RawJSON: raw, CreatedAt: created, UpdatedAt: created,
		}
		switch p.platform {
		case RechargePlatform:
			o.ExternalOrderID = fmt.Sprintf("RC-%08X", 0xA1000000+uint32(rng.Intn(0xFFFFFF)))
		case "taobao":
			o.ExternalOrderID = fmt.Sprintf("TB%014d", 20260000000000+int64(rng.Intn(99999999)))
			o.ExternalItemID = "item-" + code
		default:
			o.ExternalOrderID = fmt.Sprintf("XY%012d", 880000000000+int64(rng.Intn(99999999)))
			o.ExternalItemID = "item-" + code
		}
		if p.user != "" {
			u := users[p.user]
			o.UserID = uid(p.user)
			o.BuyerNick, o.BuyerEmail = u.Username, u.Email
		} else {
			o.BuyerNick, o.BuyerEmail = p.nick, p.email
		}
		logs := []demoOrderLog{{"create", "pending", "订单已创建", created}}
		if p.platform != RechargePlatform {
			logs = []demoOrderLog{{"webhook", "success", "收到 " + p.platform + " 回调", created}}
		}
		switch p.status {
		case "delivered":
			dt := created.Add(time.Duration(6+rng.Intn(40)) * time.Minute)
			o.DeliveryTime = &dt
			o.UpdatedAt = dt
			if p.platform == RechargePlatform {
				o.DeliveryMethod = "manual"
				o.DeliveryContent = fmt.Sprintf("订单 %s 已履约，开通信息已发送给买家。", o.ExternalOrderID)
				logs = append(logs, demoOrderLog{"process", "success", "管理员开始履约", created.Add(3 * time.Minute)},
					demoOrderLog{"deliver", "success", "已标记发货", dt})
			} else {
				o.DeliveryMethod = "auto"
				o.DeliveryContent = "接口地址：https://demo.ai.dtok.io/v1\nAPI Key：sk-****…（已脱敏）"
				logs = append(logs, demoOrderLog{"create_user", "success", "已创建买家账号", created.Add(time.Minute)},
					demoOrderLog{"deliver", "success", "已按模板下发 API Key", dt})
			}
		case "processing":
			o.UpdatedAt = created.Add(20 * time.Minute)
			logs = append(logs, demoOrderLog{"process", "success", "履约处理中", o.UpdatedAt})
		case "failed":
			o.FailReason, o.RetryCount = p.fail, 1+rng.Intn(3)
			o.UpdatedAt = created.Add(3 * time.Hour)
			logs = append(logs, demoOrderLog{"process", "success", "开始履约", created.Add(10 * time.Minute)},
				demoOrderLog{"deliver", "failed", p.fail, o.UpdatedAt})
		case "cancelled":
			o.UpdatedAt = created.Add(45 * time.Minute)
			logs = append(logs, demoOrderLog{"cancel", "success", "订单已取消", o.UpdatedAt})
		}
		c.orders = append(c.orders, demoOrder{order: o, logs: logs})
	}

	// ---- MCP servers ----
	mk := func(name, transport, cmd, args, url, env, desc string, enabled bool, days int) MCPServer {
		return MCPServer{Name: name, Transport: transport, Command: cmd, ArgsJSON: args, URL: url, EnvJSON: env,
			Description: desc, Enabled: enabled, CreatedAt: ago(days, 0), UpdatedAt: ago(days/2, 0)}
	}
	c.mcp = []MCPServer{
		mk("filesystem", "stdio", "npx", `["-y","@modelcontextprotocol/server-filesystem","/workspace"]`, "", `{}`, "工作区沙箱内读写项目文件", true, 28),
		mk("github", "stdio", "npx", `["-y","@modelcontextprotocol/server-github"]`, "", `{"GITHUB_PERSONAL_ACCESS_TOKEN":"${GITHUB_TOKEN}"}`, "Issues / PR / 代码搜索", true, 27),
		mk("postgres", "stdio", "npx", `["-y","@modelcontextprotocol/server-postgres","postgresql://readonly@db.lumenlab.internal:5432/analytics"]`, "", `{}`, "只读分析库", true, 21),
		mk("playwright", "stdio", "npx", `["@playwright/mcp@latest","--headless"]`, "", `{}`, "UI 回归与截图检查", true, 16),
		mk("sentry", "http", "", `[]`, "https://mcp.sentry.dev/mcp", `{}`, "Sentry 错误排查", true, 12),
		mk("feishu", "sse", "", `[]`, "https://mcp.feishu.cn/sse", `{}`, "飞书文档与群消息（已停用）", false, 9),
		mk("fetch", "stdio", "uvx", `["mcp-server-fetch"]`, "", `{}`, "拉取外部文档与 API", false, 25),
	}

	// ---- skills ----
	sk := func(name, content, tags string, enabled bool, days int) Skill {
		return Skill{Name: name, Content: content, TagsJSON: tags, Enabled: enabled, CreatedAt: ago(days, 0), UpdatedAt: ago(days/3, 0)}
	}
	c.skills = []Skill{
		sk("code-review", "审查 diff 的正确性、安全与可读性。\n- 先说最高风险点\n- 标明文件与行号\n- 给出可落地的改法\n- 纯风格问题除非掩盖缺陷否则跳过", `["code","review"]`, true, 29),
		sk("api-design", "设计 REST API：资源清晰、状态码一致、显式版本。写操作优先幂等，列表用游标分页。", `["api","design"]`, true, 26),
		sk("sql-optimizer", "根据慢查询与 EXPLAIN，按预期收益排序给出索引与改写方案，并注明写放大代价。", `["sql","performance"]`, true, 20),
		sk("incident-postmortem", "写无指责复盘：时间线、影响、根因、促成因素、做得好的地方、带负责人的行动项。", `["ops","docs"]`, true, 17),
		sk("test-writer", "写表驱动单测：覆盖正常路径、边界值与失败模式，fixture 尽量精简。", `["testing","code"]`, true, 14),
		sk("release-notes", "把已合并 PR 整理成面向用户的发布说明，按 Added / Changed / Fixed 分组并附 PR 号。", `["docs"]`, false, 8),
	}

	// ---- prompts ----
	pr := func(name, body, vars string, enabled bool, days int) Prompt {
		return Prompt{Name: name, Body: body, VariablesJSON: vars, ToolScope: "all", Enabled: enabled, CreatedAt: ago(days, 0), UpdatedAt: ago(days/3, 0)}
	}
	c.prompts = []Prompt{
		pr("system-default", "你是 LumenLab 平台组的工程助手。回答简洁，必要时给代码，不确定时直接说明。", `[]`, true, 30),
		pr("pr-summary", "为评审者总结此 PR。\n标题：{{title}}\nDiff：\n{{diff}}\n请包含：意图、风险点、测试覆盖。", `["title","diff"]`, true, 24),
		pr("commit-message", "根据以下暂存 diff 写一条 Conventional Commit 信息：\n{{diff}}", `["diff"]`, true, 22),
		pr("bug-triage", "分流此缺陷报告：判定严重级别（S1-S4）、可能组件，并给出第一步排查建议。\n\n{{report}}", `["report"]`, true, 15),
		pr("group-pricing-explainer", "用三句话向财务说明模型组 {{group}} 的倍率 {{multiplier}} 计价方式。", `["group","multiplier"]`, true, 11),
		pr("customer-reply", "用 {{language}} 起草一封友好、准确的客服回复。\n\n{{message}}", `["language","message"]`, false, 6),
	}

	// ---- sessions ----
	type tt struct{ role, text string }
	mkSess := func(title, source, model, uname string, days, hours int, turns []tt) demoSession {
		at := ago(days, hours)
		s := demoSession{sess: Session{Title: title, Source: source, ModelID: model, UserID: users[uname].ID, MetaJSON: `{}`, CreatedAt: at, UpdatedAt: at.Add(time.Duration(len(turns)*3) * time.Minute)}}
		for i, t := range turns {
			s.turns = append(s.turns, SessionTurn{Role: t.role, Content: t.text, ToolsJSON: "", Seq: i + 1, CreatedAt: at.Add(time.Duration(i*2) * time.Minute)})
		}
		return s
	}
	c.sessions = []demoSession{
		mkSess("计费服务改用 decimal", "manual", "claude-sonnet-4", "siyuan", 1, 3, []tt{
			{"user", "现在扣费用 float64，怎么安全迁到 decimal？"},
			{"assistant", "引入以整数微分为单位的 Money 类型，在 API 边界做转换，再用回填任务迁移历史费用。新旧列并行一周，对账一致后再下线旧列。"},
			{"user", "组倍率怎么取整？"},
			{"assistant", "在微美元整数域里乘，最后一次银行家舍入；再加属性测试保证 charge≥0 且随 token 单调。"},
		}),
		mkSess("排查 Moonshot 429", "request_log", "kimi-k2.5", "meiling", 2, 6, []tt{
			{"user", "每天 UTC 09:00 左右 kimi-k2.5 会突发一串 429，怎么调？"},
			{"assistant", "当前 Kimi 密钥已触达分钟级限额。给池子加第二把 key 并降权，429 超过 1 分钟 5% 时切到 deepseek-chat。"},
		}),
		mkSess("Q4 网关切换方案", "manual", "gpt-4o", "demo", 4, 2, []tt{
			{"user", "草拟一份方案，本季度末前把各团队迁到共享网关。"},
			{"assistant", "阶段 1：平台组试点（第 1–2 周）。阶段 2：按人发 Key、按成本中心设倍率（第 3–4 周）。阶段 3：回收直连上游 Key，打开告警（第 5–6 周）。"},
			{"user", "补一节风险。"},
			{"assistant", "风险：单上游故障（路由 failover）、额度耗尽（阈值告警）、Key 泄露（按 Key 轮换 + 模型白名单）。"},
		}),
		mkSess("解释这段堆栈", "request_log", "deepseek-chat", "zhenting", 5, 9, []tt{
			{"user", "panic: runtime error: index out of range [3] with length 3 — 在 parseHeaders 里，为什么？"},
			{"assistant", "按 ':' 切分后读 parts[3]，但没有 value 的 header 只有三段。用 len(parts)>3 守卫，或改成 strings.SplitN(line, \":\", 2)。"},
		}),
		mkSess("Monorepo 的 Cursor 规则", "import", "claude-sonnet-4", "minghao", 8, 1, []tt{
			{"user", "给 Go + React monorepo 写几条 Cursor 规则。"},
			{"assistant", "小包 + 显式接口；不改生成代码；提补丁前跑 make test；UI 文案进 locale。"},
			{"user", "再加一条迁移相关的。"},
			{"assistant", "已应用的 migration 不许改；新增编号文件，并保证幂等。"},
		}),
		mkSess("Cron 迁到定时 Worker", "manual", "gemini-2.0-flash", "haoran", 12, 4, []tt{
			{"user", "现在有 14 条 crontab，怎么安全迁？"},
			{"assistant", "先按负责人盘点，每条包成幂等 Job，新旧并行影子跑一周对账，再逐条切流。"},
		}),
	}

	// ---- subscription requests ----
	rev := int64(1)
	sub := func(uname, service, note, status, adminNote string, days int) SubscriptionRequest {
		u := users[uname]
		at := ago(days, 2)
		r := SubscriptionRequest{UserID: u.ID, Username: u.Username, Email: u.Email, Service: service, Note: note, Status: status, AdminNote: adminNote, CreatedAt: at, UpdatedAt: at}
		if status == "approved" || status == "rejected" {
			rt := at.Add(5 * time.Hour)
			r.ReviewedBy, r.ReviewedAt, r.UpdatedAt = &rev, &rt, rt
		}
		return r
	}
	c.subs = []SubscriptionRequest{
		sub("siyuan", "claude", "平台迁移需要一个 Claude Team 席位。", "pending", "", 1),
		sub("demo", "claude", "评估 Claude 用于文档流水线。", "pending", "", 2),
		sub("xiaoyu", "chatgpt", "研究笔记用 ChatGPT Plus。", "pending", "", 3),
		sub("minghao", "chatgpt", "数据组团队席位。", "approved", "已批准，席位已分配并发送邀请。", 6),
		sub("yilin", "claude", "长上下文文档分析需要 Pro 席位。", "approved", "Q4 已批准。", 11),
		sub("zhenting", "other", "申请 Cursor Business。", "rejected", "网关 Key 已覆盖，请直接使用 Cursor Key。", 14),
		sub("meiling", "other", "市场调研需要 Perplexity Pro。", "approved", "已批准，计入研究成本中心。", 18),
		sub("haoran", "claude", "Claude 席位（已不需要）。", "cancelled", "", 23),
	}
	_ = keyIDs
	return c
}
