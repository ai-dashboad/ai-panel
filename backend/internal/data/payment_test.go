package data

import (
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPaymentModelsMigrateAndOrderNoUnique(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:payment_model_test?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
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
