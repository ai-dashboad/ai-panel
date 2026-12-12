package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// CopyOptions controls CopyDatabase.
type CopyOptions struct {
	BatchSize  int  // rows per read/INSERT (default 500)
	DryRun     bool // count only; write nothing
	Replace    bool // delete existing rows in the destination first (default: refuse non-empty tables)
	SkipVerify bool // skip the row-count + content-hash verification
	Logf       func(format string, args ...any)
}

// TableCopy is the per-table outcome.
type TableCopy struct {
	Table      string
	SourceRows int64
	DestRows   int64 // rows present in the destination after the copy (dry run: before)
	Copied     int64
	SourceHash string // content fingerprint (empty with SkipVerify / DryRun)
	DestHash   string
	Verified   bool
}

func (o CopyOptions) logf(format string, args ...any) {
	if o.Logf != nil {
		o.Logf(format, args...)
	}
}

// CopyDatabase copies every application table from src to dst, preserving primary keys and every
// column value as stored (encrypted credentials stay byte-identical: they are plain strings here).
//
// The destination schema must already be migrated (run MigrateUp first). The whole copy runs in
// ONE destination transaction together with sequence repair and verification, so any failure
// (including a verification mismatch) rolls the destination back to its previous state.
//
// Rows are inserted with explicit INSERT statements built from the model schema rather than
// gorm Create: gorm replaces zero values of columns with a `default:` tag by that default
// (false -> true, 0 -> 100), which would silently alter copied data.
func CopyDatabase(ctx context.Context, src, dst *gorm.DB, opt CopyOptions) ([]TableCopy, error) {
	ctx = ctxOrBackground(ctx)
	if opt.BatchSize <= 0 {
		opt.BatchSize = 500
	}
	if err := VerifySchema(src); err != nil {
		return nil, fmt.Errorf("source database is not at the current schema (run `migrate up` against it first, after a backup): %w", err)
	}
	if !opt.DryRun {
		if err := CheckSchema(dst); err != nil {
			return nil, fmt.Errorf("destination database is not migrated (run `migrate up` against it first): %w", err)
		}
	}

	var results []TableCopy
	run := func(tx *gorm.DB) error {
		results = results[:0]
		for _, m := range AllModels() {
			tc, err := copyTable(ctx, src, tx, dst, m, opt)
			if err != nil {
				return err
			}
			results = append(results, tc)
		}
		if opt.DryRun {
			return nil
		}
		if err := ResetSequences(tx); err != nil {
			return err
		}
		if !opt.SkipVerify {
			for _, r := range results {
				if !r.Verified {
					return fmt.Errorf("verification failed for %s: source rows=%d hash=%s, destination rows=%d hash=%s",
						r.Table, r.SourceRows, short(r.SourceHash), r.DestRows, short(r.DestHash))
				}
			}
		}
		return nil
	}
	var err error
	if opt.DryRun {
		err = run(dst.WithContext(ctx))
	} else {
		err = dst.WithContext(ctx).Transaction(run)
	}
	if err != nil {
		return results, err
	}
	return results, nil
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

func parseModel(db *gorm.DB, model interface{}) (*schema.Schema, error) {
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(model); err != nil {
		return nil, err
	}
	return stmt.Schema, nil
}

func copyTable(ctx context.Context, src, dstTx, dstRoot *gorm.DB, model interface{}, opt CopyOptions) (TableCopy, error) {
	sch, err := parseModel(src, model)
	if err != nil {
		return TableCopy{}, err
	}
	tc := TableCopy{Table: sch.Table}
	if err := src.WithContext(ctx).Model(model).Count(&tc.SourceRows).Error; err != nil {
		return tc, fmt.Errorf("count source %s: %w", tc.Table, err)
	}
	if opt.DryRun {
		// The destination may not even be migrated in a dry run: report what we can.
		if dstRoot.Migrator().HasTable(tc.Table) {
			_ = dstTx.WithContext(ctx).Model(model).Count(&tc.DestRows).Error
		}
		opt.logf("%-26s source=%d destination=%d (dry run)", tc.Table, tc.SourceRows, tc.DestRows)
		return tc, nil
	}

	var existing int64
	if err := dstTx.Model(model).Count(&existing).Error; err != nil {
		return tc, fmt.Errorf("count destination %s: %w", tc.Table, err)
	}
	if existing > 0 {
		if !opt.Replace {
			return tc, fmt.Errorf("destination table %s already has %d row(s); start from an empty database (migrate up only, do not start the gateway on it first) or pass --replace", tc.Table, existing)
		}
		if err := dstTx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(model).Error; err != nil {
			return tc, fmt.Errorf("clear destination %s: %w", tc.Table, err)
		}
	}

	insertSQL, fields := buildInsert(dstTx, sch)
	sliceType := reflect.SliceOf(reflect.TypeOf(model).Elem())
	slicePtr := reflect.New(sliceType)
	var copied int64
	res := src.WithContext(ctx).Model(model).Order(sch.PrioritizedPrimaryField.DBName).
		FindInBatches(slicePtr.Interface(), opt.BatchSize, func(_ *gorm.DB, _ int) error {
			rows := slicePtr.Elem()
			n := rows.Len()
			if n == 0 {
				return nil
			}
			args := make([]interface{}, 0, n*len(fields))
			placeholders := make([]string, 0, n)
			one := "(" + strings.TrimSuffix(strings.Repeat("?,", len(fields)), ",") + ")"
			for i := 0; i < n; i++ {
				row := rows.Index(i)
				for _, f := range fields {
					v, _ := f.ValueOf(ctx, row)
					args = append(args, derefValue(v))
				}
				placeholders = append(placeholders, one)
			}
			if err := dstTx.Exec(insertSQL+strings.Join(placeholders, ","), args...).Error; err != nil {
				return fmt.Errorf("insert into %s: %w", tc.Table, err)
			}
			copied += int64(n)
			return nil
		})
	if res.Error != nil {
		return tc, fmt.Errorf("copy %s: %w", tc.Table, res.Error)
	}
	tc.Copied = copied
	if err := dstTx.Model(model).Count(&tc.DestRows).Error; err != nil {
		return tc, fmt.Errorf("count destination %s: %w", tc.Table, err)
	}
	if !opt.SkipVerify {
		if tc.SourceHash, err = tableHash(ctx, src, model, sch, opt.BatchSize); err != nil {
			return tc, err
		}
		if tc.DestHash, err = tableHash(ctx, dstTx, model, sch, opt.BatchSize); err != nil {
			return tc, err
		}
		tc.Verified = tc.SourceRows == tc.DestRows && tc.SourceRows == tc.Copied && tc.SourceHash == tc.DestHash
	}
	opt.logf("%-26s source=%d copied=%d destination=%d verified=%v", tc.Table, tc.SourceRows, tc.Copied, tc.DestRows, tc.Verified)
	return tc, nil
}

func buildInsert(db *gorm.DB, sch *schema.Schema) (string, []*schema.Field) {
	var fields []*schema.Field
	var sb strings.Builder
	sb.WriteString("INSERT INTO ")
	db.Dialector.QuoteTo(&sb, sch.Table)
	sb.WriteString(" (")
	for _, f := range sch.Fields {
		if f.DBName == "" || !f.Creatable {
			continue
		}
		if len(fields) > 0 {
			sb.WriteString(",")
		}
		db.Dialector.QuoteTo(&sb, f.DBName)
		fields = append(fields, f)
	}
	sb.WriteString(") VALUES ")
	return sb.String(), fields
}

// derefValue turns typed nil pointers into untyped nil (NULL) and dereferences other pointers.
func derefValue(v interface{}) interface{} {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	return rv.Interface()
}

// tableHash fingerprints a table's content in primary-key order. Times are normalised to UTC
// microseconds (PostgreSQL's precision) so a faithful copy compares equal.
func tableHash(ctx context.Context, db *gorm.DB, model interface{}, sch *schema.Schema, batch int) (string, error) {
	h := sha256.New()
	sliceType := reflect.SliceOf(reflect.TypeOf(model).Elem())
	slicePtr := reflect.New(sliceType)
	res := db.WithContext(ctx).Model(model).Order(sch.PrioritizedPrimaryField.DBName).
		FindInBatches(slicePtr.Interface(), batch, func(_ *gorm.DB, _ int) error {
			rows := slicePtr.Elem()
			for i := 0; i < rows.Len(); i++ {
				row := rows.Index(i)
				for _, f := range sch.Fields {
					if f.DBName == "" {
						continue
					}
					v, _ := f.ValueOf(ctx, row)
					h.Write([]byte(canonical(derefValue(v))))
					h.Write([]byte{0x1f})
				}
				h.Write([]byte{0x1e})
			}
			return nil
		})
	if res.Error != nil {
		return "", fmt.Errorf("hash %s: %w", sch.Table, res.Error)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func canonical(v interface{}) string {
	switch t := v.(type) {
	case nil:
		return "\x00null"
	case time.Time:
		return "t" + strconv.FormatInt(t.UTC().Truncate(time.Microsecond).UnixMicro(), 10)
	case float64:
		return "f" + strconv.FormatFloat(t, 'g', -1, 64)
	case float32:
		return "f" + strconv.FormatFloat(float64(t), 'g', -1, 32)
	case string:
		return "s" + t
	case bool:
		return "b" + strconv.FormatBool(t)
	default:
		return fmt.Sprintf("v%v", t)
	}
}
