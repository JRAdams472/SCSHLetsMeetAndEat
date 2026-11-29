package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	appdb "github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
)

func setCoverageTestEnv(t *testing.T, databasePath string) {
	t.Helper()
	t.Setenv("PORT", "0")
	t.Setenv("DATABASE_PATH", databasePath)
	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("SESSION_SECRET", "")
}

func TestRunWithSignalsReturnsDatabaseDirectoryError(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, []byte("file blocks database directory creation"), 0o600); err != nil {
		t.Fatalf("creating blocker file: %v", err)
	}
	setCoverageTestEnv(t, filepath.Join(blocker, "nested", "meetandeat-test.db"))

	err := runWithSignals(make(chan os.Signal))
	if err == nil {
		t.Fatal("expected database directory creation to fail")
	}
	if !strings.Contains(err.Error(), "creating database directory") {
		t.Fatalf("error = %q, want database directory creation context", err)
	}
}

func TestRunWithSignalsReturnsDatabaseOpenError(t *testing.T) {
	// SQLite cannot open an existing directory as its database file. Startup
	// must surface that error before binding a listener.
	setCoverageTestEnv(t, t.TempDir())

	if err := runWithSignals(make(chan os.Signal)); err == nil {
		t.Fatal("expected opening a directory as the database path to fail")
	}
}

func TestRunReturnsStartupErrorWithoutListening(t *testing.T) {
	// The invalid port makes ListenAndServe fail immediately, so run returns
	// without waiting for OS signals or binding a test port.
	t.Setenv("PORT", "not-a-port")
	t.Setenv("DATABASE_PATH", filepath.Join(t.TempDir(), "run-wrapper-test.db"))
	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("SESSION_SECRET", "")

	if err := run(); err == nil {
		t.Fatal("expected run to return the startup error")
	}
}

func TestRunWithSignalsReturnsMigrationError(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "bad-schema.db")
	database, err := appdb.Open(databasePath)
	if err != nil {
		t.Fatalf("opening setup database: %v", err)
	}
	// CREATE TABLE IF NOT EXISTS in Migrate accepts this pre-existing table, but
	// the migration bookkeeping query then fails because the version column is absent.
	if _, err := database.Exec(`CREATE TABLE schema_migrations (unexpected TEXT PRIMARY KEY)`); err != nil {
		t.Fatalf("creating incompatible schema_migrations table: %v", err)
	}
	if err := database.Close(); err != nil {
		t.Fatalf("closing setup database: %v", err)
	}

	setCoverageTestEnv(t, databasePath)
	err = runWithSignals(make(chan os.Signal))
	if err == nil {
		t.Fatal("expected migration against incompatible schema_migrations table to fail")
	}
	if !strings.Contains(err.Error(), "checking migration") {
		t.Fatalf("error = %q, want migration-check context", err)
	}
}
