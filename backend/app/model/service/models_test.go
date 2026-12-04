package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&data.User{}, &data.Provider{}, &data.Model{}, &data.ModelGroup{}, &data.ModelGroupMember{},
		&data.ModelLabel{}, &data.RequestLog{}, &data.BillingAccount{},
	); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	_ = db.Create(&data.User{
		Username: "admin", Email: "a@b.c", PasswordHash: string(hash),
		Role: "admin", Status: 1, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}).Error
	if err := data.EnsureCatalog(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestEnsureCatalogCount(t *testing.T) {
	db := testDB(t)
	var n int64
	db.Model(&data.Model{}).Where("deleted = ?", false).Count(&n)
	if n < 35 {
		t.Fatalf("expected ~38 models, got %d", n)
	}
	db.Model(&data.Provider{}).Where("deleted = ?", false).Count(&n)
	if n < 12 {
		t.Fatalf("expected 13 providers, got %d", n)
	}
}

func TestGroupCRUDAndHealth(t *testing.T) {
	db := testDB(t)
	svc := &ModelService{DB: db}
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)

	_ = db.Create(&data.RequestLog{
		RequestID: "r1", ModelID: "gpt-4o", ProviderCode: "openai", StatusCode: 200,
		Success: true, LatencyMs: 500, InputTokens: 10, OutputTokens: 20, CreatedAt: time.Now(),
	}).Error
	_ = db.Create(&data.RequestLog{
		RequestID: "r2", ModelID: "gpt-4o", ProviderCode: "openai", StatusCode: 500,
		Success: false, LatencyMs: 100, InputTokens: 1, OutputTokens: 0, CreatedAt: time.Now(),
	}).Error

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/stats/models/health?hours=24&sparkline=8", nil))
	if rr.Code != 200 {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var env struct {
		Code int                       `json:"code"`
		Data map[string]map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	m := env.Data["gpt-4o"]
	if m == nil {
		t.Fatal("missing gpt-4o health")
	}
	if int(m["requestCount"].(float64)) != 2 {
		t.Fatalf("requestCount=%v", m["requestCount"])
	}
	if m["successRate"].(float64) != 0.5 {
		t.Fatalf("successRate=%v", m["successRate"])
	}
}
