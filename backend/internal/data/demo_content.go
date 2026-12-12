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
		{Level: "warn", Source: "provider", Title: "Provider quota low: Google AI",
			Message: "google remaining 61200 / 800000 (7.7%) — daily quota will reset at 00:00 UTC", Delivered: true, CreatedAt: now.Add(-24*24*time.Hour - 2*time.Hour)},
		{Level: "critical", Source: "provider", Title: "Provider degraded: Anthropic",
			Message: "anthropic error rate 27.6% over the last hour (529 overloaded / 429). Routing mode failed over to OpenAI.", Delivered: true, CreatedAt: now.Truncate(24*time.Hour).AddDate(0, 0, -17).Add(14*time.Hour + 35*time.Minute)},
		{Level: "info", Source: "pool", Title: "Model pool budget replenished",
			Message: "Pool budget increased (Q4 budget top-up approved).", Delivered: true, CreatedAt: now.Add(-13 * 24 * time.Hour)},
		{Level: "warn", Source: "provider", Title: "Provider quota low: Moonshot",
			Message: fmt.Sprintf("moonshot remaining %d / %d (%.1f%%)", quota["moonshot"]-used["moonshot"], quota["moonshot"], pct("moonshot")), Delivered: true, CreatedAt: now.Add(-2 * time.Hour)},
	}
	if eve, ok := users["eve"]; ok {
		if a := accts[eve.ID]; a != nil {
			ev = append(ev, AlertEvent{Level: "warn", Source: "employee", Title: "Employee quota low: eve",
				Message: fmt.Sprintf("eve remaining $%.2f (threshold $5.00)", a.balance), Delivered: true, CreatedAt: now.Add(-95 * time.Minute)})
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
		{Platform: "taobao", Name: "Taobao", AppKey: "demo-app-key-0001", WebhookURL: "https://demo.ai.dtok.io/api/v1/webhooks/taobao",
			DeliveryTemplate: "Your API key: {api_key}\nAPI base: {api_base}", AutoCreateUser: true, AutoDelivery: true, Enabled: true, CreatedAt: ago(33, 0), UpdatedAt: ago(5, 0)},
		{Platform: "xianyu", Name: "Xianyu", AppKey: "demo-app-key-0002", WebhookURL: "https://demo.ai.dtok.io/api/v1/webhooks/xianyu",
			DeliveryTemplate: "Your API key: {api_key}\nAPI base: {api_base}", AutoCreateUser: true, AutoDelivery: false, Enabled: true, CreatedAt: ago(30, 0), UpdatedAt: ago(9, 0)},
	}
	mkSKU := func(platform, sku, name, desc string, price float64, tokens int64, days, sort int) ProductSKU {
		return ProductSKU{Platform: platform, SKU: sku, Name: name, Description: desc, Category: "addon", PriceCNY: price,
			Badge: "", SortOrder: sort, QuotaType: "tokens", QuotaTokens: tokens, ValidityDays: days, Enabled: true,
			CreatedAt: ago(33, 0), UpdatedAt: ago(5, 0)}
	}
	c.skus = []ProductSKU{
		mkSKU("taobao", "api-starter-5m", "API Starter · 5M tokens", "5M tokens, all chat models, 30 days", 29, 5_000_000, 30, 10),
		mkSKU("taobao", "api-team-50m", "API Team · 50M tokens", "50M tokens with priority routing", 199, 50_000_000, 30, 20),
		mkSKU("taobao", "api-pro-200m", "API Pro · 200M tokens", "200M tokens, dedicated rate limit", 699, 200_000_000, 60, 30),
		mkSKU("xianyu", "api-starter-5m", "API Starter · 5M tokens", "5M tokens, all chat models, 30 days", 25, 5_000_000, 30, 10),
		mkSKU("xianyu", "api-team-50m", "API Team · 50M tokens", "50M tokens with priority routing", 179, 50_000_000, 30, 20),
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
		{29, 3, RechargePlatform, "gpt-plus-month", 1, "demo", "", "", "delivered", "", "Please activate on the account I registered with."},
		{27, 6, "taobao", "api-starter-5m", 1, "", "tb_lena_7", "lena.fischer@example.com", "delivered", "", ""},
		{25, 2, RechargePlatform, "codex-pack-500", 1, "alice", "", "", "delivered", "", ""},
		{22, 5, "xianyu", "api-team-50m", 1, "", "xy_marcus", "marcus.t@example.com", "delivered", "", "Need invoice if possible"},
		{20, 1, RechargePlatform, "gpt-pro-100", 1, "", "ravi_k", "ravi.k@example.com", "delivered", "", ""},
		{17, 4, "taobao", "api-team-50m", 2, "", "tb_sophie_22", "sophie.laurent@example.com", "delivered", "", ""},
		{15, 7, RechargePlatform, "grok-half", 1, "carol", "", "", "failed", "Account verification failed: email does not match the subscriber", ""},
		{13, 2, RechargePlatform, "gpt-plus-year", 1, "", "mia_w", "mia.wong@example.com", "delivered", "", "Annual plan please"},
		{11, 5, "taobao", "api-starter-5m", 3, "", "tb_oliver_3", "oliver.b@example.com", "delivered", "", ""},
		{9, 1, RechargePlatform, "codex-pack-250", 1, "demo", "", "", "delivered", "", ""},
		{7, 6, "xianyu", "api-starter-5m", 1, "", "xy_dana", "dana.r@example.com", "cancelled", "", "Changed my mind, sorry"},
		{6, 3, RechargePlatform, "gpt-pro-200", 1, "", "tomas_h", "tomas.h@example.com", "failed", "Upstream seat provisioning timed out (retried 2x)", ""},
		{5, 8, "taobao", "api-pro-200m", 1, "", "tb_jun_88", "jun.li@example.com", "delivered", "", "Company purchase"},
		{3, 2, RechargePlatform, "gpt-plus-month", 2, "demo", "", "", "processing", "", "Two seats please"},
		{2, 5, "xianyu", "api-team-50m", 1, "", "xy_ivan", "ivan.p@example.com", "processing", "", ""},
		{1, 4, RechargePlatform, "finished-account", 1, "bob", "", "", "pending", "", ""},
		{0, 9, RechargePlatform, "codex-pack-1000", 1, "", "noor_a", "noor.a@example.com", "pending", "", ""},
		{0, 3, "taobao", "api-starter-5m", 1, "", "tb_emma_5", "emma.s@example.com", "pending", "", ""},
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
		logs := []demoOrderLog{{"create", "pending", "Order received", created}}
		if p.platform != RechargePlatform {
			logs = []demoOrderLog{{"webhook", "success", "Webhook received from " + p.platform, created}}
		}
		switch p.status {
		case "delivered":
			dt := created.Add(time.Duration(6+rng.Intn(40)) * time.Minute)
			o.DeliveryTime = &dt
			o.UpdatedAt = dt
			if p.platform == RechargePlatform {
				o.DeliveryMethod = "manual"
				o.DeliveryContent = fmt.Sprintf("Order %s fulfilled. Activation details were sent to the buyer.", o.ExternalOrderID)
				logs = append(logs, demoOrderLog{"process", "success", "Fulfillment started by admin", created.Add(3 * time.Minute)},
					demoOrderLog{"deliver", "success", "Marked as delivered", dt})
			} else {
				o.DeliveryMethod = "auto"
				o.DeliveryContent = "API base: https://demo.ai.dtok.io/v1\nAPI key: sk-demo****…masked"
				logs = append(logs, demoOrderLog{"create_user", "success", "Buyer account created", created.Add(time.Minute)},
					demoOrderLog{"deliver", "success", "API key delivered via template", dt})
			}
		case "processing":
			o.UpdatedAt = created.Add(20 * time.Minute)
			logs = append(logs, demoOrderLog{"process", "success", "Fulfillment in progress", o.UpdatedAt})
		case "failed":
			o.FailReason, o.RetryCount = p.fail, 1+rng.Intn(3)
			o.UpdatedAt = created.Add(3 * time.Hour)
			logs = append(logs, demoOrderLog{"process", "success", "Fulfillment started", created.Add(10 * time.Minute)},
				demoOrderLog{"deliver", "failed", p.fail, o.UpdatedAt})
		case "cancelled":
			o.UpdatedAt = created.Add(45 * time.Minute)
			logs = append(logs, demoOrderLog{"cancel", "success", "Order cancelled", o.UpdatedAt})
		}
		c.orders = append(c.orders, demoOrder{order: o, logs: logs})
	}

	// ---- MCP servers ----
	mk := func(name, transport, cmd, args, url, env, desc string, enabled bool, days int) MCPServer {
		return MCPServer{Name: name, Transport: transport, Command: cmd, ArgsJSON: args, URL: url, EnvJSON: env,
			Description: desc, Enabled: enabled, CreatedAt: ago(days, 0), UpdatedAt: ago(days/2, 0)}
	}
	c.mcp = []MCPServer{
		mk("filesystem", "stdio", "npx", `["-y","@modelcontextprotocol/server-filesystem","/workspace"]`, "", `{}`, "Read/write project files inside the workspace sandbox", true, 28),
		mk("github", "stdio", "npx", `["-y","@modelcontextprotocol/server-github"]`, "", `{"GITHUB_PERSONAL_ACCESS_TOKEN":"${GITHUB_TOKEN}"}`, "Issues, pull requests and code search", true, 27),
		mk("postgres", "stdio", "npx", `["-y","@modelcontextprotocol/server-postgres","postgresql://readonly@db.internal:5432/analytics"]`, "", `{}`, "Read-only analytics database", true, 21),
		mk("playwright", "stdio", "npx", `["@playwright/mcp@latest","--headless"]`, "", `{}`, "Browser automation for UI checks", true, 16),
		mk("sentry", "http", "", `[]`, "https://mcp.sentry.dev/mcp", `{}`, "Error triage from Sentry", true, 12),
		mk("linear", "sse", "", `[]`, "https://mcp.linear.app/sse", `{}`, "Ticket lookup and updates", false, 9),
		mk("fetch", "stdio", "uvx", `["mcp-server-fetch"]`, "", `{}`, "HTTP fetch for docs and APIs", false, 25),
	}

	// ---- skills ----
	sk := func(name, content, tags string, enabled bool, days int) Skill {
		return Skill{Name: name, Content: content, TagsJSON: tags, Enabled: enabled, CreatedAt: ago(days, 0), UpdatedAt: ago(days/3, 0)}
	}
	c.skills = []Skill{
		sk("code-review", "Review diffs for bugs, security issues and clarity.\n- Lead with the highest-risk finding\n- Reference file and line\n- Suggest a concrete fix\n- Skip pure style nits unless they hide a bug", `["code","review"]`, true, 29),
		sk("api-design", "Design REST APIs with clear resources, consistent status codes and explicit versioning. Prefer idempotent writes and cursor pagination.", `["api","design"]`, true, 26),
		sk("sql-optimizer", "Given a slow query and its EXPLAIN output, propose index and rewrite options ordered by expected impact. Always note write-amplification trade-offs.", `["sql","performance"]`, true, 20),
		sk("incident-postmortem", "Produce a blameless postmortem: timeline, impact, root cause, contributing factors, what went well, action items with owners.", `["ops","docs"]`, true, 17),
		sk("test-writer", "Write table-driven unit tests that cover the happy path, boundary values and failure modes. Keep fixtures minimal.", `["testing","code"]`, true, 14),
		sk("release-notes", "Summarise merged PRs into user-facing release notes grouped by Added / Changed / Fixed. Link PR numbers.", `["docs"]`, false, 8),
	}

	// ---- prompts ----
	pr := func(name, body, vars string, enabled bool, days int) Prompt {
		return Prompt{Name: name, Body: body, VariablesJSON: vars, ToolScope: "all", Enabled: enabled, CreatedAt: ago(days, 0), UpdatedAt: ago(days/3, 0)}
	}
	c.prompts = []Prompt{
		pr("system-default", "You are a helpful engineering assistant for the ACME platform team. Be concise, show code when useful, and say when you are unsure.", `[]`, true, 30),
		pr("pr-summary", "Summarise this pull request for reviewers.\nTitle: {{title}}\nDiff:\n{{diff}}\nInclude: intent, risky areas, test coverage.", `["title","diff"]`, true, 24),
		pr("commit-message", "Write a Conventional Commit message for the following staged diff:\n{{diff}}", `["diff"]`, true, 22),
		pr("bug-triage", "Triage this bug report. Classify severity (S1-S4), likely component and suggest the first debugging step.\n\n{{report}}", `["report"]`, true, 15),
		pr("group-pricing-explainer", "Explain model group {{group}} pricing with multiplier {{multiplier}} to a finance stakeholder in three sentences.", `["group","multiplier"]`, true, 11),
		pr("customer-reply", "Draft a friendly, precise support reply in {{language}} to the message below.\n\n{{message}}", `["language","message"]`, false, 6),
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
		mkSess("Refactor billing service to use decimal", "manual", "claude-sonnet-4", "alice", 1, 3, []tt{
			{"user", "Our charge calculation uses float64. Can you outline a safe migration to a decimal type?"},
			{"assistant", "Yes. Introduce a Money type backed by integer micro-dollars, convert at the edges (API in/out), and migrate stored costs with a backfill job. Keep the old column until both paths agree for a week."},
			{"user", "What about rounding when applying the group multiplier?"},
			{"assistant", "Multiply in micro-dollars using integer math, round half-even once at the end, and add a property test asserting charge >= 0 and monotonic in tokens."},
		}),
		mkSess("Debug 429s from Moonshot", "request_log", "kimi-k2.5", "grace", 2, 6, []tt{
			{"user", "We see bursts of 429 on kimi-k2.5 around 09:00 UTC. What should we change?"},
			{"assistant", "Your Kimi key is at its per-minute limit. Add a second key to the pool, lower its weight, and let routing mode fail over to deepseek-chat when 429s exceed 5% for a minute."},
		}),
		mkSess("Draft Q4 gateway rollout plan", "manual", "gpt-4o", "demo", 4, 2, []tt{
			{"user", "Draft a rollout plan to move all teams onto the shared gateway by end of quarter."},
			{"assistant", "Phase 1: pilot with platform team (week 1-2). Phase 2: issue per-person keys and set billing rates by cost center (week 3-4). Phase 3: retire direct provider keys and enable alerts (week 5-6)."},
			{"user", "Add a risk section."},
			{"assistant", "Risks: single-provider outage (mitigate with routing failover), quota exhaustion (alert thresholds), key leakage (per-key rotation, allowed-model lists)."},
		}),
		mkSess("Explain this stack trace", "request_log", "deepseek-chat", "dave", 5, 9, []tt{
			{"user", "panic: runtime error: index out of range [3] with length 3 — in parseHeaders. Why?"},
			{"assistant", "parseHeaders reads parts[3] after splitting on ':' but a header without a value yields only three parts. Guard with len(parts) > 3 or use strings.SplitN(line, \":\", 2)."},
		}),
		mkSess("Cursor rules for the monorepo", "import", "claude-sonnet-4", "bob", 8, 1, []tt{
			{"user", "Write Cursor rules for a Go + React monorepo."},
			{"assistant", "Rules: prefer small packages with explicit interfaces; never edit generated code; run `make test` before proposing a patch; keep UI strings in locale files."},
			{"user", "Add one about migrations."},
			{"assistant", "Never edit an applied migration; add a new numbered file and make it idempotent."},
		}),
		mkSess("Migrate cron jobs to scheduled workers", "manual", "gemini-2.0-flash", "frank", 12, 4, []tt{
			{"user", "We have 14 crontab entries. How do we migrate them safely?"},
			{"assistant", "Inventory them with owners, wrap each in an idempotent job, run old and new in shadow mode for a week comparing outputs, then cut over one by one."},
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
		sub("alice", "claude", "Need a Claude Team seat for the platform migration work.", "pending", "", 1),
		sub("demo", "claude", "Evaluating Claude for our docs pipeline.", "pending", "", 2),
		sub("eve", "chatgpt", "ChatGPT Plus for research notes.", "pending", "", 3),
		sub("bob", "chatgpt", "Team seat for the data squad.", "approved", "Approved — seat assigned, invite sent.", 6),
		sub("carol", "claude", "Pro seat for long-context document analysis.", "approved", "Approved for Q4.", 11),
		sub("dave", "other", "Cursor Business seat.", "rejected", "Already covered by gateway keys — use your Cursor key instead.", 14),
		sub("grace", "other", "Perplexity Pro for market research.", "approved", "Approved, billed to the research cost center.", 18),
		sub("frank", "claude", "Claude seat (no longer needed).", "cancelled", "", 23),
	}
	_ = keyIDs
	return c
}
