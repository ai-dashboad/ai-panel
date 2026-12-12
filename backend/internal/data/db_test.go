package data

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
)

func TestConfigFromEnv(t *testing.T) {
	clear := func() {
		for _, k := range []string{"DATABASE_DRIVER", "DATABASE_DSN", EnvDBMaxOpen, EnvDBMaxIdle, EnvDBConnMaxLifetime} {
			t.Setenv(k, "")
		}
	}
	clear()
	cfg, err := ConfigFromEnv()
	if err != nil || cfg.Driver != DriverSQLite || !strings.HasPrefix(cfg.DSN, "file:ai_panel.db") || cfg.MaxOpen != 50 {
		t.Fatalf("default: %+v %v", cfg, err)
	}
	t.Setenv("DATABASE_DSN", "postgres://u:p@h:5432/d?sslmode=disable")
	if cfg, _ = ConfigFromEnv(); cfg.Driver != DriverPostgres || cfg.MaxOpen != 25 || cfg.MaxIdle != 10 || cfg.ConnMaxLifetime != time.Hour {
		t.Fatalf("postgres url inferred: %+v", cfg)
	}
	t.Setenv("DATABASE_DSN", "user:pw@tcp(h:3306)/d")
	if cfg, _ = ConfigFromEnv(); cfg.Driver != DriverMySQL { // historical behaviour
		t.Fatalf("legacy dsn-only => mysql: %+v", cfg)
	}
	t.Setenv("DATABASE_DRIVER", "PostgreSQL")
	t.Setenv("DATABASE_DSN", "host=h user=u dbname=d")
	t.Setenv(EnvDBMaxOpen, "7")
	t.Setenv(EnvDBMaxIdle, "3")
	t.Setenv(EnvDBConnMaxLifetime, "90s")
	if cfg, err = ConfigFromEnv(); err != nil || cfg.Driver != DriverPostgres || cfg.MaxOpen != 7 || cfg.MaxIdle != 3 || cfg.ConnMaxLifetime != 90*time.Second {
		t.Fatalf("explicit: %+v %v", cfg, err)
	}
	t.Setenv(EnvDBMaxOpen, "many")
	if _, err = ConfigFromEnv(); err == nil {
		t.Fatal("bad AI_PANEL_DB_MAX_OPEN must be rejected")
	}
	t.Setenv(EnvDBMaxOpen, "")
	t.Setenv("DATABASE_DRIVER", "oracle")
	if _, err = ConfigFromEnv(); err == nil {
		t.Fatal("unknown driver must be rejected (no silent fallback to sqlite)")
	}
	t.Setenv("DATABASE_DRIVER", "postgres")
	t.Setenv("DATABASE_DSN", "")
	if _, err = ConfigFromEnv(); err == nil {
		t.Fatal("postgres without DSN must be rejected")
	}
}

func TestRedactDSN(t *testing.T) {
	for in, want := range map[string]string{
		"postgres://u:secret@h/d?sslmode=disable": "postgres://u:xxxxx@h/d?sslmode=disable",
		"host=h user=u password=secret dbname=d":  "host=h user=u password=xxxxx dbname=d",
		"user:secret@tcp(h:3306)/d":               "user:xxxxx@tcp(h:3306)/d",
		"file:/data/ai_panel.db?cache=shared":     "file:/data/ai_panel.db?cache=shared",
	} {
		if got := RedactDSN(in); got != want {
			t.Errorf("RedactDSN(%q) = %q, want %q", in, got, want)
		}
	}
}

// Open() against a real PostgreSQL via the environment, in both DSN spellings.
func TestOpenPostgresFromEnv(t *testing.T) {
	kv := testpg.NewDSN(t) // "host=/tmp/aipgXXX port=N user=postgres sslmode=disable dbname=tNN"
	fields := map[string]string{}
	for _, f := range strings.Fields(kv) {
		k, v, _ := strings.Cut(f, "=")
		fields[k] = v
	}
	if fields["host"] == "" {
		t.Skip("external server DSN; URL form not derivable")
	}
	u := url.URL{Scheme: "postgres", User: url.User(fields["user"]), Path: "/" + fields["dbname"]}
	q := url.Values{"host": {fields["host"]}, "port": {fields["port"]}, "sslmode": {"disable"}}
	u.RawQuery = q.Encode()

	for name, dsn := range map[string]string{"key=value": kv, "url": u.String()} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_DRIVER", "postgres")
			t.Setenv("DATABASE_DSN", dsn)
			t.Setenv(EnvDBMaxOpen, "6")
			t.Setenv("AI_PANEL_ADMIN_PASSWORD", "initial-pass-1")
			db, err := Open()
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, _ := db.DB()
			defer sqlDB.Close()
			if sqlDB.Stats().MaxOpenConnections != 6 {
				t.Fatalf("pool size not applied: %+v", sqlDB.Stats())
			}
			if DriverName(db) != DriverPostgres {
				t.Fatal(DriverName(db))
			}
			if err := SeedIfEmpty(db); err != nil {
				t.Fatal(err)
			}
			if err := CheckSchema(db); err != nil {
				t.Fatal(err)
			}
			// second boot (second instance): nothing to migrate, seed is a no-op
			db2, err := Open()
			if err != nil {
				t.Fatal(err)
			}
			s2, _ := db2.DB()
			defer s2.Close()
			if err := SeedIfEmpty(db2); err != nil {
				t.Fatal(err)
			}
			var n int64
			db2.Model(&User{}).Count(&n)
			if n != 1 {
				t.Fatalf("%d users", n)
			}
		})
	}
}

// With AI_PANEL_AUTO_MIGRATE=0 a process must refuse to start on an unmigrated database and
// start fine once an operator ran the migration.
func TestOpenWithAutoMigrateOff(t *testing.T) {
	dsn := testpg.NewDSN(t)
	t.Setenv("DATABASE_DRIVER", "postgres")
	t.Setenv("DATABASE_DSN", dsn)
	t.Setenv(EnvAutoMigrate, "0")
	if _, err := Open(); err == nil || !strings.Contains(err.Error(), "migrate up") {
		t.Fatalf("want refusal with instructions, got %v", err)
	}
	db, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateUp(ctx(), db, MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
		t.Fatal(err)
	}
	if s, _ := db.DB(); s != nil {
		s.Close()
	}
	db, err = Open()
	if err != nil {
		t.Fatalf("after operator migration: %v", err)
	}
	s, _ := db.DB()
	s.Close()
}
