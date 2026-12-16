package data

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// eachDemoDB runs body on a migrated + seeded database of every test dialect (SQLite, PostgreSQL).
func eachDemoDB(t *testing.T, body func(t *testing.T, db *gorm.DB)) {
	t.Helper()
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := MigrateUp(context.Background(), db, MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
			t.Fatal(err)
		}
		if err := SeedIfEmpty(db); err != nil {
			t.Fatal(err)
		}
		body(t, db)
	})
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func TestSeedIfEmptyProductionSeedsNoDemoData(t *testing.T) {
	eachDemoDB(t, func(t *testing.T, db *gorm.DB) {
		var users, keys, logs, orders, mcp int64
		db.Model(&User{}).Count(&users)
		db.Model(&APIKey{}).Count(&keys)
		db.Model(&RequestLog{}).Count(&logs)
		db.Model(&ExternalOrder{}).Count(&orders)
		db.Model(&MCPServer{}).Count(&mcp)
		if users != 1 {
			t.Fatalf("production bootstrap must create only the admin user, got %d users", users)
		}
		if keys+logs+orders+mcp != 0 {
			t.Fatalf("production must not seed demo rows: keys=%d logs=%d orders=%d mcp=%d", keys, logs, orders, mcp)
		}
	})
}

func TestResetDemoDataset(t *testing.T) {
	eachDemoDB(t, func(t *testing.T, db *gorm.DB) {
		now := time.Now().UTC()
		stats, err := ResetDemo(db, now, 42)
		if err != nil {
			t.Fatal(err)
		}

		t.Logf("stats: %+v", *stats)
		// --- volumes ---
		if stats.Users < 9 || stats.Keys < 15 {
			t.Fatalf("too few users/keys: %+v", stats)
		}
		if stats.Requests < 8000 || stats.Requests > 20000 {
			t.Fatalf("request count out of range: %d", stats.Requests)
		}
		errRate := float64(stats.Errors) / float64(stats.Requests)
		if errRate < 0.01 || errRate > 0.06 {
			t.Fatalf("error rate %.3f outside 1-6%%", errRate)
		}
		if stats.Orders < 12 || stats.Orders > 20 {
			t.Fatalf("orders %d not in 12-20", stats.Orders)
		}

		// --- timestamps: within last 30 days (+ slack), none in the future ---
		var logs []RequestLog
		db.Find(&logs)
		if len(logs) != stats.Requests {
			t.Fatalf("db has %d logs, stats say %d", len(logs), stats.Requests)
		}
		seen := map[string]bool{}
		providers := map[string]bool{}
		models := map[string]bool{}
		days := map[string]bool{}
		for _, l := range logs {
			if l.CreatedAt.After(now.Add(time.Second)) {
				t.Fatalf("future log %v", l.CreatedAt)
			}
			if l.CreatedAt.Before(now.Add(-31 * 24 * time.Hour)) {
				t.Fatalf("log older than 30 days: %v", l.CreatedAt)
			}
			if seen[l.RequestID] {
				t.Fatalf("duplicate request id %s", l.RequestID)
			}
			seen[l.RequestID] = true
			providers[l.ProviderCode] = true
			models[l.ModelID] = true
			days[l.CreatedAt.UTC().Format("2006-01-02")] = true
			if l.LatencyMs <= 0 || l.InputTokens <= 0 {
				t.Fatalf("bad log %+v", l)
			}
			if l.Success && (l.StatusCode != 200 || l.OutputTokens <= 0) {
				t.Fatalf("bad success log %+v", l)
			}
			if !l.Success && (l.StatusCode < 400 || l.ErrorMessage == "") {
				t.Fatalf("bad error log %+v", l)
			}
		}
		if len(providers) < 6 || len(models) < 6 {
			t.Fatalf("need >=6 providers/models, got %d/%d", len(providers), len(models))
		}
		if len(days) < 29 {
			t.Fatalf("chart needs ~30 distinct days, got %d", len(days))
		}
		if time.Since(stats.Newest) > 2*time.Hour {
			t.Fatalf("newest request is stale: %v", stats.Newest)
		}

		// --- billing consistency / no NaN ---
		var recs []BillingRecord
		db.Find(&recs)
		var sumCost, sumBasis float64
		perUser := map[int64]float64{}
		for _, r := range recs {
			if !finite(r.Cost) || !finite(r.CostBasis) || r.Cost <= 0 || r.CostBasis <= 0 || r.BillingRate <= 0 {
				t.Fatalf("bad billing record %+v", r)
			}
			if !seen[r.RequestID] {
				t.Fatalf("billing record without request log: %s", r.RequestID)
			}
			sumCost += r.Cost
			sumBasis += r.CostBasis
			perUser[r.UserID] += r.Cost
		}
		if len(recs) != stats.BillingRecords || len(recs)+stats.Errors != stats.Requests {
			t.Fatalf("records %d + errors %d != requests %d", len(recs), stats.Errors, stats.Requests)
		}
		if sumCost < 150 || sumCost > 5000 {
			t.Fatalf("total spend $%.2f looks unrealistic", sumCost)
		}

		var accts []BillingAccount
		db.Find(&accts)
		var granted, balances float64
		for _, a := range accts {
			for _, v := range []float64{a.Balance, a.TotalGranted, a.TotalSpent, a.BillingRate} {
				if !finite(v) {
					t.Fatalf("NaN in account %+v", a)
				}
			}
			if a.Balance < -1e-6 {
				t.Fatalf("negative balance %+v", a)
			}
			if math.Abs(a.TotalSpent-perUser[a.UserID]) > 1e-3 {
				t.Fatalf("user %d spent %.4f != records %.4f", a.UserID, a.TotalSpent, perUser[a.UserID])
			}
			granted += a.TotalGranted
			balances += a.Balance
		}

		// --- pool consistency ---
		var pool PoolAccount
		if err := db.First(&pool, 1).Error; err != nil {
			t.Fatal(err)
		}
		if math.Abs(pool.Consumed-sumBasis) > 0.01 {
			t.Fatalf("pool consumed %.2f != sum basis %.2f", pool.Consumed, sumBasis)
		}
		if pool.TotalBudget-pool.Allocated < 500 {
			t.Fatalf("pool remaining too low: %+v", pool)
		}
		var led []QuotaLedger
		db.Order("created_at asc").Find(&led)
		var topups, net float64
		for _, e := range led {
			if !finite(e.Amount) || !finite(e.BalanceAfter) {
				t.Fatalf("NaN ledger %+v", e)
			}
			if e.CreatedAt.After(now) || e.CreatedAt.Before(now.Add(-40*24*time.Hour)) {
				t.Fatalf("ledger timestamp out of window: %+v", e)
			}
			if e.Kind == "pool_topup" {
				topups += e.Amount
			} else {
				net += e.Amount
			}
		}
		if math.Abs(topups-pool.TotalBudget) > 0.01 || math.Abs(net-pool.Allocated) > 0.01 {
			t.Fatalf("ledger (topups %.2f net %.2f) disagrees with pool %+v", topups, net, pool)
		}

		// --- demo login, fake keys, no leftovers ---
		var demoUser User
		if err := db.Where("username = ?", "demo").First(&demoUser).Error; err != nil {
			t.Fatal(err)
		}
		if demoUser.Role != "admin" || bcrypt.CompareHashAndPassword([]byte(demoUser.PasswordHash), []byte("demo123")) != nil {
			t.Fatal("demo user must be an admin with password demo123")
		}
		var admin User
		db.Where("username = ?", "admin").First(&admin)
		if bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte("password123")) == nil {
			t.Fatal("demo admin must not keep the public default password")
		}
		var keys []APIKey
		db.Find(&keys)
		for _, k := range keys {
			// KeyPrefix ends in random hash hex ("...7e2e") and would match "e2e" by chance, so it is not scanned.
			low := strings.ToLower(k.Name + k.Description + k.KeyID)
			for _, bad := range []string{"e2e", "not for production", "seed key", "alice", "acme"} {
				if strings.Contains(low, bad) {
					t.Fatalf("leftover artifact %q in key %+v", bad, k)
				}
			}
			// Production-shaped key id: 12 lowercase hex chars (no "demo" prefix).
			if len(k.KeyID) != 12 {
				t.Fatalf("key id should be 12 hex chars like production, got %q", k.KeyID)
			}
			for _, c := range k.KeyID {
				if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
					t.Fatalf("key id must be lowercase hex: %q", k.KeyID)
				}
			}
		}
		var pk []ProviderAPIKey
		db.Find(&pk)
		if len(pk) < 6 {
			t.Fatalf("expected provider channels, got %d", len(pk))
		}
		for _, k := range pk {
			if k.KeyCipher != "" || !strings.Contains(k.KeyPrefix, "*") {
				t.Fatalf("provider key must be masked/empty: %+v", k)
			}
			if k.DailyQuota < k.UsedQuotaToday {
				t.Fatalf("used > quota: %+v", k)
			}
		}

		// --- other pages have data ---
		for name, q := range map[string]interface{}{
			"mcp": &[]MCPServer{}, "skills": &[]Skill{}, "prompts": &[]Prompt{}, "sessions": &[]Session{},
			"subs": &[]SubscriptionRequest{}, "alerts": &[]AlertEvent{}, "orders": &[]ExternalOrder{}, "logs": &[]DeliveryLog{},
		} {
			if err := db.Find(q).Error; err != nil {
				t.Fatal(err)
			}
			_ = name
		}
		var nOrders, nAlerts, nSubs, nMCP, nSess, nTurns int64
		db.Model(&ExternalOrder{}).Count(&nOrders)
		db.Model(&AlertEvent{}).Count(&nAlerts)
		db.Model(&SubscriptionRequest{}).Count(&nSubs)
		db.Model(&MCPServer{}).Count(&nMCP)
		db.Model(&Session{}).Count(&nSess)
		db.Model(&SessionTurn{}).Count(&nTurns)
		if nAlerts < 3 || nSubs < 5 || nMCP < 4 || nSess < 4 || nTurns < 8 {
			t.Fatalf("thin content: alerts=%d subs=%d mcp=%d sessions=%d turns=%d", nAlerts, nSubs, nMCP, nSess, nTurns)
		}
		var orders []ExternalOrder
		db.Find(&orders)
		statuses := map[string]int{}
		for _, o := range orders {
			statuses[o.Status]++
			if !finite(o.Amount) || o.Amount <= 0 || o.CreatedAt.After(now.Add(time.Second)) || o.CreatedAt.Before(now.Add(-31*24*time.Hour)) {
				t.Fatalf("bad order %+v", o)
			}
		}
		if len(statuses) < 4 {
			t.Fatalf("orders need varied statuses, got %v", statuses)
		}
	})
}

func TestResetDemoIsRepeatable(t *testing.T) {
	eachDemoDB(t, func(t *testing.T, db *gorm.DB) {
		now := time.Now().UTC()
		first, err := ResetDemo(db, now, 7)
		if err != nil {
			t.Fatal(err)
		}
		// Simulate drift + later reseed: shifted clock, different seed.
		second, err := ResetDemo(db, now.Add(3*time.Hour), 8)
		if err != nil {
			t.Fatal(err)
		}
		var n int64
		db.Model(&RequestLog{}).Count(&n)
		if int(n) != second.Requests {
			t.Fatalf("old rows were not wiped: db=%d stats=%d", n, second.Requests)
		}
		var users int64
		db.Model(&User{}).Count(&users)
		if int(users) != first.Users {
			t.Fatalf("users %d != %d", users, first.Users)
		}
		var newest RequestLog
		db.Order("created_at desc").First(&newest)
		// The second run's clock is now+3h. Traffic is shaped by hour of day, so the newest row can trail
		// the clock by a while (quiet hours); it must still be later than anything the first run could have
		// produced, i.e. later than the first run's clock.
		if !newest.CreatedAt.After(now) || !newest.CreatedAt.After(first.Newest) {
			t.Fatalf("reseed did not shift timestamps forward: newest %v (first run clock %v, first newest %v)", newest.CreatedAt, now, first.Newest)
		}
		// User IDs are stable so existing JWTs keep working across resets.
		var demoUser User
		db.Where("username = ?", "demo").First(&demoUser)
		if demoUser.ID != 2 {
			t.Fatalf("demo user id must be stable, got %d", demoUser.ID)
		}
	})
}
