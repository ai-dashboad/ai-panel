package data

import (
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

func TestPaymentModelsMigrateAndOrderNoUnique(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		paymentModelsCheck(t, db)
	})
}

func paymentModelsCheck(t *testing.T, db *gorm.DB) {
	if err := db.AutoMigrate(&PaymentOrder{}, &PaymentSetting{}); err != nil {
		t.Fatal(err)
	}
	o := PaymentOrder{OrderNo: "P1", UserID: 1, Provider: "epay", Purpose: PaymentPurposeBalance,
		AmountCNY: 10, Status: PaymentStatusPending, ExpiresAt: time.Now().Add(time.Minute)}
	if err := db.Create(&o).Error; err != nil {
		t.Fatal(err)
	}
	dup := o
	dup.ID = 0
	if err := db.Create(&dup).Error; err == nil {
		t.Fatal("duplicate order_no accepted")
	}
	if err := db.Create(&PaymentSetting{Key: "global", Value: "{}"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&PaymentSetting{Key: "global", Value: "{}"}).Error; err == nil {
		t.Fatal("duplicate setting key accepted")
	}
	if (PaymentOrder{}).TableName() != "t_payment_order" || (PaymentSetting{}).TableName() != "t_payment_setting" {
		t.Fatal("table names")
	}
}
