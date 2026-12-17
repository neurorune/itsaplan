// Package store is the data access layer. It wraps database/sql on SQLite and
// exposes typed, hand-written queries; there is no ORM.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/neurorune/itsaplan/internal/migrations"
)

// Row, Rows, Result and Tx are the small surface the query helpers need. The
// adapters below implement them on database/sql, and translate() rewrites the
// few PostgreSQL-isms inherited from the upstream SQL.
type Row interface {
	Scan(dest ...any) error
}

type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close()
}

type Result interface {
	RowsAffected() int64
}

type Tx interface {
	Exec(ctx context.Context, sql string, args ...any) (Result, error)
	Query(ctx context.Context, sql string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) Row
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

type Pool interface {
	Exec(ctx context.Context, sql string, args ...any) (Result, error)
	Query(ctx context.Context, sql string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) Row
	Begin(ctx context.Context) (Tx, error)
	Close()
	Ping(ctx context.Context) error
}

// Store owns the SQLite handle.
type Store struct {
	Pool Pool
	db   *sql.DB
}

// New opens the SQLite database at path and applies migrations.
func New(ctx context.Context, path string, maxConns int) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if maxConns <= 0 || maxConns > 8 {
		maxConns = 4
	}
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxConns)
	db.SetConnMaxLifetime(0)

	pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	if _, err := db.ExecContext(ctx, `PRAGMA journal_mode=WAL`); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable WAL: %w", err)
	}
	if err := migrations.Apply(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{Pool: &sqlPool{db: db}, db: db}, nil
}

// Close releases the database handle.
func (s *Store) Close() { _ = s.db.Close() }

// Ping checks the database.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// DB exposes the underlying handle for migrations and tests.
func (s *Store) DB() *sql.DB { return s.db }

// Tx runs fn in a transaction, rolling back on error or panic.
func (s *Store) Tx(ctx context.Context, fn func(Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// JSON encodes a value for a JSON text parameter.
func JSON(v any) []byte {
	if v == nil {
		return []byte("null")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("null")
	}
	return b
}

// DecodeJSON unmarshals stored JSON text into v.
func DecodeJSON(b []byte, v any) error {
	if len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, v)
}

// ErrNotFound is returned by lookups when no row matches.
var ErrNotFound = errors.New("not found")

// IsNotFound reports whether err means "no row".
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, sql.ErrNoRows)
}

// Nullable helpers for optional foreign keys.
func NullInt(i *int) any {
	if i == nil {
		return nil
	}
	return *i
}

func NullStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

// Scanner is implemented by Row and Rows.
type Scanner interface {
	Scan(dest ...any) error
}

type dbRows = Rows
type dbTx = Tx

// itoa is a local helper for SQL placeholders.
func itoa(n int) string { return strconv.Itoa(n) }

// prefixed turns "a,b,c" into "t.a,t.b,t.c".
func prefixed(alias, cols string) string {
	parts := strings.Split(cols, ",")
	for i, p := range parts {
		parts[i] = alias + "." + strings.TrimSpace(p)
	}
	return strings.Join(parts, ",")
}

// One scans exactly one row, translating sql.ErrNoRows into ErrNotFound.
func One[T any](row Scanner, scan func(Scanner) (T, error)) (T, error) {
	v, err := scan(row)
	if errors.Is(err, sql.ErrNoRows) {
		var zero T
		return zero, ErrNotFound
	}
	return v, err
}

// ---------------------------------------------------------------------------
// SQLite adapter

type sqlPool struct{ db *sql.DB }

func (p *sqlPool) Exec(ctx context.Context, q string, args ...any) (Result, error) {
	q, args, err := translate(q, args)
	if err != nil {
		return nil, err
	}
	res, err := p.db.ExecContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return sqlResult{res}, nil
}

func (p *sqlPool) Query(ctx context.Context, q string, args ...any) (Rows, error) {
	q, args, err := translate(q, args)
	if err != nil {
		return nil, err
	}
	rows, err := p.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return &sqlRows{rows}, nil
}

func (p *sqlPool) QueryRow(ctx context.Context, q string, args ...any) Row {
	q, args, err := translate(q, args)
	if err != nil {
		return errRow{err}
	}
	return p.db.QueryRowContext(ctx, q, args...)
}

func (p *sqlPool) Begin(ctx context.Context) (Tx, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &sqlTx{tx: tx}, nil
}

func (p *sqlPool) Close()                         { _ = p.db.Close() }
func (p *sqlPool) Ping(ctx context.Context) error { return p.db.PingContext(ctx) }

type sqlTx struct{ tx *sql.Tx }

func (t *sqlTx) Exec(ctx context.Context, q string, args ...any) (Result, error) {
	q, args, err := translate(q, args)
	if err != nil {
		return nil, err
	}
	res, err := t.tx.ExecContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return sqlResult{res}, nil
}

func (t *sqlTx) Query(ctx context.Context, q string, args ...any) (Rows, error) {
	q, args, err := translate(q, args)
	if err != nil {
		return nil, err
	}
	rows, err := t.tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return &sqlRows{rows}, nil
}

func (t *sqlTx) QueryRow(ctx context.Context, q string, args ...any) Row {
	q, args, err := translate(q, args)
	if err != nil {
		return errRow{err}
	}
	return t.tx.QueryRowContext(ctx, q, args...)
}

func (t *sqlTx) Commit(ctx context.Context) error   { return t.tx.Commit() }
func (t *sqlTx) Rollback(ctx context.Context) error { return t.tx.Rollback() }

type errRow struct{ err error }

func (r errRow) Scan(dest ...any) error { return r.err }

type sqlResult struct{ sql.Result }

func (r sqlResult) RowsAffected() int64 {
	n, _ := r.Result.RowsAffected()
	return n
}

type sqlRows struct{ *sql.Rows }

func (r *sqlRows) Close() { _ = r.Rows.Close() }

// ---------------------------------------------------------------------------
// PostgreSQL -> SQLite query rewriting

var (
	castRe      = regexp.MustCompile(`::[A-Za-z_][A-Za-z0-9_]*`)
	forUpdateRe = regexp.MustCompile(`(?i)\s+FOR\s+UPDATE(?:\s+OF\s+[A-Za-z_][A-Za-z0-9_]*)?(?:\s+SKIP\s+LOCKED)?`)
	nowRe       = regexp.MustCompile(`(?i)\bnow\s*\(\s*\)`)
)

// translate rewrites the handful of PostgreSQL constructs used by the query
// layer and converts positional $n placeholders into SQLite '?' bindings.
func translate(q string, args []any) (string, []any, error) {
	q = castRe.ReplaceAllString(q, "")
	q = forUpdateRe.ReplaceAllString(q, "")
	q = nowRe.ReplaceAllString(q, "CURRENT_TIMESTAMP")
	q = strings.ReplaceAll(q, "ILIKE", "LIKE")
	q = strings.ReplaceAll(q, "ilike", "like")
	if !strings.Contains(q, "$") {
		return q, args, nil
	}

	buf := make([]byte, 0, len(q)+16)
	outArgs := make([]any, 0, len(args))
	for i := 0; i < len(q); {
		if q[i] == '$' && i+1 < len(q) && q[i+1] >= '0' && q[i+1] <= '9' {
			j := i + 1
			for j < len(q) && q[j] >= '0' && q[j] <= '9' {
				j++
			}
			n, err := strconv.Atoi(q[i+1 : j])
			if err != nil || n < 1 || n > len(args) {
				return "", nil, fmt.Errorf("invalid placeholder %s", q[i:j])
			}
			// project_id=ANY($1) -> project_id IN (?,?,...)
			trimmed := trimRightSpace(buf)
			if len(trimmed) >= 4 && strings.EqualFold(string(trimmed[len(trimmed)-4:]), "ANY(") &&
				j < len(q) && q[j] == ')' {
				if list, ok := sliceValues(args[n-1]); ok {
					buf = trimmed[:len(trimmed)-4]
					buf = trimRightSpace(buf)
					if len(buf) > 0 && buf[len(buf)-1] == '=' {
						buf = trimRightSpace(buf[:len(buf)-1])
					}
					buf = append(buf, " IN ("...)
					if len(list) == 0 {
						buf = append(buf, "NULL"...)
					}
					for k, v := range list {
						if k > 0 {
							buf = append(buf, ',')
						}
						buf = append(buf, '?')
						outArgs = append(outArgs, v)
					}
					buf = append(buf, ')')
					i = j + 1
					continue
				}
			}
			buf = append(buf, '?')
			outArgs = append(outArgs, args[n-1])
			i = j
			continue
		}
		buf = append(buf, q[i])
		i++
	}
	return string(buf), outArgs, nil
}

func trimRightSpace(b []byte) []byte {
	for len(b) > 0 {
		switch b[len(b)-1] {
		case ' ', '\t', '\r', '\n':
			b = b[:len(b)-1]
		default:
			return b
		}
	}
	return b
}

func sliceValues(v any) ([]any, bool) {
	if v == nil {
		return nil, false
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	out := make([]any, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out[i] = rv.Index(i).Interface()
	}
	return out, true
}

// parseDBTime parses timestamp strings returned by SQLite expressions
// (aggregates/COALESCE lose the declared column type).
func parseDBTime(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999 -0700 MST",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, v); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("parse time %q", v)
}
