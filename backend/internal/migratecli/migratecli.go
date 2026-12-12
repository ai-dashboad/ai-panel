// Package migratecli implements the database administration commands shared by the standalone
// `migrate` binary and the `gateway migrate` subcommand:
//
//	migrate status                   current / latest version, pending migrations, drift check
//	migrate up                       apply pending migrations (cluster-wide lock; adopts legacy DBs)
//	migrate sqlite-to-postgres ...   copy a SQLite database into an (empty, migrated) PostgreSQL one
//
// The database comes from DATABASE_DRIVER / DATABASE_DSN, like the server.
package migratecli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"gorm.io/gorm"
)

const usage = `usage: migrate <command> [flags]

commands:
  status                 show schema version, pending migrations and drift (read-only)
  up                     apply pending migrations (safe with several instances; adopts a
                         pre-migrator database without touching its data)
  sqlite-to-postgres     copy a SQLite database into PostgreSQL
                           --from FILE|DSN   SQLite database (opened read-only)
                           --to DSN          PostgreSQL DSN (postgres://... or key=value)
                           --dry-run         count rows only, write nothing
                           --replace         clear destination tables first (default: refuse if not empty)
                           --batch N         rows per batch (default 500)
                           --skip-verify     skip row count + content hash verification

environment: DATABASE_DRIVER, DATABASE_DSN, AI_PANEL_MIGRATE_LOCK_TIMEOUT, AI_PANEL_DB_*
`

// Run executes a command and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "status":
		return cmdStatus(stdout, stderr)
	case "up":
		return cmdUp(args[1:], stdout, stderr)
	case "sqlite-to-postgres":
		return cmdSQLiteToPostgres(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
	return 2
}

func closeDB(db *gorm.DB) {
	if db == nil {
		return
	}
	if s, err := db.DB(); err == nil {
		_ = s.Close()
	}
}

func describe(cfg data.DBConfig) string {
	return cfg.Driver + " " + data.RedactDSN(cfg.DSN)
}

func cmdStatus(stdout, stderr io.Writer) int {
	cfg, err := data.ConfigFromEnv()
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	db, err := data.ConnectWith(cfg)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	defer closeDB(db)
	st, err := data.GetMigrationState(db)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(stdout, "database:  %s\n", describe(cfg))
	fmt.Fprintf(stdout, "current:   v%d\nlatest:    v%d\n", st.Current, st.Latest)
	switch {
	case st.LegacySchema:
		fmt.Fprintln(stdout, "state:     LEGACY database (tables exist, no t_schema_migration); `migrate up` will adopt it and keep all data")
	case !st.HasMigrationTable:
		fmt.Fprintln(stdout, "state:     EMPTY database; `migrate up` will create the schema")
	case len(st.Pending) == 0:
		fmt.Fprintln(stdout, "state:     up to date")
	default:
		fmt.Fprintln(stdout, "state:     migrations pending")
	}
	for _, a := range st.Applied {
		fmt.Fprintf(stdout, "  applied  v%d  %-40s %s  by %s\n", a.Version, a.Name, a.AppliedAt.UTC().Format(time.RFC3339), a.AppliedBy)
	}
	for _, p := range st.Pending {
		fmt.Fprintf(stdout, "  pending  v%d  %s\n", p.Version, p.Name)
	}
	if len(st.Newer) > 0 {
		fmt.Fprintf(stdout, "  note: database has versions %v that this binary does not know\n", st.Newer)
	}
	if st.HasMigrationTable || st.LegacySchema {
		if err := data.VerifySchema(db); err != nil {
			fmt.Fprintln(stdout, "drift:    ", err)
		} else {
			fmt.Fprintln(stdout, "drift:     none (all model tables/columns present)")
		}
	}
	if len(st.Pending) > 0 {
		return 3 // scripts can test "needs migration" without parsing
	}
	return 0
}

func cmdUp(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	fs.SetOutput(stderr)
	timeout := fs.Duration("lock-timeout", 0, "how long to wait for another instance's migration (default AI_PANEL_MIGRATE_LOCK_TIMEOUT or 5m)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := data.ConfigFromEnv()
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	db, err := data.ConnectWith(cfg)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	defer closeDB(db)
	fmt.Fprintf(stdout, "database: %s\n", describe(cfg))
	res, err := data.MigrateUp(context.Background(), db, data.MigrateOptions{
		LockTimeout: *timeout,
		Logf:        func(f string, a ...any) { fmt.Fprintf(stdout, f+"\n", a...) },
	})
	if err != nil {
		fmt.Fprintln(stderr, "MIGRATION FAILED:", err)
		return 1
	}
	if err := data.VerifySchema(db); err != nil {
		fmt.Fprintln(stderr, "MIGRATION INCOMPLETE:", err)
		return 1
	}
	switch {
	case res.Adopted:
		fmt.Fprintf(stdout, "adopted legacy database; applied %v\n", res.Applied)
	case len(res.Applied) == 0:
		fmt.Fprintln(stdout, "already up to date")
	default:
		fmt.Fprintf(stdout, "applied %v\n", res.Applied)
	}
	return 0
}

func sqliteSourceDSN(from string) (string, error) {
	if strings.HasPrefix(from, "file:") {
		return from, nil
	}
	if _, err := os.Stat(from); err != nil {
		return "", fmt.Errorf("source SQLite file: %w", err)
	}
	return "file:" + from + "?mode=ro&_fk=0&_busy_timeout=10000", nil
}

func cmdSQLiteToPostgres(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sqlite-to-postgres", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "SQLite database file or file: DSN")
	to := fs.String("to", "", "PostgreSQL DSN")
	dry := fs.Bool("dry-run", false, "count rows only; write nothing")
	replace := fs.Bool("replace", false, "clear destination tables before copying")
	batch := fs.Int("batch", 500, "rows per batch")
	skip := fs.Bool("skip-verify", false, "skip row count + content hash verification")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *from == "" || *to == "" {
		fmt.Fprintln(stderr, "error: --from and --to are required")
		return 2
	}
	srcDSN, err := sqliteSourceDSN(*from)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	src, err := data.ConnectWith(data.DBConfig{Driver: data.DriverSQLite, DSN: srcDSN, MaxOpen: 4, MaxIdle: 2})
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	defer closeDB(src)
	dst, err := data.ConnectWith(data.DBConfig{Driver: data.DriverPostgres, DSN: *to, MaxOpen: 8, MaxIdle: 4, ConnMaxLifetime: time.Hour})
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	defer closeDB(dst)

	ctx := context.Background()
	fmt.Fprintf(stdout, "source:      sqlite %s\ndestination: postgres %s\n", *from, data.RedactDSN(*to))
	if *dry {
		fmt.Fprintln(stdout, "DRY RUN: nothing will be written")
	} else {
		fmt.Fprintln(stdout, "migrating destination schema ...")
		if _, err := data.MigrateUp(ctx, dst, data.MigrateOptions{Logf: func(f string, a ...any) { fmt.Fprintf(stdout, "  "+f+"\n", a...) }}); err != nil {
			fmt.Fprintln(stderr, "destination migration failed:", err)
			return 1
		}
	}
	results, err := data.CopyDatabase(ctx, src, dst, data.CopyOptions{
		BatchSize: *batch, DryRun: *dry, Replace: *replace, SkipVerify: *skip,
		Logf: func(f string, a ...any) { fmt.Fprintf(stdout, f+"\n", a...) },
	})
	if err != nil {
		fmt.Fprintln(stderr, "COPY FAILED (destination rolled back):", err)
		return 1
	}
	var total, copied int64
	for _, r := range results {
		total += r.SourceRows
		copied += r.Copied
	}
	switch {
	case *dry:
		fmt.Fprintf(stdout, "dry run complete: %d rows in %d tables would be copied\n", total, len(results))
	case *skip:
		fmt.Fprintf(stdout, "copied %d/%d rows in %d tables (verification skipped)\n", copied, total, len(results))
	default:
		fmt.Fprintf(stdout, "copied %d/%d rows in %d tables; row counts and content hashes verified; sequences reset\n", copied, total, len(results))
	}
	return 0
}
