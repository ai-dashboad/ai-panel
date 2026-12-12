package service

import (
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := "file:" + t.Name() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&data.BillingAccount{}, &data.BillingRecord{}, &data.PoolAccount{}, &data.ModelGroup{}, &data.ModelGroupMember{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestNormalizeBillingRate(t *testing.T) {
	if NormalizeBillingRate(0) != 1 || NormalizeBillingRate(-2) != 1 {
		t.Fatal("invalid rates should become 1")
	}
	if NormalizeBillingRate(2.5) != 2.5 {
		t.Fatal("expected 2.5")
	}
}

func TestChargeUsageAppliesUserRate(t *testing.T) {
	eachDB(t, 1, func(t *testing.T, db *gorm.DB, _ string) {
		_ = db.Create(&data.PoolAccount{ID: 1, TotalBudget: 1000, Allocated: 100, Currency: "USD", UpdatedAt: time.Now()}).Error
		_ = db.Create(&data.BillingAccount{
			UserID: 7, Balance: 10, BillingRate: 2, Currency: "USD", UpdatedAt: time.Now(),
		}).Error

		if err := ChargeUsage(db, 7, "key1", "gpt-4o-mini", "openai", 1000, 0, 1.0, "req-1"); err != nil {
			t.Fatal(err)
		}

		var acc data.BillingAccount
		_ = db.Where("user_id = ?", 7).First(&acc).Error
		if acc.Balance < 8-1e-9 || acc.Balance > 8+1e-9 {
			t.Fatalf("balance want 8 got %v (charged 1×2)", acc.Balance)
		}
		if acc.TotalSpent < 2-1e-9 || acc.TotalSpent > 2+1e-9 {
			t.Fatalf("spent want 2 got %v", acc.TotalSpent)
		}

		var rec data.BillingRecord
		_ = db.Where("request_id = ?", "req-1").First(&rec).Error
		if rec.Cost < 2-1e-9 || rec.CostBasis < 1-1e-9 || rec.BillingRate != 2 {
			t.Fatalf("record want cost=2 basis=1 rate=2 got cost=%v basis=%v rate=%v", rec.Cost, rec.CostBasis, rec.BillingRate)
		}

		var pool data.PoolAccount
		_ = db.First(&pool, 1).Error
		if pool.Consumed < 1-1e-9 || pool.Consumed > 1+1e-9 {
			t.Fatalf("pool consumed should track basis 1, got %v", pool.Consumed)
		}
	})
}

func TestChargeUsageAppliesGroupAndUserRate(t *testing.T) {
	eachDB(t, 1, func(t *testing.T, db *gorm.DB, _ string) {
		_ = db.Create(&data.PoolAccount{ID: 1, TotalBudget: 1000, Allocated: 100, Currency: "USD", UpdatedAt: time.Now()}).Error
		_ = db.Create(&data.BillingAccount{
			UserID: 8, Balance: 20, BillingRate: 2, Currency: "USD", UpdatedAt: time.Now(),
		}).Error
		g := data.ModelGroup{GroupCode: "claude-official", GroupName: "Claude", PriceMultiplier: 1.5, Enabled: true, SortOrder: 1}
		_ = db.Create(&g).Error
		_ = db.Create(&data.ModelGroupMember{GroupID: g.ID, ModelID: "claude-sonnet-4", CreatedAt: time.Now()}).Error

		// basis 1 × group 1.5 × user 2 = 3
		if err := ChargeUsage(db, 8, "k", "claude-sonnet-4", "anthropic", 1000, 0, 1.0, "req-2"); err != nil {
			t.Fatal(err)
		}
		var acc data.BillingAccount
		_ = db.Where("user_id = ?", 8).First(&acc).Error
		if acc.Balance < 17-1e-9 || acc.Balance > 17+1e-9 {
			t.Fatalf("balance want 17 got %v", acc.Balance)
		}
		var rec data.BillingRecord
		_ = db.Where("request_id = ?", "req-2").First(&rec).Error
		if rec.Cost < 3-1e-9 || rec.Cost > 3+1e-9 {
			t.Fatalf("charged want 3 got %v", rec.Cost)
		}
	})
}
