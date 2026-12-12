package data

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Versioned schema migrations.
//
// Design (small and auditable on purpose):
//
//   - t_schema_migration holds one row per applied migration version.
//   - Migrations are an ordered list in code (migrations.go). A migration is a Go function that
//     receives a transaction; its version row is written in the SAME transaction, so on
//     PostgreSQL and SQLite "DDL + marker" is atomic. MySQL commits DDL implicitly, so migrations
//     must be idempotent there (the shipped ones are).
//   - Concurrent instances serialise on a database-wide lock (WithLock), re-read the applied
//     versions after acquiring it and only run what is still pending.
//   - A pre-existing production database (application tables, no t_schema_migration) is adopted:
//     the v1 baseline runs idempotently over it (AutoMigrate only adds what is missing) and is
//     then recorded. Nothing is dropped or rewritten.

// EnvAutoMigrate switches automatic migration at startup. "0"/"false"/"off"/"no" disables it:
// the process then only verifies that the schema is current and refuses to start otherwise
// (run `migrate up` as a separate step instead).
const EnvAutoMigrate = "AI_PANEL_AUTO_MIGRATE"

// AutoMigrateEnabled reports whether Open() should run pending migrations (default: yes).
func AutoMigrateEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvAutoMigrate))) {
	case "0", "false", "off", "no":
		return false
	}
	return true
}

// SchemaMigration is one applied migration version.
type SchemaMigration struct {
	Version   int       `gorm:"primaryKey;autoIncrement:false"`
	Name      string    `gorm:"size:128;not null"`
	AppliedAt time.Time `gorm:"not null"`
	AppliedBy string    `gorm:"size:128"`
}

func (SchemaMigration) TableName() string { return "t_schema_migration" }

// Migration is one ordered schema change.
type Migration struct {
	Version int
	Name    string
	// Up applies the change inside tx. It must be idempotent (safe to re-run) because MySQL
	// cannot roll DDL back and because v1 is deliberately re-applied over legacy databases.
	Up func(tx *gorm.DB) error
}

// MigrationState describes where a database stands relative to a migration list.
type MigrationState struct {
	Driver            string
	HasMigrationTable bool
	// LegacySchema: application tables exist but no migration table (a pre-migrator database).
	LegacySchema bool
	Applied      []SchemaMigration
	Current      int // highest applied version (0 = none)
	Latest       int // highest version known to this binary
	Pending      []Migration
	// Newer: the database has versions this binary does not know about (rolled-back binary).
	Newer []int
}

// UpToDate means nothing is pending.
func (s MigrationState) UpToDate() bool { return s.HasMigrationTable && len(s.Pending) == 0 }

// MigrateOptions tunes MigrateUp.
type MigrateOptions struct {
	Migrations  []Migration   // default: the built-in list
	LockTimeout time.Duration // default: AI_PANEL_MIGRATE_LOCK_TIMEOUT / 5m
	Logf        func(format string, args ...any)
}

func (o MigrateOptions) migs() []Migration {
	if o.Migrations != nil {
		return o.Migrations
	}
	return builtinMigrations()
}

func (o MigrateOptions) logf(format string, args ...any) {
	if o.Logf != nil {
		o.Logf(format, args...)
		return
	}
	slog.Info(fmt.Sprintf(format, args...), "event", "db_migrate")
}

// MigrateResult reports what MigrateUp did in THIS process.
type MigrateResult struct {
	Applied []int // versions this call executed (empty if another instance did the work)
	Adopted bool  // a legacy database was taken over
}

func validateMigrations(ms []Migration) error {
	last := 0
	for _, m := range ms {
		if m.Version <= last {
			return fmt.Errorf("migrations must have strictly increasing versions starting at 1 (got %d after %d)", m.Version, last)
		}
		if m.Up == nil {
			return fmt.Errorf("migration v%d has no Up func", m.Version)
		}
		last = m.Version
	}
	return nil
}

// GetMigrationState inspects db without changing it.
func GetMigrationState(db *gorm.DB) (MigrationState, error) {
	return stateFor(db, builtinMigrations())
}

func stateFor(db *gorm.DB, migs []Migration) (MigrationState, error) {
	st := MigrationState{Driver: DriverName(db)}
	if len(migs) > 0 {
		st.Latest = migs[len(migs)-1].Version
	}
	m := db.Migrator()
	st.HasMigrationTable = m.HasTable(&SchemaMigration{})
	if st.HasMigrationTable {
		if err := db.Order("version asc").Find(&st.Applied).Error; err != nil {
			return st, fmt.Errorf("read %s: %w", (SchemaMigration{}).TableName(), err)
		}
	} else {
		st.LegacySchema = m.HasTable(&User{})
	}
	have := map[int]bool{}
	for _, a := range st.Applied {
		have[a.Version] = true
		if a.Version > st.Current {
			st.Current = a.Version
		}
	}
	known := map[int]bool{}
	for _, mg := range migs {
		known[mg.Version] = true
		if !have[mg.Version] {
			st.Pending = append(st.Pending, mg)
		}
	}
	for _, a := range st.Applied {
		if !known[a.Version] {
			st.Newer = append(st.Newer, a.Version)
		}
	}
	return st, nil
}

// MigrateUp applies every pending migration, in order, under the cluster-wide lock.
// It is safe to call from many instances at once and when nothing is pending (then it does not
// even take the lock).
func MigrateUp(ctx context.Context, db *gorm.DB, opt MigrateOptions) (MigrateResult, error) {
	var res MigrateResult
	migs := opt.migs()
	if err := validateMigrations(migs); err != nil {
		return res, err
	}
	// Fast path: already current -> no lock, no writes.
	if st, err := stateFor(db, migs); err == nil && st.UpToDate() {
		return res, nil
	}
	err := WithLock(ctx, db, "schema-migrate", opt.LockTimeout, func() error {
		// Re-read inside the lock: another instance may have finished while we waited.
		st, err := stateFor(db, migs)
		if err != nil {
			return err
		}
		if st.UpToDate() {
			opt.logf("schema already migrated by another instance (v%d)", st.Current)
			return nil
		}
		if !st.HasMigrationTable {
			if st.LegacySchema {
				res.Adopted = true
				opt.logf("legacy database detected (application tables exist, no %s): adopting it; the v1 baseline runs idempotently and adds only what is missing, nothing is dropped",
					(SchemaMigration{}).TableName())
			}
			if err := db.AutoMigrate(&SchemaMigration{}); err != nil {
				return fmt.Errorf("create %s: %w", (SchemaMigration{}).TableName(), err)
			}
			if st, err = stateFor(db, migs); err != nil {
				return err
			}
		}
		if len(st.Newer) > 0 {
			slog.Warn("db_schema_newer", "event", "db_schema_newer", "versions", st.Newer, "latest_known", st.Latest,
				"msg", "database has migrations unknown to this binary (older binary after a rollback?)")
		}
		by := appliedBy()
		for _, mg := range st.Pending {
			opt.logf("applying migration v%d %q", mg.Version, mg.Name)
			start := time.Now()
			err := db.Transaction(func(tx *gorm.DB) error {
				if err := mg.Up(tx); err != nil {
					return err
				}
				return tx.Create(&SchemaMigration{Version: mg.Version, Name: mg.Name, AppliedAt: time.Now().UTC(), AppliedBy: by}).Error
			})
			if err != nil {
				return fmt.Errorf("migration v%d (%s) failed: %w", mg.Version, mg.Name, err)
			}
			res.Applied = append(res.Applied, mg.Version)
			opt.logf("migration v%d applied in %s", mg.Version, time.Since(start).Round(time.Millisecond))
		}
		return nil
	})
	return res, err
}

func appliedBy() string {
	host, _ := os.Hostname()
	return ClipString(fmt.Sprintf("%s/pid=%d", host, os.Getpid()), 128)
}

// ErrSchemaOutOfDate is returned by CheckSchema / EnsureSchema when migrations are pending but
// automatic migration is disabled.
var ErrSchemaOutOfDate = errors.New("database schema is out of date")

// CheckSchema verifies the schema is fully migrated and matches the models, without changing it.
func CheckSchema(db *gorm.DB) error {
	st, err := GetMigrationState(db)
	if err != nil {
		return err
	}
	if !st.HasMigrationTable || len(st.Pending) > 0 {
		var pend []string
		for _, p := range st.Pending {
			pend = append(pend, fmt.Sprintf("v%d", p.Version))
		}
		kind := "pending: " + strings.Join(pend, ", ")
		if st.LegacySchema {
			kind = "legacy database without " + (SchemaMigration{}).TableName() + " (needs adoption)"
		}
		return fmt.Errorf("%w (current v%d, need v%d; %s): run `migrate up` (or `gateway migrate up`) before starting, or unset %s",
			ErrSchemaOutOfDate, st.Current, st.Latest, kind, EnvAutoMigrate)
	}
	return VerifySchema(db)
}

// EnsureSchema is what Open() calls: migrate (default) or only verify (AI_PANEL_AUTO_MIGRATE=0),
// then check the schema really matches the models.
func EnsureSchema(ctx context.Context, db *gorm.DB) error {
	if !AutoMigrateEnabled() {
		return CheckSchema(db)
	}
	if _, err := MigrateUp(ctx, db, MigrateOptions{}); err != nil {
		return err
	}
	return VerifySchema(db)
}

// VerifySchema fails when a model's table or a model column is missing in the database
// ("schema drift": a model changed without a migration). Extra columns/tables are ignored.
func VerifySchema(db *gorm.DB) error {
	var problems []string
	for _, m := range AllModels() {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(m); err != nil {
			return err
		}
		table := stmt.Schema.Table
		if !db.Migrator().HasTable(table) {
			problems = append(problems, "table "+table+" is missing")
			continue
		}
		cols, err := db.Migrator().ColumnTypes(m)
		if err != nil {
			return fmt.Errorf("inspect %s: %w", table, err)
		}
		have := map[string]bool{}
		for _, c := range cols {
			have[strings.ToLower(c.Name())] = true
		}
		var missing []string
		for _, name := range stmt.Schema.DBNames {
			if !have[strings.ToLower(name)] {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			problems = append(problems, fmt.Sprintf("%s lacks column(s) %s", table, strings.Join(missing, ", ")))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("schema drift between models and database: %s. A migration is required (docs/DATABASE.md)", strings.Join(problems, "; "))
	}
	return nil
}
