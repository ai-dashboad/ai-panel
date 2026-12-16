package data

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	mrand "math/rand"
	"sort"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// Demo mode (AI_PANEL_MODE=demo) seeds a polished, internally consistent
// dataset whose timestamps are relative to "now". ResetDemo is a FULL reseed:
// every demo table is wiped and rebuilt in one transaction, so drift never
// accumulates. In production mode none of this runs.

// demoTables are wiped on every reset (order irrelevant: no FK constraints).
var demoTables = []string{
	"t_request_log", "t_billing_record", "t_quota_ledger", "t_billing_account",
	"t_api_key", "t_alert_event", "t_provider_api_key", "t_mcp_server", "t_skill",
	"t_prompt", "t_session_turn", "t_session", "t_delivery_log", "t_external_order",
	"t_subscription_request", "t_user", "t_pool_account", "t_alert_config",
	// Written by the payments feature; wiped when present so a demo never keeps real settings.
	"t_payment_order", "t_payment_setting",
}

// DemoStats summarises what ResetDemo wrote (used by tests and logs).
type DemoStats struct {
	Users, Keys, Requests, BillingRecords, Errors int
	Orders, LedgerEntries, AlertEvents            int
	TotalCost, TotalBasis                         float64
	Oldest, Newest                                time.Time
}

// ApplyDemoModeSeed is called once at startup when demo mode is on.
func ApplyDemoModeSeed(db *gorm.DB) error {
	if !demo.Enabled() {
		return nil
	}
	stats, err := ResetDemo(db, time.Now(), time.Now().UnixNano())
	if err != nil {
		return err
	}
	log.Printf("demo: seeded %d users, %d keys, %d requests (%d errors), %d orders; spend $%.2f",
		stats.Users, stats.Keys, stats.Requests, stats.Errors, stats.Orders, stats.TotalCost)
	return nil
}

// StartDemoResetLoop re-seeds the demo every interval (no-op for interval <= 0).
func StartDemoResetLoop(db *gorm.DB, interval time.Duration) {
	if interval <= 0 {
		return
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for range t.C {
			if _, err := ResetDemo(db, time.Now(), time.Now().UnixNano()); err != nil {
				log.Printf("demo: periodic reset failed: %v", err)
				continue
			}
			log.Printf("demo: periodic reset done")
		}
	}()
}

func randomPasswordHash() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	h, _ := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(b)), bcrypt.MinCost)
	return string(h)
}

// ResetDemo wipes the demo tables and re-seeds them relative to `now`.
func ResetDemo(db *gorm.DB, now time.Time, seed int64) (*DemoStats, error) {
	now = now.UTC().Truncate(time.Second)
	rng := mrand.New(mrand.NewSource(seed))

	// Catalog (providers/models/groups/SKUs) is shared with production and idempotent.
	if err := EnsureCatalog(db); err != nil {
		return nil, fmt.Errorf("demo: catalog: %w", err)
	}
	if err := EnsureRechargeCatalog(db); err != nil {
		return nil, fmt.Errorf("demo: recharge catalog: %w", err)
	}

	// The catalog ships an unconfigured Azure template (BaseURL "YOUR_RESOURCE…"); it would
	// show up as a broken provider on a public demo, so hide it.
	if err := db.Model(&Provider{}).Where("provider_code = ?", "azure").Update("deleted", true).Error; err != nil {
		return nil, fmt.Errorf("demo: hide placeholder provider: %w", err)
	}

	models, err := loadDemoModels(db)
	if err != nil {
		return nil, err
	}

	// Users + keys definitions with deterministic IDs.
	userByName := map[string]DemoUserDef{}
	for _, u := range demoUsers {
		userByName[u.Username] = u
	}
	keyIDs := map[string]string{}
	for i, k := range demoKeys {
		// Match production key-id shape (12 hex chars), deterministic per username+name.
		sum := sha256.Sum256([]byte("demo-key|" + k.Username + "|" + k.Name))
		keyIDs[k.Username+"|"+k.Name] = hex.EncodeToString(sum[:6])
		_ = i
	}

	traffic := GenerateDemoTraffic(rng, now, models, keyIDs, userByName)
	if len(traffic.Requests) == 0 {
		return nil, fmt.Errorf("demo: generator produced no traffic")
	}

	stats := &DemoStats{Oldest: traffic.Requests[0].At, Newest: traffic.Requests[len(traffic.Requests)-1].At}

	// Per-user aggregates and cumulative spend timelines.
	type tl struct {
		at  []time.Time
		cum []float64
	}
	spent := map[int64]float64{}
	timelines := map[int64]*tl{}
	lastKeyUse := map[string]time.Time{}
	provTokens := map[string]int64{}
	provReqs := map[string]int64{}
	provTokens24h := map[string]int64{}
	provLast := map[string]time.Time{}
	var totalBasis float64
	cutoff24 := now.Add(-24 * time.Hour)
	for _, r := range traffic.Requests {
		lastKeyUse[r.KeyID] = r.At
		provReqs[r.Provider]++
		provTokens[r.Provider] += r.In + r.Out
		if r.At.After(cutoff24) {
			provTokens24h[r.Provider] += r.In + r.Out
		}
		provLast[r.Provider] = r.At
		stats.Requests++
		if !r.Success {
			stats.Errors++
			continue
		}
		stats.BillingRecords++
		spent[r.UserID] += r.Cost
		totalBasis += r.Basis
		stats.TotalCost += r.Cost
		t := timelines[r.UserID]
		if t == nil {
			t = &tl{}
			timelines[r.UserID] = t
		}
		t.at = append(t.at, r.At)
		t.cum = append(t.cum, spent[r.UserID])
	}
	stats.TotalBasis = totalBasis
	spentAt := func(uid int64, at time.Time) float64 {
		t := timelines[uid]
		if t == nil || len(t.at) == 0 {
			return 0
		}
		i := sort.Search(len(t.at), func(i int) bool { return t.at[i].After(at) })
		if i == 0 {
			return 0
		}
		return t.cum[i-1]
	}
	crossing := func(uid int64, threshold float64) (time.Time, bool) {
		t := timelines[uid]
		if t == nil {
			return time.Time{}, false
		}
		i := sort.Search(len(t.cum), func(i int) bool { return t.cum[i] >= threshold })
		if i >= len(t.cum) {
			return time.Time{}, false
		}
		return t.at[i], true
	}

	// ---- quota plan: grants, ledger, balances ----
	type ledgerEv struct {
		at     time.Time
		kind   string
		uid    int64
		amount float64
		note   string
	}
	var events []ledgerEv
	accts := map[int64]*demoAcct{}
	ceil := func(v, step float64) float64 {
		n := float64(int64(v / step))
		if n*step < v {
			n++
		}
		return n * step
	}
	var allocatedNet float64
	for _, u := range demoUsers {
		a := &demoAcct{rate: u.Rate, spent: round(spent[u.ID], 6)}
		accts[u.ID] = a
		if u.Role == "admin" && u.ID == 1 {
			continue // bootstrap admin holds no quota
		}
		sp := spent[u.ID]
		created := now.Add(-time.Duration(u.CreatedDays) * 24 * time.Hour).Add(-3 * time.Hour)
		var granted, revoke float64
		switch {
		case u.LowBalance:
			granted = ceil(sp, 5)
			if granted-sp < 0.8 {
				granted += 5
			}
		case u.EndDay > 0:
			granted = ceil(sp+10, 25)
		default:
			granted = ceil(sp+u.Remaining+u.Reclaim, 25)
		}
		if u.Reclaim > 0 {
			revoke = u.Reclaim
		}
		first := ceil(granted*0.55, 25)
		note1 := "入职额度"
		if first >= granted {
			first = granted
		}
		events = append(events, ledgerEv{created, "allocate", u.ID, first, note1})
		if granted > first {
			if at, ok := crossing(u.ID, first*0.75); ok {
				events = append(events, ledgerEv{at.Add(15 * time.Minute), "allocate", u.ID, granted - first, "用量达 75%，追加额度"})
			} else {
				events[len(events)-1].amount = granted // never crossed: single grant
			}
		}
		if revoke > 0 {
			events = append(events, ledgerEv{now.Add(-time.Duration(u.ReclaimDay) * 24 * time.Hour).Add(-90 * time.Minute), "revoke", u.ID, -revoke, u.ReclaimNote})
		}
		if u.EndDay > 0 {
			left := granted - sp
			events = append(events, ledgerEv{now.Add(-time.Duration(u.EndDay) * 24 * time.Hour).Add(-30 * time.Minute), "revoke", u.ID, -left, "员工离职：回收剩余额度"})
			revoke = left
		}
		a.granted = granted
		a.balance = granted - revoke - sp
		allocatedNet += granted - revoke
	}
	poolBudget := ceil(allocatedNet+2000, 500)
	part1 := ceil(poolBudget*0.6, 500)
	events = append(events,
		ledgerEv{now.Add(-33 * 24 * time.Hour), "pool_topup", 0, part1, "模型池初始预算"},
		ledgerEv{now.Add(-13 * 24 * time.Hour), "pool_topup", 0, poolBudget - part1, "Q4 预算追加（已审批）"},
	)
	sort.SliceStable(events, func(i, j int) bool { return events[i].at.Before(events[j].at) })

	var ledger []QuotaLedger
	{
		bal := map[int64]float64{}
		var pBudget, pAlloc float64
		for _, e := range events {
			row := QuotaLedger{Kind: e.kind, UserID: e.uid, AdminID: 1, Amount: round(e.amount, 2), Note: e.note, CreatedAt: e.at}
			if e.kind == "pool_topup" {
				pBudget += e.amount
				row.BalanceAfter = round(pBudget-pAlloc, 2)
			} else {
				bal[e.uid] += e.amount
				pAlloc += e.amount
				row.BalanceAfter = round(bal[e.uid]-spentAt(e.uid, e.at), 2)
			}
			ledger = append(ledger, row)
		}
	}
	stats.LedgerEntries = len(ledger)

	// ---- build rows ----
	pwHash, _ := bcrypt.GenerateFromPassword([]byte(demo.Password), bcrypt.DefaultCost)
	lockedHash := randomPasswordHash()

	var users []User
	var accounts []BillingAccount
	for _, u := range demoUsers {
		hash := lockedHash
		if u.Username == demo.Username {
			hash = string(pwHash)
		}
		created := now.Add(-time.Duration(u.CreatedDays) * 24 * time.Hour)
		users = append(users, User{
			ID: u.ID, Username: u.Username, Email: u.Email, PasswordHash: hash, DisplayName: u.DisplayName,
			Role: u.Role, Language: "zh-CN", Timezone: "Asia/Shanghai", Status: u.Status, CreatedAt: created, UpdatedAt: created,
		})
		a := accts[u.ID]
		accounts = append(accounts, BillingAccount{
			UserID: u.ID, Balance: round(a.balance, 6), TotalGranted: round(a.granted, 2),
			TotalSpent: round(a.spent, 6), BillingRate: u.Rate, Currency: "USD", UpdatedAt: now,
		})
	}
	stats.Users = len(users)

	var apiKeys []APIKey
	for i, k := range demoKeys {
		u := userByName[k.Username]
		kid := keyIDs[k.Username+"|"+k.Name]
		// Random hash: no real secret exists (display-only). Prefix matches live panel shape.
		hb := make([]byte, 32)
		_, _ = rand.Read(hb)
		sum := sha256.Sum256(hb)
		tail := hex.EncodeToString(sum[len(sum)-2:])
		createdAt := now.Add(-time.Duration(k.FirstDay) * 24 * time.Hour).Add(time.Duration(-i) * time.Minute)
		if k.FirstDay >= demoDays {
			createdAt = now.Add(-time.Duration(demoDays+2) * 24 * time.Hour)
		}
		lu := lastKeyUse[kid]
		var last *time.Time
		if !lu.IsZero() {
			last = &lu
		}
		status := 1
		if k.Disabled {
			status = 0
		}
		apiKeys = append(apiKeys, APIKey{
			UserID: u.ID, KeyID: kid, KeyHash: hex.EncodeToString(sum[:]),
			KeyPrefix: "sk-" + kid[:4] + "..." + tail, Name: k.Name, Description: k.Description,
			Status: status, AllowedModelsJSON: "[]", LastUsedAt: last, CreatedAt: createdAt, UpdatedAt: createdAt,
		})
	}
	stats.Keys = len(apiKeys)

	reqLogs := make([]RequestLog, 0, len(traffic.Requests))
	bills := make([]BillingRecord, 0, stats.BillingRecords)
	for _, r := range traffic.Requests {
		reqLogs = append(reqLogs, RequestLog{
			RequestID: r.RequestID, UserID: r.UserID, APIKeyID: r.KeyID, ModelID: r.Model, ProviderCode: r.Provider,
			Mode: r.Mode, StatusCode: r.Status, Success: r.Success, LatencyMs: r.LatencyMs,
			InputTokens: r.In, OutputTokens: r.Out, ErrorMessage: r.Err, CreatedAt: r.At,
		})
		if r.Success {
			bills = append(bills, BillingRecord{
				UserID: r.UserID, APIKeyID: r.KeyID, ModelID: r.Model, ProviderCode: r.Provider,
				InputTokens: r.In, OutputTokens: r.Out, Cost: r.Cost, CostBasis: r.Basis,
				BillingRate: r.Rate, RequestID: r.RequestID, CreatedAt: r.At,
			})
		}
	}

	pool := PoolAccount{ID: 1, TotalBudget: poolBudget, Allocated: round(allocatedNet, 2), Consumed: round(totalBasis, 2), Currency: "USD", UpdatedAt: now}

	// Provider upstream key pool.
	var providers []Provider
	if err := db.Where("deleted = ?", false).Find(&providers).Error; err != nil {
		return nil, err
	}
	provByCode := map[string]Provider{}
	for _, p := range providers {
		provByCode[p.ProviderCode] = p
	}
	type chDef struct {
		code, name, prefix string
		share              float64
		ratio              float64 // used/quota target
		status             string
		enabled            bool
		weight, rpm        int
	}
	channels := []chDef{
		{"anthropic", "Anthropic · 主线 A", "sk-ant-api03-****7f2a", 0.65, 0.42, "active", true, 100, 200},
		{"anthropic", "Anthropic · 备用 B", "sk-ant-api03-****c91e", 0.35, 0.42, "active", true, 60, 120},
		{"openai", "OpenAI · 生产", "sk-proj-****4b18", 0.7, 0.35, "active", true, 100, 300},
		{"openai", "OpenAI · 容灾", "sk-proj-****a0e3", 0.3, 0.35, "active", true, 40, 120},
		{"deepseek", "DeepSeek · 主账号", "sk-****91dd", 1, 0.22, "active", true, 100, 300},
		{"google", "Gemini · 共享池", "AIza****8c2f", 1, 0.12, "active", true, 100, 300},
		{"moonshot", "Kimi · 主账号", "sk-****e44b", 1, 0.93, "rate_limited", true, 100, 60},
		{"qwen", "通义千问 · DashScope", "sk-****2af1", 1, 0.3, "active", true, 100, 120},
		{"zhipu", "智谱 GLM · 主账号", "****b7c0", 1, 0.08, "active", true, 100, 120},
		{"openrouter", "OpenRouter · 备用（停用）", "sk-or-v1-****d03e", 1, 0, "disabled", false, 10, 60},
	}
	var provKeys []ProviderAPIKey
	used24ByCode := map[string]int64{}
	quotaByCode := map[string]int64{}
	for i, c := range channels {
		p, ok := provByCode[c.code]
		if !ok {
			continue
		}
		var quota, used int64
		if c.enabled && provTokens24h[c.code] > 0 {
			used = int64(float64(provTokens24h[c.code]) * c.share)
			if used < 1 {
				used = 1
			}
			quota = int64(ceil(float64(used)/c.ratio, 50000))
		} else if c.enabled {
			quota = 1_000_000
		}
		used24ByCode[c.code] += used
		quotaByCode[c.code] += quota
		var lastUsed *time.Time
		if c.enabled && !provLast[c.code].IsZero() {
			lu := provLast[c.code].Add(-time.Duration(i*7) * time.Second)
			lastUsed = &lu
		}
		created := now.Add(-time.Duration(34+i) * 24 * time.Hour)
		provKeys = append(provKeys, ProviderAPIKey{
			ProviderID: p.ID, KeyName: c.name, KeyPrefix: c.prefix, KeyCipher: "",
			Enabled: c.enabled, Weight: c.weight, RateLimitPerMinute: c.rpm,
			DailyQuota: quota, UsedQuotaToday: used,
			TotalRequests: int64(float64(provReqs[c.code]) * c.share), TotalTokens: int64(float64(provTokens[c.code]) * c.share),
			Status: c.status, LastUsedAt: lastUsed, CreatedAt: created, UpdatedAt: now,
		})
	}

	alertCfg := AlertConfig{
		ID: 1, Enabled: true, WebhookURL: "https://open.feishu.cn/open-apis/bot/v2/hook/8f3a2c1d-4e5b-6a7c-8d9e-0f1a2b3c4d5e",
		ProviderThreshold: 10, PoolThreshold: 500, EmployeeThreshold: 5, NotifyAdminsOnly: true,
		UpdatedAt: now,
	}
	checked, alertedAt := now.Add(-3*time.Minute), now.Add(-2*time.Hour)
	alertCfg.LastCheckedAt, alertCfg.LastAlertAt = &checked, &alertedAt

	events2 := demoAlertEvents(now, accts, userByName, quotaByCode, used24ByCode)
	stats.AlertEvents = len(events2)

	content := buildDemoContent(db, now, rng, userByName, keyIDs)
	stats.Orders = len(content.orders)

	// ---- write everything atomically ----
	err = db.Transaction(func(tx *gorm.DB) error {
		for _, t := range demoTables {
			if !tx.Migrator().HasTable(t) {
				continue
			}
			if err := tx.Exec("DELETE FROM " + t).Error; err != nil {
				return fmt.Errorf("wipe %s: %w", t, err)
			}
		}
		_ = tx.Exec("DELETE FROM t_product_sku WHERE platform IN ?", demoPlatforms).Error
		_ = tx.Exec("DELETE FROM t_platform_config WHERE platform IN ?", demoPlatforms).Error

		if err := tx.Create(&users).Error; err != nil {
			return err
		}
		if err := tx.Create(&accounts).Error; err != nil {
			return err
		}
		if err := tx.Create(&apiKeys).Error; err != nil {
			return err
		}
		if err := tx.Create(&pool).Error; err != nil {
			return err
		}
		if err := tx.Create(&ledger).Error; err != nil {
			return err
		}
		if err := tx.CreateInBatches(&reqLogs, 400).Error; err != nil {
			return err
		}
		if err := tx.CreateInBatches(&bills, 400).Error; err != nil {
			return err
		}
		if len(provKeys) > 0 {
			if err := tx.Create(&provKeys).Error; err != nil {
				return err
			}
		}
		if err := tx.Create(&alertCfg).Error; err != nil {
			return err
		}
		if len(events2) > 0 {
			if err := tx.Create(&events2).Error; err != nil {
				return err
			}
		}
		if err := content.write(tx); err != nil {
			return err
		}
		// Routing: show the gateway in routing mode with a failover chain.
		_ = tx.Model(&RoutingConfig{}).Where("id = 1").Updates(map[string]interface{}{
			"mode": "routing", "default_provider": "anthropic", "default_group_code": "claude-official",
			"failover_json": `["anthropic","openai","deepseek"]`, "updated_at": now,
		}).Error
		_ = enrichModelDescriptions(tx)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("demo: write: %w", err)
	}
	// Rows above carry explicit ids; keep PostgreSQL sequences ahead of them (no-op elsewhere).
	if err := ResetSequences(db); err != nil {
		return nil, fmt.Errorf("demo: %w", err)
	}
	return stats, nil
}

func loadDemoModels(db *gorm.DB) (map[string]DemoModelInfo, error) {
	var rows []Model
	if err := db.Where("deleted = ? AND enabled = ?", false, true).Find(&rows).Error; err != nil {
		return nil, err
	}
	type member struct {
		ModelID string
		Mult    float64
		Sort    int
	}
	var members []member
	_ = db.Table(ModelGroupMember{}.TableName()+" AS m").
		Select("m.model_id as model_id, g.price_multiplier as mult, g.sort_order as sort").
		Joins("JOIN "+ModelGroup{}.TableName()+" g ON g.id = m.group_id AND g.deleted = ? AND g.enabled = ?", false, true).
		Order("g.sort_order asc").Scan(&members).Error
	mult := map[string]float64{}
	for _, m := range members {
		if _, ok := mult[m.ModelID]; !ok && m.Mult > 0 {
			mult[m.ModelID] = m.Mult
		}
	}
	out := map[string]DemoModelInfo{}
	for _, m := range rows {
		gm := mult[m.ModelID]
		if gm <= 0 {
			gm = 1
		}
		out[m.ModelID] = DemoModelInfo{ModelID: m.ModelID, Provider: m.ProviderCode, InPrice: m.InputPrice, OutPrice: m.OutputPrice, GroupMult: gm}
	}
	for id := range demoProfiles {
		if _, ok := out[id]; !ok {
			return nil, fmt.Errorf("demo: catalog model %q missing", id)
		}
	}
	return out, nil
}

type demoAcct struct{ granted, balance, spent, rate float64 }

func enrichModelDescriptions(db *gorm.DB) error {
	updates := map[string]string{
		"claude-sonnet-4":            "Anthropic Claude Sonnet 4 — balanced coding & reasoning",
		"claude-opus-4":              "Anthropic Claude Opus 4 — highest capability",
		"claude-3-5-sonnet-20241022": "Claude 3.5 Sonnet — strong general assistant",
		"claude-3-5-haiku-20241022":  "Claude 3.5 Haiku — fast & affordable",
		"gpt-4o":                     "OpenAI GPT-4o — multimodal flagship",
		"gpt-4o-mini":                "OpenAI GPT-4o mini — low-cost chat",
		"deepseek-chat":              "DeepSeek Chat — efficient Chinese & code",
		"deepseek-reasoner":          "DeepSeek Reasoner — extended thinking",
		"kimi-k2.5":                  "Moonshot Kimi K2.5 — long context",
		"gemini-2.0-flash":           "Google Gemini 2.0 Flash — fast multimodal",
		"gemini-1.5-pro":             "Google Gemini 1.5 Pro — long context",
		"qwen-max":                   "Alibaba Qwen Max — strong multilingual model",
	}
	for id, desc := range updates {
		_ = db.Model(&Model{}).
			Where("model_id = ? AND (description = '' OR description IS NULL OR description = ?)", id, "No description yet.").
			Update("description", desc).Error
	}
	var rows []Model
	_ = db.Where("enabled = ? AND deleted = ? AND (description = '' OR description IS NULL)", true, false).
		Limit(80).Find(&rows).Error
	for _, m := range rows {
		if strings.TrimSpace(m.Description) != "" {
			continue
		}
		_ = db.Model(&Model{}).Where("id = ?", m.ID).
			Update("description", m.DisplayName+" · catalog model").Error
	}
	return nil
}
