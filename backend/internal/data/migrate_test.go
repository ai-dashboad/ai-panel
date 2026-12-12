package data

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

func ctx() context.Context { return context.Background() }

func versions(t *testing.T, db *gorm.DB) []int {
	t.Helper()
	var rows []SchemaMigration
	if err := db.Order("version").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	var v []int
	for _, r := range rows {
		v = append(v, r.Version)
	}
	return v
}

func TestMigrateFreshDatabase(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		st, err := GetMigrationState(db)
		if err != nil || st.HasMigrationTable || st.LegacySchema || len(st.Pending) != len(builtinMigrations()) {
			t.Fatalf("fresh state: %+v err=%v", st, err)
		}
		if err := CheckSchema(db); !errors.Is(err, ErrSchemaOutOfDate) {
			t.Fatalf("CheckSchema on fresh db: %v", err)
		}
		res, err := MigrateUp(ctx(), db, MigrateOptions{})
		if err != nil || len(res.Applied) != len(builtinMigrations()) || res.Applied[0] != 1 || res.Adopted {
			t.Fatalf("MigrateUp: %+v %v", res, err)
		}
		if got := versions(t, db); len(got) != len(builtinMigrations()) || got[0] != 1 {
			t.Fatalf("versions %v", got)
		}
		if err := CheckSchema(db); err != nil {
			t.Fatalf("CheckSchema after up: %v", err)
		}
		// idempotent: nothing applied the second time
		res, err = MigrateUp(ctx(), db, MigrateOptions{})
		if err != nil || len(res.Applied) != 0 {
			t.Fatalf("second MigrateUp: %+v %v", res, err)
		}
		if got := versions(t, db); len(got) != len(builtinMigrations()) {
			t.Fatalf("versions after repeat %v", got)
		}
		var sm SchemaMigration
		if err := db.First(&sm, 1).Error; err != nil || sm.Name == "" || sm.AppliedBy == "" || sm.AppliedAt.IsZero() {
			t.Fatalf("marker row %+v %v", sm, err)
		}
	})
}

// A production database created by the old "AutoMigrate on every boot" code: tables with data,
// an older column set, and no t_schema_migration table.
func TestMigrateAdoptsLegacyDatabase(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if err := db.AutoMigrate(AllModels()...); err != nil { // what the old Open() did
			t.Fatal(err)
		}
		now := time.Now()
		u := User{Username: "alice", Email: "a@x", PasswordHash: "h", Role: "employee", Status: 1, CreatedAt: now, UpdatedAt: now}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&Provider{ProviderCode: "p", ProviderName: "P", BaseURL: "u", APIKey: "enc:v1:KEEP", CreatedAt: now, UpdatedAt: now}).Error; err != nil {
			t.Fatal(err)
		}
		// Simulate a deployment from before some columns existed.
		for _, c := range []struct {
			model interface{ TableName() string }
			col   string
		}{
			{User{}, "timezone"}, {ProviderAPIKey{}, "last_checked_at"}, {RequestLog{}, "provider_key_id"},
		} {
			if err := db.Migrator().DropColumn(c.model, c.col); err != nil {
				t.Fatalf("drop %s.%s: %v", c.model.TableName(), c.col, err)
			}
		}
		if db.Migrator().HasTable(&SchemaMigration{}) {
			t.Fatal("legacy fixture must not have a migration table")
		}
		st, _ := GetMigrationState(db)
		if !st.LegacySchema || st.HasMigrationTable {
			t.Fatalf("legacy not detected: %+v", st)
		}
		if err := VerifySchema(db); err == nil || !strings.Contains(err.Error(), "timezone") {
			t.Fatalf("drift must be reported before adoption, got %v", err)
		}

		res, err := MigrateUp(ctx(), db, MigrateOptions{})
		if err != nil || !res.Adopted || len(res.Applied) != len(builtinMigrations()) {
			t.Fatalf("adopt: %+v %v", res, err)
		}
		if got := versions(t, db); len(got) != len(builtinMigrations()) || got[0] != 1 {
			t.Fatalf("versions %v", got)
		}
		if err := VerifySchema(db); err != nil {
			t.Fatalf("columns not restored: %v", err)
		}
		// data intact
		var got User
		if err := db.Where("username = ?", "alice").First(&got).Error; err != nil || got.Email != "a@x" || got.ID != u.ID {
			t.Fatalf("user lost: %+v %v", got, err)
		}
		var p Provider
		if err := db.Where("provider_code = ?", "p").First(&p).Error; err != nil || p.APIKey != "enc:v1:KEEP" {
			t.Fatalf("provider changed: %+v %v", p, err)
		}
		// repeat: no second adoption
		res, err = MigrateUp(ctx(), db, MigrateOptions{})
		if err != nil || res.Adopted || len(res.Applied) != 0 {
			t.Fatalf("repeat: %+v %v", res, err)
		}
	})
}

func TestMigrateFailureRollsBackAndRetries(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		boom := errors.New("boom")
		fail := true
		migs := []Migration{
			{Version: 1, Name: "base", Up: migrateV1Baseline},
			{Version: 2, Name: "extra", Up: func(tx *gorm.DB) error {
				if err := tx.Exec("CREATE TABLE t_extra (id integer primary key)").Error; err != nil {
					return err
				}
				if fail {
					return boom
				}
				return nil
			}},
		}
		res, err := MigrateUp(ctx(), db, MigrateOptions{Migrations: migs})
		if err == nil || !errors.Is(err, boom) || !strings.Contains(err.Error(), "v2") {
			t.Fatalf("want clear v2 failure, got %v", err)
		}
		if len(res.Applied) != 1 || res.Applied[0] != 1 {
			t.Fatalf("v1 should have committed: %+v", res)
		}
		if got := versions(t, db); len(got) != 1 {
			t.Fatalf("failed migration must not be recorded: %v", got)
		}
		if driver != "mysql" && db.Migrator().HasTable("t_extra") {
			t.Fatal("DDL of the failed migration must roll back (transactional DDL)")
		}
		fail = false
		res, err = MigrateUp(ctx(), db, MigrateOptions{Migrations: migs})
		if err != nil || len(res.Applied) != 1 || res.Applied[0] != 2 {
			t.Fatalf("retry: %+v %v", res, err)
		}
		if got := versions(t, db); len(got) != 2 {
			t.Fatalf("versions %v", got)
		}
	})
}

func TestAutoMigrateDisabled(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		t.Setenv(EnvAutoMigrate, "0")
		if AutoMigrateEnabled() {
			t.Fatal("AI_PANEL_AUTO_MIGRATE=0 not honoured")
		}
		err := EnsureSchema(ctx(), db)
		if !errors.Is(err, ErrSchemaOutOfDate) || !strings.Contains(err.Error(), "migrate up") {
			t.Fatalf("want actionable out-of-date error, got %v", err)
		}
		if db.Migrator().HasTable(&User{}) || db.Migrator().HasTable(&SchemaMigration{}) {
			t.Fatal("disabled auto-migrate must not create anything")
		}
		if _, err := MigrateUp(ctx(), db, MigrateOptions{}); err != nil { // the explicit command
			t.Fatal(err)
		}
		if err := EnsureSchema(ctx(), db); err != nil {
			t.Fatalf("after explicit up: %v", err)
		}
		t.Setenv(EnvAutoMigrate, "")
		if !AutoMigrateEnabled() {
			t.Fatal("default must be enabled")
		}
	})
}

// A DB migrated by a newer binary: warn, keep working (migrations are additive by policy).
func TestSchemaNewerThanBinary(t *testing.T) {
	db, _ := testpg.OpenSQLite(t)
	if _, err := MigrateUp(ctx(), db, MigrateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&SchemaMigration{Version: 99, Name: "future", AppliedAt: time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	st, _ := GetMigrationState(db)
	if len(st.Newer) != 1 || st.Newer[0] != 99 || !st.UpToDate() {
		t.Fatalf("%+v", st)
	}
	if err := EnsureSchema(ctx(), db); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationListIsValid(t *testing.T) {
	if err := validateMigrations(builtinMigrations()); err != nil {
		t.Fatal(err)
	}
	if LatestMigrationVersion() < 1 {
		t.Fatal("latest")
	}
	if err := validateMigrations([]Migration{{Version: 2, Up: func(*gorm.DB) error { return nil }}, {Version: 2, Up: func(*gorm.DB) error { return nil }}}); err == nil {
		t.Fatal("duplicate versions must be rejected")
	}
}

// Three application instances boot at the same time against one database: Open-equivalent
// (migrate) + SeedIfEmpty. Exactly one executes the migration; seed data is not duplicated.
func TestConcurrentInstancesMigrateAndSeedOnce(t *testing.T) {
	t.Setenv("AI_PANEL_ADMIN_PASSWORD", "initial-pass-1")
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		const instances = 3
		dbs := make([]*gorm.DB, instances)
		for i := range dbs {
			dbs[i] = testpg.Open(t, driver, dsn)
		}
		var (
			wg      sync.WaitGroup
			start   = make(chan struct{})
			errs    = make([]error, instances)
			applied = make([][]int, instances)
		)
		for i := 0; i < instances; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				res, err := MigrateUp(ctx(), dbs[i], MigrateOptions{})
				applied[i] = res.Applied
				if err == nil {
					err = VerifySchema(dbs[i])
				}
				if err == nil {
					err = SeedIfEmpty(dbs[i])
				}
				errs[i] = err
			}(i)
		}
		close(start)
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("instance %d: %v", i, err)
			}
		}
		runs := 0
		for _, a := range applied {
			runs += len(a)
		}
		if runs != len(builtinMigrations()) {
			t.Fatalf("each migration must execute exactly once; executed %d migration runs across instances (%v), want %d", runs, applied, len(builtinMigrations()))
		}
		if got := versions(t, db); len(got) != len(builtinMigrations()) || got[0] != 1 {
			t.Fatalf("versions %v", got)
		}
		count := func(model interface{}) int64 {
			var n int64
			if err := db.Model(model).Count(&n).Error; err != nil {
				t.Fatal(err)
			}
			return n
		}
		wantEq := func(name string, got, want int64) {
			if got != want {
				t.Errorf("%s: %d rows, want %d", name, got, want)
			}
		}
		wantEq("users", count(&User{}), 1)
		wantEq("billing accounts", count(&BillingAccount{}), 1)
		wantEq("pool", count(&PoolAccount{}), 1)
		wantEq("alert config", count(&AlertConfig{}), 1)
		wantEq("routing config", count(&RoutingConfig{}), 1)
		wantEq("quota ledger", count(&QuotaLedger{}), 1)
		wantEq("platform manual", func() int64 {
			var n int64
			db.Model(&PlatformConfig{}).Where("platform = ?", "manual").Count(&n)
			return n
		}(), 1)
		wantEq("platform recharge", func() int64 {
			var n int64
			db.Model(&PlatformConfig{}).Where("platform = ?", RechargePlatform).Count(&n)
			return n
		}(), 1)
		for _, c := range []struct{ table, col string }{
			{"t_provider", "provider_code"}, {"t_model", "model_id"}, {"t_model_group", "group_code"},
			{"t_product_sku", "platform || ':' || sku"},
		} {
			var dup int64
			q := fmt.Sprintf("SELECT COUNT(*) FROM (SELECT %[2]s k FROM %[1]s GROUP BY %[2]s HAVING COUNT(*) > 1) d", c.table, c.col)
			if err := db.Raw(q).Scan(&dup).Error; err != nil {
				t.Fatal(err)
			}
			if dup != 0 {
				t.Errorf("%s has %d duplicated %s values", c.table, dup, c.col)
			}
		}
		var dupMembers, dupLabels int64
		db.Raw("SELECT COUNT(*) FROM (SELECT 1 FROM t_model_group_member GROUP BY group_id, model_id HAVING COUNT(*) > 1) d").Scan(&dupMembers)
		db.Raw("SELECT COUNT(*) FROM (SELECT 1 FROM t_model_label GROUP BY model_id, label HAVING COUNT(*) > 1) d").Scan(&dupLabels)
		if dupMembers != 0 || dupLabels != 0 {
			t.Errorf("duplicate catalog links: members=%d labels=%d", dupMembers, dupLabels)
		}
		// a late-starting 4th instance sees everything done
		res, err := MigrateUp(ctx(), db, MigrateOptions{})
		if err != nil || len(res.Applied) != 0 {
			t.Fatalf("late instance: %+v %v", res, err)
		}
		if err := SeedIfEmpty(db); err != nil || count(&User{}) != 1 {
			t.Fatalf("late seed: %v users=%d", err, count(&User{}))
		}
	})
}

// The lock itself: critical sections never overlap, across independent connection pools.
func TestWithLockMutualExclusion(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		var (
			wg      sync.WaitGroup
			mu      sync.Mutex
			inside  int
			maxSeen int
		)
		for i := 0; i < 4; i++ {
			conn := testpg.Open(t, driver, dsn)
			wg.Add(1)
			go func() {
				defer wg.Done()
				err := WithLock(ctx(), conn, "unit", 20*time.Second, func() error {
					mu.Lock()
					inside++
					if inside > maxSeen {
						maxSeen = inside
					}
					mu.Unlock()
					time.Sleep(60 * time.Millisecond)
					mu.Lock()
					inside--
					mu.Unlock()
					return nil
				})
				if err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if maxSeen != 1 {
			t.Fatalf("critical sections overlapped: %d", maxSeen)
		}
	})
}

func TestWithLockTimeout(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		other := testpg.Open(t, driver, dsn)
		hold := make(chan struct{})
		held := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = WithLock(ctx(), db, "tmo", 5*time.Second, func() error { close(held); <-hold; return nil })
		}()
		<-held
		err := WithLock(ctx(), other, "tmo", 400*time.Millisecond, func() error { t.Error("must not run"); return nil })
		if !errors.Is(err, ErrLockTimeout) {
			t.Fatalf("want ErrLockTimeout, got %v", err)
		}
		close(hold)
		<-done
		// released: acquirable again
		if err := WithLock(ctx(), other, "tmo", time.Second, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
	})
}
