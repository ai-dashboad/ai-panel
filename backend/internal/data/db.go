package data

import (
	"context"
	"fmt"
	stdlog "log"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Environment variables for the connection pool (network databases and SQLite alike).
const (
	EnvDBMaxOpen         = "AI_PANEL_DB_MAX_OPEN"          // max open connections
	EnvDBMaxIdle         = "AI_PANEL_DB_MAX_IDLE"          // max idle connections kept
	EnvDBConnMaxLifetime = "AI_PANEL_DB_CONN_MAX_LIFETIME" // "30m" / "1h" / bare seconds; 0 = unlimited
)

// DBConfig selects and tunes the database connection.
type DBConfig struct {
	Driver          string // sqlite | postgres | mysql
	DSN             string
	MaxOpen         int
	MaxIdle         int
	ConnMaxLifetime time.Duration
}

// NormalizeDriver maps driver aliases to sqlite | postgres | mysql ("" if unknown).
func NormalizeDriver(d string) string {
	switch strings.ToLower(strings.TrimSpace(d)) {
	case "sqlite", "sqlite3":
		return DriverSQLite
	case "postgres", "postgresql", "pg", "pgx":
		return DriverPostgres
	case "mysql", "mariadb":
		return DriverMySQL
	}
	return ""
}

func isPostgresURL(dsn string) bool {
	l := strings.ToLower(strings.TrimSpace(dsn))
	return strings.HasPrefix(l, "postgres://") || strings.HasPrefix(l, "postgresql://")
}

// ConfigFromEnv reads DATABASE_DRIVER / DATABASE_DSN and the AI_PANEL_DB_* pool settings.
//
// With no driver: no DSN -> local SQLite file; a postgres:// DSN -> PostgreSQL; any other DSN ->
// MySQL (the historical behaviour, kept for existing deployments).
func ConfigFromEnv() (DBConfig, error) {
	cfg := DBConfig{Driver: os.Getenv("DATABASE_DRIVER"), DSN: os.Getenv("DATABASE_DSN")}
	if cfg.Driver == "" {
		switch {
		case cfg.DSN == "":
			cfg.Driver = DriverSQLite
		case isPostgresURL(cfg.DSN):
			cfg.Driver = DriverPostgres
		default:
			cfg.Driver = DriverMySQL
		}
	}
	d := NormalizeDriver(cfg.Driver)
	if d == "" {
		return cfg, fmt.Errorf("unsupported DATABASE_DRIVER %q (use sqlite, postgres or mysql)", cfg.Driver)
	}
	cfg.Driver = d
	if cfg.DSN == "" {
		if d != DriverSQLite {
			return cfg, fmt.Errorf("DATABASE_DSN is required for DATABASE_DRIVER=%s", d)
		}
		cfg.DSN = "file:ai_panel.db?cache=shared&_fk=1"
	}
	cfg.MaxOpen, cfg.MaxIdle, cfg.ConnMaxLifetime = poolDefaults(d)
	var err error
	if cfg.MaxOpen, err = envInt(EnvDBMaxOpen, cfg.MaxOpen); err != nil {
		return cfg, err
	}
	if cfg.MaxIdle, err = envInt(EnvDBMaxIdle, cfg.MaxIdle); err != nil {
		return cfg, err
	}
	if cfg.ConnMaxLifetime, err = envDur(EnvDBConnMaxLifetime, cfg.ConnMaxLifetime); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// poolDefaults: SQLite and MySQL keep the historical 50 open connections. PostgreSQL defaults to
// 25 per instance because max_connections is commonly 100 and several nodes share it.
func poolDefaults(driver string) (maxOpen, maxIdle int, life time.Duration) {
	if driver == DriverPostgres {
		return 25, 10, time.Hour
	}
	return 50, 10, time.Hour
}

func envInt(name string, def int) (int, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def, fmt.Errorf("%s=%q: want a non-negative integer", name, v)
	}
	return n, nil
}

func envDur(name string, def time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	if d, err := time.ParseDuration(v); err == nil && d >= 0 {
		return d, nil
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return time.Duration(n) * time.Second, nil
	}
	return def, fmt.Errorf("%s=%q: want a duration like 30m or seconds", name, v)
}

// Connect opens the configured database WITHOUT touching the schema.
func Connect() (*gorm.DB, error) {
	cfg, err := ConfigFromEnv()
	if err != nil {
		return nil, err
	}
	return ConnectWith(cfg)
}

// ConnectWith opens a database for an explicit configuration (no schema changes).
func ConnectWith(cfg DBConfig) (*gorm.DB, error) {
	// "record not found" is an expected answer for the First()-then-create seeding pattern; do not log it.
	gcfg := &gorm.Config{Logger: logger.New(stdlog.New(os.Stdout, "\r\n", stdlog.LstdFlags), logger.Config{
		SlowThreshold: 200 * time.Millisecond, LogLevel: logger.Warn, IgnoreRecordNotFoundError: true, Colorful: false,
	})}
	var (
		db  *gorm.DB
		err error
	)
	switch cfg.Driver {
	case DriverPostgres:
		db, err = gorm.Open(postgres.Open(cfg.DSN), gcfg)
	case DriverMySQL:
		db, err = gorm.Open(mysql.Open(cfg.DSN), gcfg)
	case DriverSQLite:
		db, err = gorm.Open(sqlite.Open(cfg.DSN), gcfg)
	default:
		return nil, fmt.Errorf("unsupported database driver %q", cfg.Driver)
	}
	if err != nil {
		return nil, fmt.Errorf("open %s database (%s): %w", cfg.Driver, RedactDSN(cfg.DSN), err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if cfg.Driver != DriverSQLite && cfg.MaxOpen > 0 && cfg.MaxOpen < 2 {
		// The startup lock holds one dedicated connection while migrations use another.
		cfg.MaxOpen = 2
	}
	if cfg.MaxOpen > 0 {
		sqlDB.SetMaxOpenConns(cfg.MaxOpen)
	}
	if cfg.MaxIdle >= 0 {
		idle := cfg.MaxIdle
		if cfg.MaxOpen > 0 && idle > cfg.MaxOpen {
			idle = cfg.MaxOpen
		}
		sqlDB.SetMaxIdleConns(idle)
	}
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	return db, nil
}

// Open connects and makes sure the schema is ready: pending migrations are applied under the
// cluster-wide lock (default) or, with AI_PANEL_AUTO_MIGRATE=0, only verified. Any failure is
// returned (callers exit); the process never starts on a half-migrated schema.
func Open() (*gorm.DB, error) {
	db, err := Connect()
	if err != nil {
		return nil, err
	}
	if err := EnsureSchema(context.Background(), db); err != nil {
		slog.Error("db_schema", "event", "db_schema_failed", "err", err.Error())
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
		return nil, fmt.Errorf("database schema: %w", err)
	}
	return db, nil
}

// RedactDSN hides passwords in a DSN for logs (URL and key=value forms, MySQL user:pass@).
func RedactDSN(dsn string) string {
	if isPostgresURL(dsn) {
		if u, err := url.Parse(dsn); err == nil {
			if _, has := u.User.Password(); has {
				u.User = url.UserPassword(u.User.Username(), "xxxxx")
			}
			q := u.Query()
			if q.Has("password") {
				q.Set("password", "xxxxx")
				u.RawQuery = q.Encode()
			}
			return u.String()
		}
	}
	fields := strings.Fields(dsn)
	if len(fields) > 1 {
		for i, f := range fields {
			if strings.HasPrefix(strings.ToLower(f), "password=") {
				fields[i] = "password=xxxxx"
			}
		}
		return strings.Join(fields, " ")
	}
	if at := strings.LastIndex(dsn, "@"); at > 0 {
		if colon := strings.Index(dsn, ":"); colon > 0 && colon < at && !strings.Contains(dsn[:colon], "/") {
			return dsn[:colon+1] + "xxxxx" + dsn[at:]
		}
	}
	return dsn
}
