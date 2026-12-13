package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/eventbus"
	"github.com/ai-dashboad/ai-panel/backend/pkg/keypool"
	"gorm.io/gorm"
)

// RunAlertCheck evaluates pool / provider / employee thresholds and posts webhook.
func RunAlertCheck(db *gorm.DB) []data.AlertEvent {
	var cfg data.AlertConfig
	if err := db.First(&cfg, 1).Error; err != nil {
		return nil
	}
	now := time.Now()
	cfg.LastCheckedAt = &now
	_ = db.Save(&cfg).Error

	var events []data.AlertEvent

	var pool data.PoolAccount
	if db.First(&pool, 1).Error == nil {
		remaining := pool.TotalBudget - pool.Allocated
		if remaining < cfg.PoolThreshold {
			events = append(events, data.AlertEvent{
				Level: "warn", Source: "pool", Title: "Model pool budget low",
				Message:   fmt.Sprintf("Pool remaining allocatable budget is %.2f (threshold %.2f)", remaining, cfg.PoolThreshold),
				CreatedAt: now,
			})
		}
	}

	keypool.For(db).ResetStaleQuotas() // used_quota_today belongs to yesterday until the first request of the day
	var providers []data.Provider
	db.Where("deleted = ? AND enabled = ?", false, true).Find(&providers)
	for _, p := range providers {
		var keys []data.ProviderAPIKey
		db.Where("provider_id = ? AND enabled = ?", p.ID, true).Find(&keys)
		var daily, used int64
		for _, k := range keys {
			daily += k.DailyQuota
			used += k.UsedQuotaToday
		}
		if daily > 0 {
			remaining := daily - used
			pct := float64(remaining) * 100 / float64(daily)
			if pct <= cfg.ProviderThreshold {
				events = append(events, data.AlertEvent{
					Level: "warn", Source: "provider", Title: "Provider quota low: " + p.ProviderName,
					Message:   fmt.Sprintf("%s remaining %d / %d (%.1f%%)", p.ProviderCode, remaining, daily, pct),
					CreatedAt: now,
				})
			}
		}
		if len(keys) == 0 {
			events = append(events, data.AlertEvent{
				Level: "critical", Source: "provider", Title: "Provider has no active keys: " + p.ProviderName,
				Message:   p.ProviderCode + " is enabled but has no upstream API keys configured",
				CreatedAt: now,
			})
		}
	}

	var accounts []data.BillingAccount
	db.Where("balance > 0 AND balance <= ?", cfg.EmployeeThreshold).Find(&accounts)
	for _, acc := range accounts {
		var u data.User
		if db.First(&u, acc.UserID).Error != nil {
			continue
		}
		// tell the customer too, at most once a day (docs/SUPPORT.md)
		eventbus.Publish(eventbus.Event{
			Name: eventbus.BalanceLow, UserID: u.ID,
			Vars:        map[string]string{"balance": fmt.Sprintf("%.2f", acc.Balance)},
			DedupKey:    fmt.Sprintf("balance_low:%d", u.ID),
			DedupWindow: 24 * time.Hour,
		})
		events = append(events, data.AlertEvent{
			Level: "info", Source: "employee", Title: "Employee quota low: " + u.Username,
			Message:   fmt.Sprintf("%s balance=%.2f (threshold %.2f)", u.Username, acc.Balance, cfg.EmployeeThreshold),
			CreatedAt: now,
		})
	}

	for i := range events {
		delivered := false
		if cfg.Enabled && cfg.WebhookURL != "" {
			delivered = postWebhook(cfg.WebhookURL, events[i])
		}
		events[i].Delivered = delivered
		_ = db.Create(&events[i]).Error
	}
	if len(events) > 0 {
		cfg.LastAlertAt = &now
		_ = db.Save(&cfg).Error
	}
	return events
}

func postWebhook(url string, ev data.AlertEvent) bool {
	payload, _ := json.Marshal(map[string]interface{}{
		"msg_type": "text",
		"content": map[string]string{
			"text": fmt.Sprintf("[AI Panel][%s] %s\n%s", ev.Level, ev.Title, ev.Message),
		},
		"text": ev.Title + " — " + ev.Message,
	})
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

// StartAlertTicker runs periodic checks in background.
func StartAlertTicker(db *gorm.DB, every time.Duration) {
	if every <= 0 {
		every = 5 * time.Minute
	}
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for range t.C {
			_ = RunAlertCheck(db)
		}
	}()
}
