package migratecli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
)

func TestMain(m *testing.M) { os.Exit(testpg.Main(m)) }

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestStatusAndUpOnSQLite(t *testing.T) {
	_, dsn := testpg.OpenSQLite(t)
	t.Setenv("DATABASE_DRIVER", "sqlite")
	t.Setenv("DATABASE_DSN", dsn)

	code, out, _ := run(t, "status")
	if code != 3 || !strings.Contains(out, "EMPTY database") || !strings.Contains(out, "pending  v1") {
		t.Fatalf("status on empty db: code=%d\n%s", code, out)
	}
	if code, out, errs := run(t, "up"); code != 0 || !strings.Contains(out, "applied [1 2 3 4 5 6 7 8 9 10]") {
		t.Fatalf("up: code=%d out=%s err=%s", code, out, errs)
	}
	code, out, _ = run(t, "status")
	if code != 0 || !strings.Contains(out, "up to date") || !strings.Contains(out, "applied  v1") || !strings.Contains(out, "drift:     none") {
		t.Fatalf("status after up: code=%d\n%s", code, out)
	}
	if code, out, _ := run(t, "up"); code != 0 || !strings.Contains(out, "already up to date") {
		t.Fatalf("second up: %d %s", code, out)
	}
}

func TestUsageAndUnknown(t *testing.T) {
	if code, _, errs := run(t); code != 2 || !strings.Contains(errs, "usage:") {
		t.Fatalf("no args: %d %s", code, errs)
	}
	if code, _, errs := run(t, "nope"); code != 2 || !strings.Contains(errs, "unknown command") {
		t.Fatalf("unknown: %d %s", code, errs)
	}
	if code, _, _ := run(t, "sqlite-to-postgres"); code != 2 {
		t.Fatal("missing flags must be a usage error")
	}
}

func TestSQLiteToPostgresCommand(t *testing.T) {
	t.Setenv("AI_PANEL_ADMIN_PASSWORD", "initial-pass-1")
	srcDB, srcDSN := testpg.OpenSQLite(t)
	ctx := context.Background()
	if _, err := data.MigrateUp(ctx, srcDB, data.MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
		t.Fatal(err)
	}
	if err := data.SeedIfEmpty(srcDB); err != nil {
		t.Fatal(err)
	}
	var users int64
	srcDB.Model(&data.User{}).Count(&users)
	// --from takes a file: DSN here (a bare path is covered below)
	dstDSN := testpg.NewDSN(t)

	code, out, errs := run(t, "sqlite-to-postgres", "--from", srcDSN, "--to", dstDSN, "--dry-run")
	if code != 0 || !strings.Contains(out, "DRY RUN") || !strings.Contains(out, "dry run complete") {
		t.Fatalf("dry run: code=%d out=%s err=%s", code, out, errs)
	}
	pgProbe := testpg.Open(t, "postgres", dstDSN)
	if pgProbe.Migrator().HasTable(&data.User{}) {
		t.Fatal("dry run created tables")
	}

	code, out, errs = run(t, "sqlite-to-postgres", "--from", srcDSN, "--to", dstDSN)
	if code != 0 || !strings.Contains(out, "verified") || strings.Contains(out, "password") {
		t.Fatalf("copy: code=%d out=%s err=%s", code, out, errs)
	}
	var n int64
	pgProbe.Model(&data.User{}).Count(&n)
	if n != users || n == 0 {
		t.Fatalf("users copied %d, source %d", n, users)
	}
	var pu data.User
	pgProbe.Where("username = ?", "admin").First(&pu)
	var su data.User
	srcDB.Where("username = ?", "admin").First(&su)
	if pu.PasswordHash != su.PasswordHash || pu.ID != su.ID {
		t.Fatal("password hash / id must be copied verbatim")
	}
	// a second run into the populated destination is refused, loudly
	code, _, errs = run(t, "sqlite-to-postgres", "--from", srcDSN, "--to", dstDSN)
	if code == 0 || !strings.Contains(errs, "already has") {
		t.Fatalf("second copy: code=%d err=%s", code, errs)
	}
	// missing source file
	if code, _, errs := run(t, "sqlite-to-postgres", "--from", "/nonexistent/x.db", "--to", dstDSN); code == 0 || !strings.Contains(errs, "source SQLite file") {
		t.Fatalf("missing source: %d %s", code, errs)
	}
}
