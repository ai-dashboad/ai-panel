package data

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

// EnvLockTimeout bounds how long an instance waits for the cluster-wide startup lock
// (migrations / seeding run by another instance). Go duration ("90s") or bare seconds.
const EnvLockTimeout = "AI_PANEL_MIGRATE_LOCK_TIMEOUT"

// DefaultLockTimeout is generous: a migration on a large table can legitimately take minutes.
const DefaultLockTimeout = 5 * time.Minute

// LockTimeoutFromEnv parses AI_PANEL_MIGRATE_LOCK_TIMEOUT.
func LockTimeoutFromEnv() time.Duration {
	v := strings.TrimSpace(os.Getenv(EnvLockTimeout))
	if v == "" {
		return DefaultLockTimeout
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return DefaultLockTimeout
}

// ErrLockTimeout is returned when another instance holds the lock for longer than the timeout.
var ErrLockTimeout = errors.New("timed out waiting for the database startup lock held by another instance")

// WithLock runs fn while holding a database-wide named lock, so only one instance at a time
// executes it (the others block until it is released, then run fn themselves and are expected to
// find the work already done: fn must be idempotent and re-check its own preconditions).
//
//   - PostgreSQL: pg_advisory_lock (session level, taken on a dedicated connection)
//   - MySQL:      GET_LOCK / RELEASE_LOCK
//   - SQLite:     in-process mutex (SQLite is a single-process, single-node database)
//
// The lock is tied to its connection, so a crashed instance releases it automatically.
// timeout <= 0 means LockTimeoutFromEnv().
func WithLock(ctx context.Context, db *gorm.DB, name string, timeout time.Duration, fn func() error) error {
	ctx = ctxOrBackground(ctx)
	if timeout <= 0 {
		timeout = LockTimeoutFromEnv()
	}
	switch DriverName(db) {
	case DriverPostgres:
		return withPGLock(ctx, db, name, timeout, fn)
	case DriverMySQL:
		return withMySQLLock(ctx, db, name, timeout, fn)
	default:
		return withProcessLock(ctx, name, timeout, fn)
	}
}

// ---- SQLite / fallback: in-process ----

var processLocks sync.Map // name -> chan struct{} (capacity 1)

func withProcessLock(ctx context.Context, name string, timeout time.Duration, fn func() error) error {
	v, _ := processLocks.LoadOrStore(name, make(chan struct{}, 1))
	ch := v.(chan struct{})
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case ch <- struct{}{}:
	case <-t.C:
		return fmt.Errorf("%w (%s)", ErrLockTimeout, name)
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-ch }()
	return fn()
}

// ---- PostgreSQL ----

func lockKey(name string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte("ai-panel/" + name))
	return int64(h.Sum64())
}

func withPGLock(ctx context.Context, db *gorm.DB, name string, timeout time.Duration, fn func() error) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("lock %q: dedicated connection: %w", name, err)
	}
	key := lockKey(name)
	deadline := time.Now().Add(timeout)
	warned := false
	for {
		var got bool
		if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&got); err != nil {
			_ = conn.Close()
			return fmt.Errorf("lock %q: pg_try_advisory_lock: %w", name, err)
		}
		if got {
			break
		}
		if !warned {
			slog.Info("db_lock_wait", "event", "db_lock_wait", "lock", name, "msg", "another instance holds the startup lock; waiting")
			warned = true
		}
		if time.Now().After(deadline) {
			_ = conn.Close()
			return fmt.Errorf("%w (%s)", ErrLockTimeout, name)
		}
		select {
		case <-ctx.Done():
			_ = conn.Close()
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	defer func() {
		var ok bool
		uctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := conn.QueryRowContext(uctx, "SELECT pg_advisory_unlock($1)", key).Scan(&ok); err != nil || !ok {
			slog.Error("db_lock_release", "event", "db_lock_release", "lock", name, "err", err, "released", ok)
			// Never hand a connection that may still own the session lock back to the pool.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		_ = conn.Close()
	}()
	return fn()
}

// ---- MySQL ----

func mysqlLockName(name string) string { return "ai-panel/" + name }

func withMySQLLock(ctx context.Context, db *gorm.DB, name string, timeout time.Duration, fn func() error) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("lock %q: dedicated connection: %w", name, err)
	}
	secs := int(timeout / time.Second)
	if secs < 1 {
		secs = 1
	}
	var got sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, ?)", mysqlLockName(name), secs).Scan(&got); err != nil {
		_ = conn.Close()
		return fmt.Errorf("lock %q: GET_LOCK: %w", name, err)
	}
	if !got.Valid || got.Int64 != 1 {
		_ = conn.Close()
		return fmt.Errorf("%w (%s)", ErrLockTimeout, name)
	}
	defer func() {
		var ok sql.NullInt64
		uctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := conn.QueryRowContext(uctx, "SELECT RELEASE_LOCK(?)", mysqlLockName(name)).Scan(&ok); err != nil || !ok.Valid || ok.Int64 != 1 {
			slog.Error("db_lock_release", "event", "db_lock_release", "lock", name, "err", err)
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		_ = conn.Close()
	}()
	return fn()
}
