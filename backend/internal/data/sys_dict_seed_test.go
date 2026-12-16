package data

import (
	"context"
	"testing"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

func TestEnsureSysDictAndUpstreamCaps(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := MigrateUp(context.Background(), db, MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
			t.Fatal(err)
		}
		if err := ensureSysDict(db); err != nil {
			t.Fatal(err)
		}
		if v := DictValue(db, DictContextPolicy, DictItemContextMode); v != ContextPolicySoft {
			t.Fatalf("context policy=%q", v)
		}
		if err := ensureUpstreamCaps(db, false); err != nil {
			t.Fatal(err)
		}
		var n int64
		db.Model(&UpstreamModelCap{}).Count(&n)
		if n < 100 {
			t.Fatalf("expected seeded caps, got %d", n)
		}
		if err := ensureUpstreamCaps(db, false); err != nil {
			t.Fatal(err)
		}
		var n2 int64
		db.Model(&UpstreamModelCap{}).Count(&n2)
		if n2 != n {
			t.Fatalf("count drifted %d -> %d", n, n2)
		}
		var row UpstreamModelCap
		if err := db.First(&row).Error; err != nil {
			t.Fatal(err)
		}
		row.Source = CapSourceCustom
		row.MaxOutputTokens = 42
		if err := db.Save(&row).Error; err != nil {
			t.Fatal(err)
		}
		if err := ensureUpstreamCaps(db, true); err != nil {
			t.Fatal(err)
		}
		var again UpstreamModelCap
		if err := db.First(&again, row.ID).Error; err != nil {
			t.Fatal(err)
		}
		if again.MaxOutputTokens != 42 || again.Source != CapSourceCustom {
			t.Fatalf("custom overwritten: %+v", again)
		}
	})
}
