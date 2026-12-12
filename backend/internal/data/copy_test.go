package data

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

// richSQLite builds a SQLite database with realistic and awkward data: the full demo dataset
// (12k request logs, NULL pointers, bools, times), encrypted credentials, unicode, and columns
// whose value equals / differs from their gorm `default:` tag.
func richSQLite(t *testing.T) *gorm.DB {
	t.Helper()
	db, _ := testpg.OpenSQLite(t)
	if _, err := MigrateUp(context.Background(), db, MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
		t.Fatal(err)
	}
	if err := SeedIfEmpty(db); err != nil {
		t.Fatal(err)
	}
	if _, err := ResetDemo(db, time.Now(), 7); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	// raw inserts: gorm Create would turn zero values into the column defaults
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.Exec(`INSERT INTO t_provider (provider_code, provider_name, base_url, api_key, protocol, priority, enabled, health_status, config_json, created_at, updated_at, deleted)
		VALUES ('zz-copy', 'Copy 中文 ✓ test', 'https://x.example', 'enc:v1:Zm9vYmFyQ0lQSEVSVEVYVA_-==', 'openai', 0, ?, 0, '{"a":"b?c"}', ?, ?, ?)`, false, now, now, true).Error)
	var prov Provider
	must(db.Where("provider_code = ?", "zz-copy").First(&prov).Error)
	must(db.Exec(`INSERT INTO t_provider_api_key (provider_id, key_name, key_cipher, enabled, weight, rate_limit_per_minute, daily_quota, status, created_at, updated_at)
		VALUES (?, 'zero-weight', 'enc:v1:AAECAwQFBgcICQoLDA0ODw', ?, 0, 0, 0, 'active', ?, ?)`, prov.ID, false, now, now).Error)
	must(db.Exec(`INSERT INTO t_billing_account (user_id, balance, total_granted, total_spent, billing_rate, currency, updated_at) VALUES (987654, 0.1234567890123, 1e-9, 12345678.901234567, 1, 'USD', ?)`, now).Error)
	return db
}

func hashOf(t *testing.T, db *gorm.DB, model interface{}) string {
	t.Helper()
	sch, err := parseModel(db, model)
	if err != nil {
		t.Fatal(err)
	}
	h, err := tableHash(context.Background(), db, model, sch, 300)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestCopySQLiteToPostgresRoundTrip(t *testing.T) {
	src := richSQLite(t)
	pg, _ := testpg.OpenPG(t)
	ctx := context.Background()
	quiet := MigrateOptions{Logf: func(string, ...any) {}}

	// dry run: counts only, nothing written, works even before the destination is migrated
	res, err := CopyDatabase(ctx, src, pg, CopyOptions{DryRun: true})
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	var total int64
	for _, r := range res {
		total += r.SourceRows
		if r.Copied != 0 {
			t.Fatalf("dry run copied %s", r.Table)
		}
	}
	if total < 12000 {
		t.Fatalf("unexpectedly small source: %d rows", total)
	}
	if pg.Migrator().HasTable(&User{}) {
		t.Fatal("dry run must not touch the destination")
	}

	// a real copy needs a migrated destination
	if _, err := CopyDatabase(ctx, src, pg, CopyOptions{}); err == nil || !strings.Contains(err.Error(), "not migrated") {
		t.Fatalf("copy into unmigrated destination: %v", err)
	}
	if _, err := MigrateUp(ctx, pg, quiet); err != nil {
		t.Fatal(err)
	}
	res, err = CopyDatabase(ctx, src, pg, CopyOptions{BatchSize: 250})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	for _, r := range res {
		if !r.Verified || r.SourceRows != r.DestRows || r.Copied != r.SourceRows || r.SourceHash != r.DestHash {
			t.Fatalf("table %s not faithfully copied: %+v", r.Table, r)
		}
	}

	// independent spot checks on the destination
	var p Provider
	if err := pg.Where("provider_code = ?", "zz-copy").First(&p).Error; err != nil {
		t.Fatal(err)
	}
	if p.APIKey != "enc:v1:Zm9vYmFyQ0lQSEVSVEVYVA_-==" || p.ProviderName != "Copy 中文 ✓ test" || p.Enabled || !p.Deleted || p.ConfigJSON != `{"a":"b?c"}` {
		t.Fatalf("provider altered: %+v", p)
	}
	var k ProviderAPIKey
	if err := pg.Where("key_name = ?", "zero-weight").First(&k).Error; err != nil {
		t.Fatal(err)
	}
	if k.KeyCipher != "enc:v1:AAECAwQFBgcICQoLDA0ODw" || k.Weight != 0 || k.RateLimitPerMinute != 0 || k.Enabled {
		t.Fatalf("zero values replaced by column defaults: %+v", k)
	}
	var acc BillingAccount
	if err := pg.Where("user_id = ?", 987654).First(&acc).Error; err != nil || acc.Balance != 0.1234567890123 || acc.TotalSpent != 12345678.901234567 || acc.TotalGranted != 1e-9 {
		t.Fatalf("float precision lost: %+v %v", acc, err)
	}
	// ids preserved
	var maxSrc, maxDst int64
	src.Model(&RequestLog{}).Select("MAX(id)").Scan(&maxSrc)
	pg.Model(&RequestLog{}).Select("MAX(id)").Scan(&maxDst)
	if maxSrc != maxDst || maxSrc == 0 {
		t.Fatalf("primary keys not preserved: %d vs %d", maxSrc, maxDst)
	}
	// sequences repaired: inserts without an id must not collide
	for i, m := range []interface{}{
		&RequestLog{RequestID: "after-copy", ModelID: "m", CreatedAt: time.Now()},
		&AlertEvent{Title: "after copy", CreatedAt: time.Now()},
		&User{Username: "after-copy", Email: "after@copy", PasswordHash: "x"},
		&QuotaLedger{Kind: "adjust", Amount: 1, CreatedAt: time.Now()},
	} {
		if err := pg.Create(m).Error; err != nil {
			t.Fatalf("insert %d after copy (sequence not reset?): %v", i, err)
		}
	}
	if rl := (RequestLog{}); pg.Where("request_id = ?", "after-copy").First(&rl).Error != nil || rl.ID <= maxDst {
		t.Fatalf("new id %d must exceed copied max %d", rl.ID, maxDst)
	}
	pg.Where("request_id = ?", "after-copy").Delete(&RequestLog{})
	pg.Where("title = ?", "after copy").Delete(&AlertEvent{})
	pg.Where("username = ?", "after-copy").Delete(&User{})
	pg.Where("kind = ? AND amount = 1 AND note = ''", "adjust").Delete(&QuotaLedger{})

	// refuses a non-empty destination, --replace overwrites
	if _, err := CopyDatabase(ctx, src, pg, CopyOptions{}); err == nil || !strings.Contains(err.Error(), "already has") {
		t.Fatalf("second copy into populated destination must be refused, got %v", err)
	}
	if _, err := CopyDatabase(ctx, src, pg, CopyOptions{Replace: true}); err != nil {
		t.Fatalf("replace: %v", err)
	}

	// round trip: PostgreSQL -> a new SQLite database; every table fingerprint equals the original
	back, _ := testpg.OpenSQLite(t)
	if _, err := MigrateUp(ctx, back, quiet); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyDatabase(ctx, pg, back, CopyOptions{}); err != nil {
		t.Fatalf("copy back: %v", err)
	}
	for _, m := range AllModels() {
		if a, b := hashOf(t, src, m), hashOf(t, back, m); a != b {
			sch, _ := parseModel(src, m)
			t.Errorf("round trip changed table %s", sch.Table)
		}
	}
}

// A failure part-way through (PostgreSQL rejects a NUL byte that SQLite happily stores) must roll
// the whole destination back: no half-copied database.
func TestCopyFailureRollsBackDestination(t *testing.T) {
	src := richSQLite(t)
	pg, _ := testpg.OpenPG(t)
	ctx := context.Background()
	if _, err := MigrateUp(ctx, pg, MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
		t.Fatal(err)
	}
	if err := src.Exec(`INSERT INTO t_skill (name, content, enabled, created_at, updated_at) VALUES (?, 'bad' || char(0) || 'byte', 1, ?, ?)`, "nul", time.Now(), time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	_, err := CopyDatabase(ctx, src, pg, CopyOptions{})
	if err == nil {
		t.Fatal("PostgreSQL must reject the NUL byte and the copy must fail")
	}
	for _, m := range []interface{}{&User{}, &RequestLog{}, &Provider{}} {
		var n int64
		pg.Model(m).Count(&n)
		if n != 0 {
			t.Fatalf("destination not rolled back: %T has %d rows", m, n)
		}
	}
}
