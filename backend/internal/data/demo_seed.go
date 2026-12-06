package data

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	"gorm.io/gorm"
)

// EnsureDemoSeed fills promo-ready fixtures when AI_PANEL_DEMO_SEED=1.
// Idempotent: skips rows that already exist. Safe for the public demo host only —
// self-hosted installs should leave the env unset.
func EnsureDemoSeed(db *gorm.DB) error {
	v := strings.TrimSpace(os.Getenv("AI_PANEL_DEMO_SEED"))
	if v != "1" && !strings.EqualFold(v, "true") && !strings.EqualFold(v, "yes") {
		return nil
	}

	var admin User
	if err := db.Where("username = ?", "admin").First(&admin).Error; err != nil {
		return fmt.Errorf("demo seed: admin user: %w", err)
	}
	var emp User
	_ = db.Where("username = ?", "employee").First(&emp).Error

	now := time.Now().UTC()

	// Visible wallets for screenshots (admin login is used for promo recording).
	_ = db.Model(&BillingAccount{}).Where("user_id = ?", admin.ID).Updates(map[string]interface{}{
		"balance": 2560.00, "total_granted": 3000, "billing_rate": 1.0, "updated_at": now,
	}).Error
	if emp.ID > 0 {
		_ = db.Model(&BillingAccount{}).Where("user_id = ?", emp.ID).Updates(map[string]interface{}{
			"balance": 1286.50, "total_granted": 2000, "billing_rate": 1.5, "updated_at": now,
		}).Error
	}

	if err := seedDemoPanelKeys(db, admin.ID, emp.ID, now); err != nil {
		return err
	}
	if err := seedDemoProviderKeys(db, now); err != nil {
		return err
	}
	if err := seedDemoUsage(db, admin.ID, emp.ID, now); err != nil {
		return err
	}
	_ = enrichModelDescriptions(db)
	return nil
}

func seedDemoPanelKeys(db *gorm.DB, adminID, empID int64, now time.Time) error {
	type fixture struct {
		userID int64
		name   string
		keyID  string
		secret string
	}
	items := []fixture{
		{adminID, "Demo Admin Key", "demoad", "paneladminseed00000001"},
		{adminID, "Engineering Default", "demoen", "panelengseed000000002"},
	}
	if empID > 0 {
		items = append(items, fixture{empID, "Employee Demo Key", "demoem", "panelempseed000000003"})
	}
	for _, it := range items {
		var n int64
		db.Model(&APIKey{}).Where("key_id = ? AND deleted = ?", it.keyID, false).Count(&n)
		if n > 0 {
			continue
		}
		full := "sk-" + it.keyID + it.secret
		prefix := "sk-" + it.keyID[:4] + "..." + it.secret[len(it.secret)-4:]
		sum := sha256.Sum256([]byte(full))
		row := APIKey{
			UserID: it.userID, KeyID: it.keyID, KeyHash: hex.EncodeToString(sum[:]),
			KeyPrefix: prefix, Name: it.name, Description: "Demo seed key (not for production)",
			Status: 1, AllowedModelsJSON: "[]", CreatedAt: now, UpdatedAt: now,
		}
		if err := db.Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedDemoProviderKeys(db *gorm.DB, now time.Time) error {
	codes := []string{"openai", "anthropic", "deepseek", "google", "moonshot"}
	for _, code := range codes {
		var p Provider
		if err := db.Where("provider_code = ? AND deleted = ?", code, false).First(&p).Error; err != nil {
			continue
		}
		var n int64
		db.Model(&ProviderAPIKey{}).Where("provider_id = ? AND key_name = ?", p.ID, "Demo Pool Key").Count(&n)
		if n > 0 {
			continue
		}
		used := now.Add(-2 * time.Hour)
		row := ProviderAPIKey{
			ProviderID: p.ID, KeyName: "Demo Pool Key", KeyPrefix: "sk-demo****",
			KeyCipher: "sk-demo-not-a-real-upstream-key", Enabled: true, Weight: 100,
			RateLimitPerMinute: 120, Status: "active",
			TotalRequests: 4500 + int64(p.ID*17), TotalTokens: 2_600_000,
			LastUsedAt: &used, CreatedAt: now, UpdatedAt: now,
		}
		if err := db.Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedDemoUsage(db *gorm.DB, adminID, empID int64, now time.Time) error {
	// Seed usage for admin (promo login) and employee so both Usage pages have rows.
	userKeys := []struct {
		uid   int64
		keyID string
		tag   string
	}{
		{adminID, "demoad", "admin"},
	}
	if empID > 0 {
		userKeys = append(userKeys, struct {
			uid   int64
			keyID string
			tag   string
		}{empID, "demoem", "emp"})
	}
	samples := []struct {
		model, provider string
		in, out         int64
		cost            float64
		latency         int64
		hoursAgo        int
	}{
		{"claude-sonnet-4", "anthropic", 820, 430, 0.042, 1180, 1},
		{"gpt-4o", "openai", 640, 250, 0.028, 820, 2},
		{"deepseek-chat", "deepseek", 510, 130, 0.004, 410, 3},
		{"claude-sonnet-4", "anthropic", 1200, 600, 0.061, 1320, 5},
		{"kimi-k2.5", "moonshot", 900, 200, 0.011, 640, 8},
		{"gpt-4o", "openai", 400, 180, 0.019, 760, 12},
		{"gemini-2.0-flash", "google", 700, 220, 0.006, 520, 18},
		{"deepseek-chat", "deepseek", 300, 90, 0.002, 380, 26},
	}
	for _, uk := range userKeys {
		for i, s := range samples {
			ts := now.Add(-time.Duration(s.hoursAgo) * time.Hour)
			reqID := fmt.Sprintf("demo-%s-%02d", uk.tag, i+1)
			var exists int64
			db.Model(&RequestLog{}).Where("request_id = ?", reqID).Count(&exists)
			if exists == 0 {
				_ = db.Create(&RequestLog{
					RequestID: reqID, UserID: uk.uid, APIKeyID: uk.keyID, ModelID: s.model,
					ProviderCode: s.provider, Mode: "direct", StatusCode: 200, Success: true,
					LatencyMs: s.latency, InputTokens: s.in, OutputTokens: s.out, CreatedAt: ts,
				}).Error
			}
			db.Model(&BillingRecord{}).Where("request_id = ?", reqID).Count(&exists)
			if exists == 0 {
				_ = db.Create(&BillingRecord{
					UserID: uk.uid, APIKeyID: uk.keyID, ModelID: s.model, ProviderCode: s.provider,
					InputTokens: s.in, OutputTokens: s.out, Cost: s.cost, CostBasis: s.cost / 1.5,
					BillingRate: 1.5, RequestID: reqID, CreatedAt: ts,
				}).Error
			}
		}
	}

	_ = db.Model(&PoolAccount{}).Where("id = ?", 1).Updates(map[string]interface{}{
		"consumed": 186.4, "updated_at": now,
	}).Error
	return nil
}

func enrichModelDescriptions(db *gorm.DB) error {
	updates := map[string]string{
		"claude-sonnet-4":                 "Anthropic Claude Sonnet 4 — balanced coding & reasoning",
		"claude-opus-4":                   "Anthropic Claude Opus 4 — highest capability",
		"claude-3-5-sonnet-20241022":      "Claude 3.5 Sonnet — strong general assistant",
		"claude-3-5-haiku-20241022":       "Claude 3.5 Haiku — fast & affordable",
		"gpt-4o":                          "OpenAI GPT-4o — multimodal flagship",
		"gpt-4o-mini":                     "OpenAI GPT-4o mini — low-cost chat",
		"deepseek-chat":                   "DeepSeek Chat — efficient Chinese & code",
		"deepseek-reasoner":               "DeepSeek Reasoner — extended thinking",
		"kimi-k2.5":                       "Moonshot Kimi K2.5 — long context",
		"gemini-2.0-flash":                "Google Gemini 2.0 Flash — fast multimodal",
		"gemini-1.5-pro":                  "Google Gemini 1.5 Pro — long context",
	}
	for id, desc := range updates {
		_ = db.Model(&Model{}).
			Where("model_id = ? AND (description = '' OR description IS NULL OR description = ?)", id, "No description yet.").
			Update("description", desc).Error
	}
	// Any remaining empty descriptions get a generic line from display name.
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
