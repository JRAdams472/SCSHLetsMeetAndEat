package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/backup"
	_ "modernc.org/sqlite"
)

const testPassphrase = "test-passphrase-with-32-plus-characters"

// End-to-end: build a real backup with the backup package and restore it
// through the command's logic.
func TestRunRestoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "meetandeat.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE items (name TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO items VALUES ('pie')"); err != nil {
		t.Fatal(err)
	}

	uploads := filepath.Join(dir, "uploads")
	if err := os.MkdirAll(uploads, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploads, "pie.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	backupPath, err := backup.Create(context.Background(), db, uploads, filepath.Join(dir, "backups"), testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	dest := filepath.Join(dir, "restore")
	if err := runRestore(backupPath, dest, testPassphrase); err != nil {
		t.Fatalf("runRestore: %v", err)
	}
	restored, err := sql.Open("sqlite", filepath.Join(dest, "meetandeat.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	var name string
	if err := restored.QueryRow("SELECT name FROM items").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "pie" {
		t.Errorf("restored row = %q", name)
	}
}

func TestRunRestoreWrongPassphrase(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "meetandeat.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	backupPath, err := backup.Create(context.Background(), db, filepath.Join(dir, "up"), filepath.Join(dir, "backups"), testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if err := runRestore(backupPath, filepath.Join(dir, "restore"), "wrong-passphrase-but-long-enough"); err == nil {
		t.Fatal("restore with wrong passphrase succeeded")
	}
}
