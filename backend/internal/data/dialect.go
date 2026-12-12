package data

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	mysqldrv "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	sqlite3 "github.com/mattn/go-sqlite3"
	"gorm.io/gorm"
)

// Driver names as reported by gorm Dialector.Name().
const (
	DriverSQLite   = "sqlite"
	DriverPostgres = "postgres"
	DriverMySQL    = "mysql"
)

// DriverName returns the active dialect: "sqlite", "postgres" or "mysql" ("" for a nil db).
func DriverName(db *gorm.DB) string {
	if db == nil || db.Dialector == nil {
		return ""
	}
	return db.Dialector.Name()
}

// IsRetryableTxError reports whether a failed transaction is worth re-running as a whole:
//
//   - PostgreSQL: serialization_failure (40001) and deadlock_detected (40P01)
//   - MySQL:      ER_LOCK_DEADLOCK (1213) and ER_LOCK_WAIT_TIMEOUT (1205)
//   - SQLite:     SQLITE_BUSY / SQLITE_LOCKED ("database is locked")
//
// Typed driver errors are decided by their code only; other errors fall back to the legacy text
// match so wrapped/stringified errors keep working.
func IsRetryableTxError(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40001" || pgErr.Code == "40P01"
	}
	var myErr *mysqldrv.MySQLError
	if errors.As(err, &myErr) {
		return myErr.Number == 1213 || myErr.Number == 1205
	}
	var sqErr sqlite3.Error
	if errors.As(err, &sqErr) {
		return sqErr.Code == sqlite3.ErrBusy || sqErr.Code == sqlite3.ErrLocked
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "locked") || strings.Contains(s, "busy") || strings.Contains(s, "deadlock") ||
		strings.Contains(s, "could not serialize")
}

var sqliteWriteMu sync.Mutex

// maxTxAttempts bounds RetryTx.
const maxTxAttempts = 8

// RetryTx runs fn in a transaction and re-runs the WHOLE transaction when it fails with a
// retryable error (see IsRetryableTxError). fn must therefore be safe to run more than once
// (it must reset any state it captured from a previous attempt).
//
// On SQLite the transaction additionally runs under a process-wide write mutex: SQLite allows a
// single writer anyway, and with shared-cache mode competing writers fail with "table is locked"
// (SQLITE_LOCKED), which busy_timeout does not wait for. RetryTx must not be nested.
func RetryTx(db *gorm.DB, fn func(tx *gorm.DB) error, opts ...*sql.TxOptions) error {
	if DriverName(db) == DriverSQLite {
		sqliteWriteMu.Lock()
		defer sqliteWriteMu.Unlock()
	}
	var err error
	for i := 0; i < maxTxAttempts; i++ {
		if err = db.Transaction(fn, opts...); !IsRetryableTxError(err) {
			return err
		}
		time.Sleep(time.Duration(5*(i+1)+rand.Intn(5*(i+1))) * time.Millisecond)
	}
	return err
}

// EscapeLike escapes %, _ and the escape char itself for use with `LIKE ? ESCAPE '!'`.
func EscapeLike(s string) string {
	r := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	return r.Replace(s)
}

// WhereContains adds a case-insensitive "contains" filter over cols (OR-ed together).
//
// SQLite's LIKE is case-insensitive for ASCII while PostgreSQL's is case-sensitive, so a bare
// `col LIKE ?` returned different results per database. LOWER(col) LIKE lower(term) behaves the
// same on both (non-ASCII case folding still follows the database: ASCII-only on SQLite).
func WhereContains(q *gorm.DB, term string, cols ...string) *gorm.DB {
	if term == "" || len(cols) == 0 {
		return q
	}
	pat := "%" + EscapeLike(strings.ToLower(term)) + "%"
	conds := make([]string, len(cols))
	args := make([]interface{}, len(cols))
	for i, c := range cols {
		conds[i] = "LOWER(" + c + ") LIKE ? ESCAPE '!'"
		args[i] = pat
	}
	return q.Where("("+strings.Join(conds, " OR ")+")", args...)
}

// ClipString makes s safe to store in a sized text column on every database: NUL bytes are
// dropped (PostgreSQL rejects them), invalid UTF-8 is replaced (PostgreSQL rejects it, SQLite
// silently stores it) and the result is cut to at most maxRunes characters on a rune boundary
// (a byte-slice cut can split a multi-byte character). maxRunes <= 0 disables the length cut.
func ClipString(s string, maxRunes int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	if maxRunes <= 0 || len(s) <= maxRunes { // len(s) >= rune count
		return s
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	r := []rune(s)
	return string(r[:maxRunes])
}

// ResetSequences re-points every table's id sequence at MAX(id)+1 on PostgreSQL. Inserts that
// carry explicit ids (seed rows, data copied from SQLite, demo data) do not advance a serial
// sequence, so the next insert without an id would collide. No-op on other databases.
func ResetSequences(db *gorm.DB) error {
	if DriverName(db) != DriverPostgres {
		return nil
	}
	for _, m := range AllModels() {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(m); err != nil {
			return err
		}
		table := stmt.Schema.Table
		if stmt.Schema.PrioritizedPrimaryField == nil || stmt.Schema.PrioritizedPrimaryField.DBName != "id" {
			continue
		}
		q := fmt.Sprintf(`SELECT setval(pg_get_serial_sequence('"%[1]s"', 'id'), COALESCE((SELECT MAX(id) FROM "%[1]s"), 0) + 1, false)
WHERE pg_get_serial_sequence('"%[1]s"', 'id') IS NOT NULL`, table)
		if err := db.Exec(q).Error; err != nil {
			return fmt.Errorf("reset sequence of %s: %w", table, err)
		}
	}
	return nil
}

// ctxOrBackground avoids nil contexts in helpers.
func ctxOrBackground(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}
