package data

import (
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

func TestUserMustChangeMigrationV5(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := MigrateUp(ctx(), db, MigrateOptions{}); err != nil {
			t.Fatalf("MigrateUp: %v", err)
		}
		for i := 0; i < 2; i++ { // repeatable
			if err := db.Transaction(migrateV5UserMustChange); err != nil {
				t.Fatalf("v5 run %d: %v", i+2, err)
			}
		}
		// a database at v4 (column missing) with an existing user is upgraded by v5 alone
		u := User{Username: "v5user", Email: "v5@example.test", PasswordHash: "x", Role: "employee", Status: 1, CreatedAt: time.Now(), UpdatedAt: time.Now()}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Migrator().DropColumn(&User{}, "must_change_password"); err != nil {
			t.Fatalf("drop column: %v", err)
		}
		if err := db.Where("version = ?", 5).Delete(&SchemaMigration{}).Error; err != nil {
			t.Fatal(err)
		}
		res, err := MigrateUp(ctx(), db, MigrateOptions{})
		if err != nil || len(res.Applied) != 1 || res.Applied[0] != 5 {
			t.Fatalf("upgrade from v4: %+v %v", res, err)
		}
		if err := VerifySchema(db); err != nil {
			t.Fatalf("VerifySchema: %v", err)
		}
		var got User
		if err := db.First(&got, u.ID).Error; err != nil || got.MustChangePassword {
			t.Fatalf("existing users must default to false: %+v %v", got.MustChangePassword, err)
		}
	})
}
