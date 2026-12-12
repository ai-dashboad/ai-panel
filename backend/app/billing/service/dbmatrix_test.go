package service

import (
	"context"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

// eachDB runs body on a freshly MIGRATED (schema only) database of every supported test
// dialect: SQLite always, PostgreSQL when a server can be started (otherwise that subtest skips).
// sqliteConns is the SQLite pool size (1 = deterministic, >1 exercises the busy/locked retries).
func eachDB(t *testing.T, sqliteConns int, body func(t *testing.T, db *gorm.DB, driver string)) {
	t.Helper()
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := data.MigrateUp(context.Background(), db, data.MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
			t.Fatal(err)
		}
		if driver == "sqlite" {
			sqlDB, _ := db.DB()
			sqlDB.SetMaxOpenConns(sqliteConns)
		}
		body(t, db, driver)
	})
}

// eachHoldDB: schema + pool + user 1 with the given balance (the fixture holdDB builds on SQLite).
func eachHoldDB(t *testing.T, balance float64, body func(t *testing.T, db *gorm.DB)) {
	t.Helper()
	eachDB(t, 1, func(t *testing.T, db *gorm.DB, driver string) {
		db.Create(&data.PoolAccount{ID: 1, TotalBudget: 1000, Currency: "USD", UpdatedAt: time.Now()})
		db.Create(&data.BillingAccount{UserID: 1, Balance: balance, BillingRate: 1, Currency: "USD", UpdatedAt: time.Now()})
		body(t, db)
	})
}
