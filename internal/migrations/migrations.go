// Package migrations embeds and applies the database schema.
package migrations

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed *.sql
var files embed.FS

var applyMu sync.Mutex

// addColumnStmt matches a single-line ALTER TABLE ... ADD COLUMN statement.
// Migration files write one such statement per line, which lets the runner
// check whether the column already exists before executing it.
var addColumnStmt = regexp.MustCompile(`(?i)^\s*ALTER\s+TABLE\s+("?[A-Za-z_][A-Za-z0-9_]*"?)\s+ADD\s+COLUMN\s+("?[A-Za-z_][A-Za-z0-9_]*"?)`)

// Apply runs every embedded migration that has not been applied yet, in
// filename order. SQLite serialises writers, so a process-wide mutex plus the
// schema_migrations table is enough to keep startup idempotent.
func Apply(ctx context.Context, db *sql.DB) error {
	applyMu.Lock()
	defer applyMu.Unlock()

	// Run migrations on one pinned connection with foreign keys off so that a
	// table rebuild (copy, drop, rename) does not cascade-delete child rows.
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
		return fmt.Errorf("disable foreign keys: %w", err)
	}
	defer conn.ExecContext(context.Background(), `PRAGMA foreign_keys=ON`)

	if _, err := conn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name text PRIMARY KEY,
			applied_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var exists int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations WHERE name=?`, name).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		raw, err := files.ReadFile(name)
		if err != nil {
			return err
		}
		body, err := skipExistingColumns(ctx, conn, string(raw))
		if err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, body); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(name) VALUES(?)`, name); err != nil {
			tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// skipExistingColumns comments out single-line ALTER TABLE ... ADD COLUMN
// statements whose column already exists. SQLite has no ADD COLUMN IF NOT
// EXISTS, so a repair migration that replays an earlier migration must
// tolerate databases where some or all of those columns are already present
// (fresh databases) as well as databases where they are not (upgraded ones).
func skipExistingColumns(ctx context.Context, conn *sql.Conn, body string) (string, error) {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		m := addColumnStmt.FindStringSubmatch(line)
		if m == nil || !strings.HasSuffix(strings.TrimSpace(line), ";") {
			// Leave multi-line statements alone: skipping them safely would
			// require parsing the whole statement, not just its first line.
			continue
		}
		table := strings.Trim(m[1], `"`)
		column := strings.Trim(m[2], `"`)
		var exists int
		if err := conn.QueryRowContext(ctx,
			`SELECT count(*) FROM pragma_table_info(?) WHERE name=?`, table, column).Scan(&exists); err != nil {
			return "", fmt.Errorf("check column %s.%s: %w", table, column, err)
		}
		if exists > 0 {
			lines[i] = "-- column already exists: " + strings.TrimSpace(line)
		}
	}
	return strings.Join(lines, "\n"), nil
}
