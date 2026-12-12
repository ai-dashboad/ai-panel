package data

import (
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

func TestAuthAltMigrationV3(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := MigrateUp(ctx(), db, MigrateOptions{}); err != nil {
			t.Fatalf("MigrateUp: %v", err)
		}
		// repeatable: running v3 again (and again) is a no-op
		for i := 0; i < 2; i++ {
			if err := db.Transaction(migrateV3AuthAlt); err != nil {
				t.Fatalf("v3 run %d: %v", i+2, err)
			}
		}
		if err := VerifySchema(db); err != nil {
			t.Fatalf("VerifySchema: %v", err)
		}

		// a database that is at v2 (alt tables missing) is upgraded by v3 alone
		for _, m := range authAltModels() {
			if err := db.Migrator().DropTable(m); err != nil {
				t.Fatalf("drop: %v", err)
			}
		}
		if err := db.Where("version = ?", 3).Delete(&SchemaMigration{}).Error; err != nil {
			t.Fatal(err)
		}
		res, err := MigrateUp(ctx(), db, MigrateOptions{})
		if err != nil || len(res.Applied) != 1 || res.Applied[0] != 3 {
			t.Fatalf("upgrade from v2: %+v %v", res, err)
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
		pk := PasskeyCredential{UserID: 1, CredentialID: "cred-1", UserHandle: "h", CredentialJSON: "{}", CreatedAt: now}
		if err := db.Create(&pk).Error; err != nil {
			t.Fatal(err)
		}
		pk2 := PasskeyCredential{UserID: 2, CredentialID: "cred-1", UserHandle: "h2", CredentialJSON: "{}", CreatedAt: now}
		unique("passkey credential id", db.Create(&pk2).Error)

		ch := AuthChallenge{TokenHash: "th", Kind: "passkey_login", Data: "{}", ExpiresAt: now.Add(time.Minute), CreatedAt: now}
		if err := db.Create(&ch).Error; err != nil {
			t.Fatal(err)
		}
		ch2 := AuthChallenge{TokenHash: "th", Kind: "passkey_login", Data: "{}", ExpiresAt: now, CreatedAt: now}
		unique("challenge token", db.Create(&ch2).Error)

		q := QRLogin{CodeHash: "c", PollHash: "p", State: "pending", ExpiresAt: now.Add(time.Minute), CreatedAt: now, UpdatedAt: now}
		if err := db.Create(&q).Error; err != nil {
			t.Fatal(err)
		}
		q2 := QRLogin{CodeHash: "c", PollHash: "p2", State: "pending", ExpiresAt: now, CreatedAt: now, UpdatedAt: now}
		unique("qr code", db.Create(&q2).Error)

		oi := OAuthIdentity{UserID: 1, Provider: "github", Subject: "42", CreatedAt: now}
		if err := db.Create(&oi).Error; err != nil {
			t.Fatal(err)
		}
		unique("(provider, subject)", db.Create(&OAuthIdentity{UserID: 2, Provider: "github", Subject: "42", CreatedAt: now}).Error)
		unique("(user, provider)", db.Create(&OAuthIdentity{UserID: 1, Provider: "github", Subject: "43", CreatedAt: now}).Error)
		if err := db.Create(&OAuthIdentity{UserID: 1, Provider: "google", Subject: "42", CreatedAt: now}).Error; err != nil {
			t.Fatalf("same user, other provider must be allowed: %v", err)
		}

		st := OAuthState{Nonce: "n", Provider: "github", Mode: "login", ExpiresAt: now.Add(time.Minute), CreatedAt: now}
		if err := db.Create(&st).Error; err != nil {
			t.Fatal(err)
		}
		unique("oauth nonce", db.Create(&OAuthState{Nonce: "n", Provider: "github", Mode: "login", ExpiresAt: now, CreatedAt: now}).Error)
	})
}
