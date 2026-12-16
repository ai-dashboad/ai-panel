package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestDailyOrgTotalsIncludeRevenueAndCustomers(t *testing.T) {
	dsn := "file:daily-org?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&data.User{}, &data.RequestLog{}, &data.BillingRecord{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_ = db.Create(&data.User{ID: 1, Username: "admin", Email: "a@x", PasswordHash: "x", Role: "admin", Status: 1}).Error
	_ = db.Create(&data.User{ID: 2, Username: "alice", Email: "b@x", PasswordHash: "x", Role: "employee", Status: 1}).Error
	_ = db.Create(&data.User{ID: 3, Username: "bob", Email: "c@x", PasswordHash: "x", Role: "employee", Status: 1}).Error
	_ = db.Create(&data.BillingRecord{
		UserID: 2, ModelID: "m", Cost: 4, CostBasis: 1, CreatedAt: now.Add(-time.Hour),
	}).Error
	_ = db.Create(&data.BillingRecord{
		UserID: 3, ModelID: "m", Cost: 2, CostBasis: 0.5, CreatedAt: now.Add(-2 * time.Hour),
	}).Error
	_ = db.Create(&data.RequestLog{
		RequestID: "r1", UserID: 2, ModelID: "m", Success: true, InputTokens: 10, OutputTokens: 5, CreatedAt: now.Add(-time.Hour),
	}).Error

	s := &BillingService{DB: db}
	req := httptest.NewRequest("GET", "/api/v1/billing/usage/daily?days=7&scope=all", nil)
	ctx := context.WithValue(req.Context(), mw.CtxUserID, int64(1))
	ctx = context.WithValue(ctx, mw.CtxRole, "admin")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	s.daily(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Data struct {
			Totals map[string]any `json:"totals"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	tot := out.Data.Totals
	if tot["cost"].(float64) < 5.9 || tot["cost"].(float64) > 6.1 {
		t.Fatalf("revenue want 6 got %v", tot["cost"])
	}
	if tot["costBasis"].(float64) < 1.4 || tot["costBasis"].(float64) > 1.6 {
		t.Fatalf("basis want 1.5 got %v", tot["costBasis"])
	}
	if tot["margin"].(float64) < 4.4 || tot["margin"].(float64) > 4.6 {
		t.Fatalf("margin want 4.5 got %v", tot["margin"])
	}
	if int(tot["customers"].(float64)) != 2 {
		t.Fatalf("customers want 2 got %v", tot["customers"])
	}
	if int(tot["activeUsers"].(float64)) != 2 {
		t.Fatalf("activeUsers want 2 got %v", tot["activeUsers"])
	}
}
