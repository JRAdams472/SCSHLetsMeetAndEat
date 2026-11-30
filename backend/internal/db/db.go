// Package db manages the SQLite database connection and schema migrations.
package db

import (
	"database/sql"
	"embed"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite" // pure-Go SQLite driver, registered as "sqlite"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Open opens (creating if necessary) the SQLite database at path, applies
// connection pragmas appropriate for this application, and returns the pool.
// The pool is limited to a single connection: SQLite allows only one writer
// at a time, and a single connection keeps behavior deterministic for this
// small CMS workload.
func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("opening sqlite database %q: %w", path, err)
	}

	db.SetMaxOpenConns(1)

	// Foreign-key enforcement is deliberately NOT enabled here: some
	// migrations (notably the users-table rebuild that adds the superuser
	// role) must drop and recreate a referenced table, which is only safe
	// with enforcement off. Migrate re-enables enforcement when it finishes,
	// so runtime behavior is unchanged for callers that migrate — which is
	// every production path.
	pragmas := []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA foreign_keys = OFF",
		"PRAGMA busy_timeout = 5000",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			db.Close()
			return nil, fmt.Errorf("applying %q: %w", p, err)
		}
	}

	return db, nil
}

// Migrate applies any unapplied embedded SQL migrations in version order.
// It is idempotent and safe to call on every startup.
func Migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return fmt.Errorf("creating schema_migrations table: %w", err)
	}

	names, err := migrationNames()
	if err != nil {
		return err
	}

	for _, name := range names {
		version := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))

		applied, err := isApplied(db, version)
		if err != nil {
			return err
		}
		if applied {
			continue
		}

		body, err := migrationFS.ReadFile(name)
		if err != nil {
			return fmt.Errorf("reading migration %q: %w", name, err)
		}

		if err := applyMigration(db, version, string(body)); err != nil {
			return err
		}
	}

	// Migrations are complete: re-enable foreign-key enforcement for the
	// life of the process. The pragma is a no-op inside a transaction, which
	// is why it lives here rather than in the migration bodies.
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return fmt.Errorf("re-enabling foreign keys after migrations: %w", err)
	}

	return nil
}

// migrationNames returns the embedded migration file names in version order.
func migrationNames() ([]string, error) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return nil, fmt.Errorf("listing embedded migrations: %w", err)
	}

	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		names = append(names, "migrations/"+e.Name())
	}
	sort.Strings(names) // zero-padded numeric prefixes sort correctly as strings
	return names, nil
}

func isApplied(db *sql.DB, version string) (bool, error) {
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE version = ?", version).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("checking migration %q: %w", version, err)
	}
	return count > 0, nil
}

// applyMigration runs one migration inside a transaction and records it.
func applyMigration(db *sql.DB, version, body string) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("beginning migration %q: %w", version, err)
	}
	defer tx.Rollback()

	// modernc.org/sqlite executes multi-statement scripts in a single Exec.
	if _, err := tx.Exec(body); err != nil {
		return fmt.Errorf("applying migration %q: %w", version, err)
	}

	if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES (?)", version); err != nil {
		return fmt.Errorf("recording migration %q: %w", version, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing migration %q: %w", version, err)
	}
	return nil
}
