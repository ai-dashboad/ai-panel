package data

import (
	"context"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

// Migration v2 (auth core tables) must be repeatable and the models must round-trip on every
// supported database.
func TestAuthCoreMigrationV2RepeatableAndModelsRoundTrip(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := MigrateUp(context.Background(), db, MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
			t.Fatal(err)
		}
		// running the v2 step again (partial failure / re-adoption) changes nothing and does not fail
		for i := 0; i < 2; i++ {
			if err := db.Transaction(func(tx *gorm.DB) error { return migrateV2AuthCore(tx) }); err != nil {
				t.Fatalf("v2 rerun %d: %v", i, err)
			}
		}
		if err := VerifySchema(db); err != nil {
			t.Fatalf("schema drift: %v", err)
		}
		for _, m := range authCoreModels() {
			if !db.Migrator().HasTable(m) {
				t.Fatalf("missing table for %T", m)
			}
		}
		now := time.Now().UTC().Truncate(time.Second)
		used := now.Add(time.Minute)
		rows := []interface{}{
			&LoginEvent{UserID: 1, CreatedAt: now, Method: "password", Success: true, IP: "203.0.113.9", UserAgent: "UA", DeviceKey: "k", NewDevice: true},
			&LoginThrottle{Key: "a:abc", Fails: 2, WindowStart: now, LockedUntil: used, UpdatedAt: now},
			&PasswordResetToken{UserID: 1, TokenHash: "h1", ExpiresAt: used, CreatedAt: now, IP: "203.0.113.9"},
			&UserTOTP{UserID: 1, Secret: "enc:v1:x", Enabled: true, LastStep: 5, CreatedAt: now, EnabledAt: &now},
			&RecoveryCode{UserID: 1, CodeHash: "c1", CreatedAt: now},
		}
		for _, r := range rows {
			if err := db.Create(r).Error; err != nil {
				t.Fatalf("%T: %v", r, err)
			}
		}
		// uniqueness the code relies on
		if err := db.Create(&PasswordResetToken{UserID: 2, TokenHash: "h1", ExpiresAt: used, CreatedAt: now}).Error; err == nil {
			t.Fatal("token_hash must be unique")
		}
		if err := db.Create(&UserTOTP{UserID: 1, Secret: "y", CreatedAt: now}).Error; err == nil {
			t.Fatal("one TOTP row per user")
		}
		var th LoginThrottle
		if err := db.Where("throttle_key = ?", "a:abc").Take(&th).Error; err != nil || th.Fails != 2 || !th.LockedUntil.Equal(used) {
			t.Fatalf("throttle round trip: %+v %v", th, err)
		}
		// the conflict-ignoring insert used by the throttle is portable
		if err := db.Exec(`INSERT INTO t_login_throttle (throttle_key, fails) VALUES (?, 0) ON CONFLICT DO NOTHING`, "a:abc").Error; err != nil {
			t.Fatalf("on conflict: %v", err)
		}
		var rc RecoveryCode
		if err := db.Where("user_id = ? AND code_hash = ? AND used_at IS NULL", 1, "c1").Take(&rc).Error; err != nil || rc.UsedAt != nil {
			t.Fatalf("recovery code: %+v %v", rc, err)
		}
	})
}

// An installation that already ran v1 before these tables existed gets them from v2 only.
func TestAuthCoreTablesArriveWithV2OnAnExistingV1Database(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		quiet := func(string, ...any) {}
		v1 := builtinMigrations()[:1]
		if _, err := MigrateUp(context.Background(), db, MigrateOptions{Migrations: v1, Logf: quiet}); err != nil {
			t.Fatal(err)
		}
		for _, m := range authCoreModels() { // simulate the pre-feature schema
			if err := db.Migrator().DropTable(m); err != nil {
				t.Fatal(err)
			}
		}
		res, err := MigrateUp(context.Background(), db, MigrateOptions{Logf: quiet})
		if err != nil || len(res.Applied) != len(builtinMigrations())-1 || res.Applied[0] != 2 {
			t.Fatalf("upgrade: %+v %v", res, err)
		}
		for _, m := range authCoreModels() {
			if !db.Migrator().HasTable(m) {
				t.Fatalf("v2 did not create %T", m)
			}
		}
		if err := VerifySchema(db); err != nil {
			t.Fatal(err)
		}
	})
}
