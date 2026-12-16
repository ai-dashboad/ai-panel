package data

import (
	"context"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// SeedIfEmpty inserts the bootstrap rows (admin user, pool, alert/routing singletons, catalog,
// platform configs). It takes the cluster-wide "seed" lock, so instances starting at the same
// time seed exactly once; later instances wait, then find everything already present. Every
// step is check-then-insert and therefore idempotent.
func SeedIfEmpty(db *gorm.DB) error {
	return WithLock(context.Background(), db, "seed", 0, func() error { return seedIfEmpty(db) })
}

func seedIfEmpty(db *gorm.DB) error {
	var n int64
	db.Model(&User{}).Count(&n)
	if n == 0 {
		adminPw, _ := AdminSeedPassword()
		hash, _ := bcrypt.GenerateFromPassword([]byte(adminPw), bcrypt.DefaultCost)
		u := User{
			Username: "admin", Email: "admin@aipanel.local", PasswordHash: string(hash),
			DisplayName: "Admin", Role: "admin", Status: 1, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		if err := db.Create(&u).Error; err != nil {
			return err
		}
		db.Create(&BillingAccount{UserID: u.ID, Balance: 0, TotalGranted: 0, Currency: "USD", UpdatedAt: time.Now()})
	} else {
		// Existing DBs: AutoMigrate may have filled role=employee via column default.
		// Always force known admin usernames back to admin.
		db.Model(&User{}).Where("username IN ?", []string{"admin", "root"}).Update("role", "admin")
		db.Model(&User{}).Where("role = '' OR role IS NULL").Update("role", "employee")
	}

	var pool PoolAccount
	if err := db.First(&pool, 1).Error; err != nil {
		now := time.Now()
		var allocated float64
		_ = db.Model(&BillingAccount{}).Select("COALESCE(SUM(total_granted),0)").Scan(&allocated).Error
		if allocated == 0 {
			_ = db.Model(&BillingAccount{}).Select("COALESCE(SUM(balance),0)").Scan(&allocated).Error
		}
		budget := allocated
		if budget < 5000 {
			budget = 5000
		}
		_ = db.Create(&PoolAccount{
			ID: 1, TotalBudget: budget, Allocated: allocated, Consumed: 0, Currency: "USD", UpdatedAt: now,
		}).Error
		_ = db.Create(&QuotaLedger{
			Kind: "pool_topup", AdminID: 1, Amount: budget, BalanceAfter: budget - allocated,
			Note: "Initial model pool budget", CreatedAt: now,
		}).Error
	}
	// Admin personal wallet is not used for pool ops; keep as tracking only.
	db.Model(&BillingAccount{}).Where("user_id = (SELECT id FROM t_user WHERE username = ? LIMIT 1)", "admin").
		Updates(map[string]interface{}{"balance": 0, "updated_at": time.Now()})

	var alert AlertConfig
	if err := db.First(&alert, 1).Error; err != nil {
		_ = db.Create(&AlertConfig{
			ID: 1, Enabled: false, ProviderThreshold: 10, PoolThreshold: 100,
			EmployeeThreshold: 5, NotifyAdminsOnly: true, UpdatedAt: time.Now(),
		}).Error
	}

	if err := ensureCatalog(db); err != nil {
		return err
	}

	var rc RoutingConfig
	if err := db.First(&rc, 1).Error; err != nil {
		_ = db.Create(&RoutingConfig{
			ID: 1, Mode: "direct", DefaultProvider: "openai", DefaultGroupCode: "openai-main",
			FailoverJSON: `["openai","anthropic","deepseek"]`, UpdatedAt: time.Now(),
		}).Error
	}

	db.Model(&PlatformConfig{}).Count(&n)
	if n == 0 {
		now := time.Now()
		_ = db.Create(&PlatformConfig{
			Platform: "manual", Name: "Manual / Custom",
			WebhookURL:       "https://ai.dtok.io/api/v1/webhooks/manual",
			DeliveryTemplate: "您的 API Key：{api_key}\nAPI 地址：{api_base}",
			AutoCreateUser:   true, AutoDelivery: false, Enabled: true,
			CreatedAt: now, UpdatedAt: now,
		}).Error
	}

	if err := EnsureRechargeCatalog(db); err != nil {
		return err
	}
	if err := ensureSysDict(db); err != nil {
		return err
	}
	if err := ensureUpstreamCaps(db, false); err != nil {
		return err
	}
	return nil
}

func intPtr(v int) *int { return &v }
