package data

import (
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

func TestSupportMigrationV4(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := MigrateUp(ctx(), db, MigrateOptions{}); err != nil {
			t.Fatalf("MigrateUp: %v", err)
		}
		for i := 0; i < 2; i++ { // repeatable
			if err := db.Transaction(migrateV4Support); err != nil {
				t.Fatalf("v4 run %d: %v", i+2, err)
			}
		}
		if err := VerifySchema(db); err != nil {
			t.Fatalf("VerifySchema: %v", err)
		}

		// a database at v3 (support tables missing) is upgraded by v4 alone
		for _, m := range supportModels() {
			if err := db.Migrator().DropTable(m); err != nil {
				t.Fatalf("drop: %v", err)
			}
		}
		if err := db.Where("version = ?", 4).Delete(&SchemaMigration{}).Error; err != nil {
			t.Fatal(err)
		}
		res, err := MigrateUp(ctx(), db, MigrateOptions{})
		if err != nil || len(res.Applied) != 1 || res.Applied[0] != 4 {
			t.Fatalf("upgrade from v3: %+v %v", res, err)
		}
		if err := VerifySchema(db); err != nil {
			t.Fatalf("VerifySchema after upgrade: %v", err)
		}

		now := time.Now()
		unique := func(what string, err error) {
			t.Helper()
			if err == nil {
				t.Fatalf("%s: duplicate accepted, unique index missing", what)
			}
		}
		id := ContactIdentity{UserID: 1, Channel: ContactTelegram, ExternalID: "100", OptIn: true, VerifiedAt: now, CreatedAt: now}
		if err := db.Create(&id).Error; err != nil {
			t.Fatal(err)
		}
		unique("same chat for another user", db.Create(&ContactIdentity{UserID: 2, Channel: ContactTelegram, ExternalID: "100", VerifiedAt: now}).Error)
		unique("second telegram for the same user", db.Create(&ContactIdentity{UserID: 1, Channel: ContactTelegram, ExternalID: "101", VerifiedAt: now}).Error)
		if err := db.Create(&ContactIdentity{UserID: 1, Channel: ContactDiscord, ExternalID: "100", VerifiedAt: now}).Error; err != nil {
			t.Fatalf("same user, other channel must be allowed: %v", err)
		}

		bc := ContactBindCode{CodeHash: "h", UserID: 1, Channel: ContactTelegram, ExpiresAt: now.Add(time.Minute), CreatedAt: now}
		if err := db.Create(&bc).Error; err != nil {
			t.Fatal(err)
		}
		unique("bind code hash", db.Create(&ContactBindCode{CodeHash: "h", UserID: 2, Channel: ContactTelegram, ExpiresAt: now}).Error)

		if err := db.Create(&NotificationPref{UserID: 1, Event: "balance_low", Enabled: false}).Error; err != nil {
			t.Fatal(err)
		}
		unique("pref (user, event)", db.Create(&NotificationPref{UserID: 1, Event: "balance_low", Enabled: true}).Error)

		unique("setting key", func() error {
			if err := db.Create(&SupportSetting{Key: "global", Value: "{}"}).Error; err != nil {
				t.Fatal(err)
			}
			return db.Create(&SupportSetting{Key: "global", Value: "{}"}).Error
		}())
	})
}
