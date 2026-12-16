// Package testpg gives tests a real PostgreSQL server without any external setup.
//
// It looks for the PostgreSQL server binaries (initdb, pg_ctl, postgres) on PATH and in the usual
// install locations, runs initdb in a temp directory and starts a throw-away server that listens
// ONLY on a unix socket (random port number => random socket name). Each test then gets its own
// freshly created database. When the binaries cannot be found the tests are skipped, never failed.
//
// Environment:
//
//	AI_PANEL_TEST_PG_BIN  directory holding initdb/pg_ctl (overrides discovery)
//	AI_PANEL_TEST_PG_DSN  use an existing server instead (a postgres:// or key=value DSN with
//	                      permission to CREATE DATABASE); nothing is started
//	AI_PANEL_TEST_PG=0    skip every PostgreSQL test
//	AI_PANEL_TEST_MYSQL_DSN  optional MySQL DSN (user:pass@tcp(host:3306)/db?parseTime=true&loc=Local);
//	                         EachDB runs a "mysql" subtest when set; otherwise that subtest is skipped
//
// Packages that run PostgreSQL tests should call testpg.Main from TestMain so the shared server
// is stopped once at the end. Without TestMain the server is stopped as soon as the last test
// that used it finishes (slower: it restarts for the next test).
package testpg

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type server struct {
	dir     string
	adminDS string // DSN of the maintenance database "postgres"
	hostDSN func(db string) string
	pgCtl   string
	managed bool
}

var (
	mu       sync.Mutex
	srv      *server
	startErr error
	users    int
	keep     bool // TestMain mode: stop only in Main
	dbSeq    atomic.Int64
)

// Main runs the package tests and then stops the shared server. Use:
//
//	func TestMain(m *testing.M) { os.Exit(testpg.Main(m)) }
func Main(m *testing.M) int {
	mu.Lock()
	keep = true
	mu.Unlock()
	code := m.Run()
	mu.Lock()
	stopLocked()
	mu.Unlock()
	return code
}

func findBin(name string) string {
	var dirs []string
	if d := os.Getenv("AI_PANEL_TEST_PG_BIN"); d != "" {
		dirs = append(dirs, d)
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	dirs = append(dirs,
		"/opt/homebrew/bin", "/usr/local/bin",
		"/opt/homebrew/opt/postgresql@17/bin", "/opt/homebrew/opt/postgresql@16/bin", "/opt/homebrew/opt/postgresql@15/bin",
		"/usr/local/opt/postgresql@17/bin", "/usr/local/opt/postgresql@16/bin",
	)
	if m, _ := filepath.Glob("/usr/lib/postgresql/*/bin"); len(m) > 0 {
		for i := len(m) - 1; i >= 0; i-- { // newest first
			dirs = append(dirs, m[i])
		}
	}
	for _, d := range dirs {
		p := filepath.Join(d, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func startLocked() (*server, error) {
	if srv != nil || startErr != nil {
		return srv, startErr
	}
	if os.Getenv("AI_PANEL_TEST_PG") == "0" {
		startErr = fmt.Errorf("AI_PANEL_TEST_PG=0")
		return nil, startErr
	}
	if dsn := os.Getenv("AI_PANEL_TEST_PG_DSN"); dsn != "" {
		srv = &server{adminDS: dsn, hostDSN: func(db string) string { return withDB(dsn, db) }}
		return srv, nil
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		startErr = fmt.Errorf("cannot run a PostgreSQL server as root/windows")
		return nil, startErr
	}
	initdb, pgCtl := findBin("initdb"), findBin("pg_ctl")
	if initdb == "" || pgCtl == "" {
		startErr = fmt.Errorf("PostgreSQL binaries (initdb, pg_ctl) not found; set AI_PANEL_TEST_PG_BIN")
		return nil, startErr
	}
	// Keep the path short: unix socket paths are limited to ~100 bytes on macOS.
	dir, err := os.MkdirTemp("", "aipg")
	if err != nil {
		startErr = err
		return nil, err
	}
	data := filepath.Join(dir, "d")
	if out, err := exec.Command(initdb, "-D", data, "-A", "trust", "-U", "postgres", "-E", "UTF8", "--no-locale").CombinedOutput(); err != nil {
		_ = os.RemoveAll(dir)
		startErr = fmt.Errorf("initdb: %v\n%s", err, out)
		return nil, startErr
	}
	port, err := freePort()
	if err != nil {
		_ = os.RemoveAll(dir)
		startErr = err
		return nil, err
	}
	opts := strings.Join([]string{
		"-c listen_addresses=''",
		"-c unix_socket_directories=" + dir,
		"-p " + strconv.Itoa(port),
		"-c fsync=off", "-c synchronous_commit=off", "-c full_page_writes=off",
		"-c max_connections=300",
		"-c log_min_messages=warning",
		"-c deadlock_timeout=200ms",
	}, " ")
	if out, err := exec.Command(pgCtl, "-D", data, "-o", opts, "-l", filepath.Join(dir, "log"), "-w", "-t", "60", "start").CombinedOutput(); err != nil {
		logb, _ := os.ReadFile(filepath.Join(dir, "log"))
		_ = os.RemoveAll(dir)
		startErr = fmt.Errorf("pg_ctl start: %v\n%s\n%s", err, out, logb)
		return nil, startErr
	}
	base := fmt.Sprintf("host=%s port=%d user=postgres sslmode=disable", dir, port)
	srv = &server{dir: dir, pgCtl: pgCtl, managed: true, adminDS: base + " dbname=postgres",
		hostDSN: func(db string) string { return base + " dbname=" + db }}
	return srv, nil
}

func withDB(dsn, db string) string {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		if i := strings.Index(dsn, "?"); i >= 0 {
			rest := dsn[:i]
			if j := strings.LastIndex(rest, "/"); j > len("postgres://") {
				return rest[:j+1] + db + dsn[i:]
			}
		}
		if j := strings.LastIndex(dsn, "/"); j > len("postgres://") {
			return dsn[:j+1] + db
		}
		return dsn + "/" + db
	}
	return dsn + " dbname=" + db
}

func stopLocked() {
	if srv == nil || !srv.managed {
		srv = nil
		return
	}
	_ = exec.Command(srv.pgCtl, "-D", filepath.Join(srv.dir, "d"), "-m", "immediate", "-w", "stop").Run()
	_ = os.RemoveAll(srv.dir)
	srv, startErr = nil, nil
}

// Available reports whether a PostgreSQL server can be provided (starting it if needed).
func Available(t testing.TB) bool {
	t.Helper()
	mu.Lock()
	defer mu.Unlock()
	_, err := startLocked()
	return err == nil
}

// NewDSN creates an empty database on the shared server and returns its DSN. The test is
// skipped when no server is available. The database is dropped when the test ends.
func NewDSN(t testing.TB) string {
	t.Helper()
	mu.Lock()
	s, err := startLocked()
	if err != nil {
		mu.Unlock()
		t.Skipf("PostgreSQL not available: %v", err)
	}
	users++
	mu.Unlock()
	name := fmt.Sprintf("t%d_%d", os.Getpid(), dbSeq.Add(1))
	gdb, err := gorm.Open(postgres.Open(s.adminDS), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("testpg: connect admin: %v", err)
	}
	if err := gdb.Exec(`CREATE DATABASE "` + name + `" TEMPLATE template0 ENCODING 'UTF8'`).Error; err != nil {
		t.Fatalf("testpg: create database: %v", err)
	}
	if sdb, e := gdb.DB(); e == nil {
		_ = sdb.Close()
	}
	t.Cleanup(func() {
		if g, err := gorm.Open(postgres.Open(s.adminDS), &gorm.Config{Logger: logger.Discard}); err == nil {
			_ = g.Exec(`DROP DATABASE IF EXISTS "` + name + `" WITH (FORCE)`).Error
			if sdb, e := g.DB(); e == nil {
				_ = sdb.Close()
			}
		}
		mu.Lock()
		users--
		if users == 0 && !keep {
			stopLocked()
		}
		mu.Unlock()
	})
	return s.hostDSN(name)
}

// OpenPG creates a fresh database and opens it (quiet logger). Connections close with the test.
func OpenPG(t testing.TB) (*gorm.DB, string) {
	t.Helper()
	dsn := NewDSN(t)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("testpg: open: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(40)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db, dsn
}

// SQLiteDSN returns a file-backed SQLite DSN inside the test's temp dir (the closest SQLite
// equivalent of "a database several instances can open"). WAL + busy timeout keep multi-
// connection tests deterministic.
func SQLiteDSN(t testing.TB) string {
	t.Helper()
	return "file:" + filepath.Join(t.TempDir(), "t.db") + "?cache=shared&_fk=1&_busy_timeout=10000&_journal_mode=WAL"
}

// OpenSQLite opens a fresh file-backed SQLite database (quiet logger).
func OpenSQLite(t testing.TB) (*gorm.DB, string) {
	t.Helper()
	dsn := SQLiteDSN(t)
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("testpg: open sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(8)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db, dsn
}

// EachDB runs fn as a subtest against a fresh, EMPTY database of every supported test dialect:
// "sqlite" always, "postgres" when a server is available (skipped otherwise), and "mysql" when
// AI_PANEL_TEST_MYSQL_DSN is set (skipped otherwise). dsn lets the test open additional
// connections ("instances") to the same database; driver is the dialect name.
func EachDB(t *testing.T, fn func(t *testing.T, db *gorm.DB, driver, dsn string)) {
	t.Helper()
	t.Run("sqlite", func(t *testing.T) {
		db, dsn := OpenSQLite(t)
		fn(t, db, "sqlite", dsn)
	})
	t.Run("postgres", func(t *testing.T) {
		db, dsn := OpenPG(t)
		fn(t, db, "postgres", dsn)
	})
	t.Run("mysql", func(t *testing.T) {
		db, dsn := OpenMySQL(t)
		fn(t, db, "mysql", dsn)
	})
}

// OpenMySQL opens a connection using AI_PANEL_TEST_MYSQL_DSN, or skips the test when unset/unreachable.
// Each call creates a unique empty database (like OpenPG) so concurrent/serial EachDB subtests do not share rows.
func OpenMySQL(t *testing.T) (*gorm.DB, string) {
	t.Helper()
	base := strings.TrimSpace(os.Getenv("AI_PANEL_TEST_MYSQL_DSN"))
	if base == "" {
		t.Skip("AI_PANEL_TEST_MYSQL_DSN not set")
	}
	admin, err := gorm.Open(mysql.Open(base), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Skipf("mysql unavailable: %v", err)
	}
	adminSQL, _ := admin.DB()
	if err := adminSQL.Ping(); err != nil {
		_ = adminSQL.Close()
		t.Skipf("mysql ping failed: %v", err)
	}
	name := fmt.Sprintf("aipanel_t_%d", atomic.AddInt64(&mysqlDBSeq, 1))
	if err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci").Error; err != nil {
		_ = adminSQL.Close()
		t.Fatalf("mysql create db: %v", err)
	}
	t.Cleanup(func() {
		_ = admin.Exec("DROP DATABASE IF EXISTS `" + name + "`").Error
		_ = adminSQL.Close()
	})
	dsn := mysqlReplaceDB(base, name)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("mysql open %s: %v", name, err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(8)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db, dsn
}

var mysqlDBSeq int64

// mysqlReplaceDB swaps the database name in a go-sql-driver DSN (user:pass@tcp(host:port)/db?params).
func mysqlReplaceDB(dsn, dbName string) string {
	// strip scheme if present
	dsn = strings.TrimPrefix(dsn, "mysql://")
	slash := strings.Index(dsn, ")/")
	if slash >= 0 {
		rest := dsn[slash+2:]
		q := strings.Index(rest, "?")
		if q >= 0 {
			return dsn[:slash+2] + dbName + rest[q:]
		}
		return dsn[:slash+2] + dbName
	}
	// key=value form fallback: append /dbName if no slash
	if i := strings.LastIndex(dsn, "/"); i >= 0 {
		q := strings.Index(dsn[i:], "?")
		if q >= 0 {
			return dsn[:i+1] + dbName + dsn[i+q:]
		}
		return dsn[:i+1] + dbName
	}
	return dsn + "/" + dbName
}

// Open opens another connection pool to an existing test database (a second "instance").
func Open(t testing.TB, driver, dsn string) *gorm.DB {
	t.Helper()
	var (
		db  *gorm.DB
		err error
	)
	switch driver {
	case "postgres":
		db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Discard})
	case "mysql":
		db, err = gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Discard})
	default:
		db, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Discard})
	}
	if err != nil {
		t.Fatalf("testpg: open %s: %v", driver, err)
	}
	sqlDB, _ := db.DB()
	if driver == "postgres" || driver == "mysql" {
		sqlDB.SetMaxOpenConns(20)
	} else {
		sqlDB.SetMaxOpenConns(4)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}
