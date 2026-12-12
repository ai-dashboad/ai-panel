package keypool

import (
	"context"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

// The pool's persisted counters use SQL expressions (CASE WHEN ... THEN col + ? ELSE ? END);
// they must behave the same on SQLite and PostgreSQL.
func TestPersistedUsageCountersOnEachDB(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := data.MigrateUp(context.Background(), db, data.MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
			t.Fatal(err)
		}
		clk := &fakeClock{t: time.Date(2026, 5, 1, 10, 0, 0, 0, time.Local)}
		pool := New(db, Options{Now: clk.now})
		p := addProvider(t, db, "pg-"+driver, "http://x", "openai", false)
		k := addKey(t, db, p, "k", "sk-secret-0123456789abcdef", 100, 0, 60, 1000)
		sel := &Selection{KeyID: k.ID, ProviderID: p.ID}

		pool.AddUsage(sel, 40)
		pool.AddUsage(sel, 2)
		var got data.ProviderAPIKey
		if err := db.First(&got, k.ID).Error; err != nil {
			t.Fatal(err)
		}
		if got.UsedQuotaToday != 42 || got.TotalRequests != 2 || got.TotalTokens != 42 || got.QuotaDay != "2026-05-01" || got.LastUsedAt == nil {
			t.Fatalf("same day: %+v", got)
		}
		clk.t = clk.t.Add(24 * time.Hour) // next day: the daily counter restarts, totals keep growing
		pool.AddUsage(sel, 7)
		db.First(&got, k.ID)
		if got.UsedQuotaToday != 7 || got.TotalRequests != 3 || got.TotalTokens != 49 || got.QuotaDay != "2026-05-02" {
			t.Fatalf("next day: %+v", got)
		}
		clk.t = clk.t.Add(24 * time.Hour)
		pool.ResetStaleQuotas()
		db.First(&got, k.ID)
		if got.UsedQuotaToday != 0 || got.QuotaDay != "2026-05-03" {
			t.Fatalf("stale reset: %+v", got)
		}
	})
}
