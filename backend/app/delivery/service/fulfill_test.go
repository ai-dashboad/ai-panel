package service

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newDeliveryEnv(t *testing.T) (*DeliveryService, *http.ServeMux) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(
		&data.User{}, &data.BillingAccount{}, &data.PoolAccount{}, &data.QuotaLedger{},
		&data.APIKey{}, &data.PlatformConfig{}, &data.ProductSKU{}, &data.ExternalOrder{}, &data.DeliveryLog{},
	); err != nil {
		t.Fatal(err)
	}
	_ = db.Create(&data.PoolAccount{ID: 1, TotalBudget: 0, Allocated: 0, UpdatedAt: time.Now()}).Error
	s := &DeliveryService{DB: db}
	mux := http.NewServeMux()
	s.RegisterRoutes(mux)
	return s, mux
}

func TestWebhookFulfillIdempotent(t *testing.T) {
	s, mux := newDeliveryEnv(t)
	secret := "whsec_test"
	_ = s.DB.Create(&data.PlatformConfig{
		Platform: "taobao", Name: "Taobao", WebhookSecret: secret,
		DeliveryTemplate: "KEY={{api_key}} ORDER={{order_id}}",
		AutoCreateUser:   true, AutoDelivery: true, Enabled: true,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}).Error
	_ = s.DB.Create(&data.ProductSKU{
		Platform: "taobao", SKU: "sku-a", Name: "Pack A", OfficialUSD: 5,
		AllowedModels: `["gpt-4o"]`, Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}).Error

	body, _ := json.Marshal(map[string]interface{}{
		"externalOrderId": "TB1001", "sku": "sku-a", "buyerNick": "alice",
		"buyerEmail": "alice@example.com", "amount": 35,
	})
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest("POST", "/api/v1/webhooks/taobao", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Webhook-Signature", sig)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("%s", rec.Body.String())
	}
	var env struct {
		Code int `json:"code"`
		Data struct {
			Order struct {
				Status          string `json:"status"`
				DeliveryContent string `json:"deliveryContent"`
			} `json:"order"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Code != 200 || env.Data.Order.Status != "delivered" || env.Data.Order.DeliveryContent == "" {
		t.Fatalf("%s", rec.Body.String())
	}

	// second webhook is idempotent
	req2 := httptest.NewRequest("POST", "/api/v1/webhooks/taobao", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Webhook-Signature", sig)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	var env2 struct {
		Code int `json:"code"`
		Data struct {
			Idempotent bool `json:"idempotent"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &env2)
	if env2.Code != 200 || !env2.Data.Idempotent {
		t.Fatalf("%s", rec2.Body.String())
	}

	var acc data.BillingAccount
	if err := s.DB.Where("user_id > 0").First(&acc).Error; err != nil || acc.Balance < 4.9 {
		t.Fatalf("balance not credited: %+v err=%v", acc, err)
	}
}
