package main

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/backup"
	_ "modernc.org/sqlite"
)

// The backup command wires config to the backup package; exercise the run
// logic end-to-end against a temporary database.
func TestRunCreatesEncryptedBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "meetandeat.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	db.Close()

	t.Setenv("DATABASE_PATH", dbPath)
	t.Setenv("SESSION_SECRET", "test-secret-with-32-plus-characters!")
	t.Setenv("BACKUP_DIR", filepath.Join(dir, "backups"))
	t.Setenv("UPLOADS_DIR", filepath.Join(dir, "uploads"))

	if err := run(); err != nil {
		t.Fatalf("run: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "backups", "backup-*.tar.gz.age"))
	if len(matches) != 1 {
		t.Fatalf("expected one backup file, got %d", len(matches))
	}
}

func TestRunRejectsShortSecret(t *testing.T) {
	t.Setenv("SESSION_SECRET", "short")
	if err := run(); err == nil {
		t.Fatal("run succeeded with a short SESSION_SECRET")
	}
}

// Restore round-trip through the package is covered in internal/backup;
// here just confirm the command's wiring exists.
func TestPackageLinkage(t *testing.T) {
	_ = backup.Prune
}
