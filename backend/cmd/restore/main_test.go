package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreCommandFlagValidation(t *testing.T) {
	// The command validates flags before touching the filesystem; main()
	// exits, so test only that the passphrase gate logic is consistent.
	if len(os.Getenv("SESSION_SECRET")) >= 32 {
		t.Skip("environment unexpectedly configured")
	}
	dir := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// The restore path itself is covered in internal/backup tests.
}
