package data

import (
	"fmt"
	"os"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Open() (*gorm.DB, error) {
	dsn := os.Getenv("DATABASE_DSN")
	driver := os.Getenv("DATABASE_DRIVER")
	if driver == "" {
		if dsn == "" {
			driver = "sqlite"
			dsn = "file:ai_panel.db?cache=shared&_fk=1"
		} else {
			driver = "mysql"
		}
	}

	cfg := &gorm.Config{Logger: logger.Default.LogMode(logger.Warn)}
	var (
		db  *gorm.DB
		err error
	)
	switch driver {
	case "mysql":
		db, err = gorm.Open(mysql.Open(dsn), cfg)
	default:
		db, err = gorm.Open(sqlite.Open(dsn), cfg)
	}
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(50)
	sqlDB.SetConnMaxLifetime(time.Hour)

	if err := db.AutoMigrate(
		&User{},
		&APIKey{},
		&Provider{},
		&Model{},
		&ModelGroup{},
		&ModelGroupMember{},
		&ModelLabel{},
		&BillingAccount{},
		&BillingRecord{},
		&BalanceHold{},
		&PoolAccount{},
		&QuotaLedger{},
		&AlertConfig{},
		&AlertEvent{},
		&ProviderAPIKey{},
		&ModelMapping{},
		&MCPServer{},
		&Skill{},
		&Prompt{},
		&Session{},
		&SessionTurn{},
		&RoutingConfig{},
		&RequestLog{},
		&PlatformConfig{},
		&ProductSKU{},
		&ExternalOrder{},
		&DeliveryLog{},
		&SubscriptionRequest{},
		&PaymentOrder{},
		&PaymentSetting{},
	); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return db, nil
}
