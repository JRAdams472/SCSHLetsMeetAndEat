// Package backup creates encrypted, retention-limited backups of the
// SQLite database and uploaded images, and restores them for disaster
// recovery or isolated verification.
//
// Encryption uses age in passphrase mode (scrypt) keyed by the deployment's
// SESSION_SECRET — that variable's documented purpose. The passphrase never
// leaves the host, and backups are useless without it. SQLite itself is not
// encrypted at rest; the backup file is the encrypted artifact.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"filippo.io/age"
)

// Create writes an encrypted backup of dbPath and uploadsDir into outDir and
// returns the backup file path. The database is snapshotted with SQLite's
// online backup API so a live server can be backed up without downtime or
// copying a half-written file.
func Create(ctx context.Context, db *sql.DB, uploadsDir, outDir, passphrase string) (string, error) {
	if len(passphrase) < 32 {
		return "", fmt.Errorf("backup passphrase must be at least 32 characters")
	}
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return "", err
	}

	// Consistent online snapshot of the database.
	snapshot := filepath.Join(outDir, ".snapshot.db")
	defer os.Remove(snapshot)
	if err := snapshotDatabase(ctx, db, snapshot); err != nil {
		return "", fmt.Errorf("snapshotting database: %w", err)
	}

	now := time.Now().UTC()
	name := fmt.Sprintf("backup-%s.tar.gz.age", now.Format("20060102-150405"))
	outPath := filepath.Join(outDir, name)
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}

	recipient, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		out.Close()
		os.Remove(outPath)
		return "", err
	}
	encWriter, err := age.Encrypt(out, recipient)
	if err != nil {
		out.Close()
		os.Remove(outPath)
		return "", err
	}
	gz := gzip.NewWriter(encWriter)
	tw := tar.NewWriter(gz)

	// Database snapshot first.
	if err := addFile(tw, snapshot, "meetandeat.db"); err != nil {
		tw.Close()
		out.Close()
		os.Remove(outPath)
		return "", err
	}
	// Every uploaded image.
	entries, err := os.ReadDir(uploadsDir)
	if err != nil && !os.IsNotExist(err) {
		tw.Close()
		out.Close()
		os.Remove(outPath)
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if err := addFile(tw, filepath.Join(uploadsDir, e.Name()), "uploads/"+e.Name()); err != nil {
			tw.Close()
			out.Close()
			os.Remove(outPath)
			return "", err
		}
	}
	// Close in exact order: tar, gzip, age, file.
	if err := tw.Close(); err != nil {
		out.Close()
		os.Remove(outPath)
		return "", err
	}
	if err := gz.Close(); err != nil {
		out.Close()
		os.Remove(outPath)
		return "", err
	}
	if err := encWriter.Close(); err != nil {
		out.Close()
		os.Remove(outPath)
		return "", err
	}
	if err := out.Close(); err != nil {
		os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

// snapshotDatabase uses SQLite's VACUUM INTO for a consistent online copy —
// available since SQLite 3.27 and far simpler than the incremental backup
// API. It copies the committed database state without locking out writers
// for the duration.
func snapshotDatabase(ctx context.Context, db *sql.DB, dest string) error {
	escaped := strings.ReplaceAll(dest, "'", "''")
	_, err := db.ExecContext(ctx, "VACUUM INTO '" + escaped + "'")
	return err
}

func addFile(tw *tar.Writer, src, nameInArchive string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	header := &tar.Header{
		Name:    nameInArchive,
		Size:    info.Size(),
		Mode:    0o600,
		ModTime: info.ModTime(),
	}
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(tw, f)
	return err
}

// Prune deletes all but the newest `keep` backup files in outDir, enforcing
// the retention limit. Returns the number deleted.
func Prune(outDir string, keep int) (int, error) {
	matches, err := filepath.Glob(filepath.Join(outDir, "backup-*.tar.gz.age"))
	if err != nil {
		return 0, err
	}
	// Names carry a UTC timestamp, so lexical order is chronological.
	sort.Strings(matches)
	deleted := 0
	for len(matches) > keep {
		if err := os.Remove(matches[0]); err != nil {
			return deleted, err
		}
		matches = matches[1:]
		deleted++
	}
	return deleted, nil
}

// Restore decrypts a backup file into destDir, producing meetandeat.db and
// an uploads/ directory. Intended for disaster recovery and for restore
// testing in an isolated environment.
func Restore(backupPath, destDir, passphrase string) error {
	f, err := os.Open(backupPath)
	if err != nil {
		return err
	}
	defer f.Close()

	identity, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return err
	}
	decReader, err := age.Decrypt(f, identity)
	if err != nil {
		return fmt.Errorf("decrypting backup (wrong passphrase or corrupted file): %w", err)
	}
	gz, err := gzip.NewReader(decReader)
	if err != nil {
		return fmt.Errorf("reading backup archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)

	if err := os.MkdirAll(filepath.Join(destDir, "uploads"), 0o700); err != nil {
		return err
	}
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading backup archive: %w", err)
		}
		// Constrain extraction to destDir — a tar slip in a crafted backup
		// must not write outside the restore target.
		clean := filepath.Clean(header.Name)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			return fmt.Errorf("unsafe path in backup archive: %q", header.Name)
		}
		target := filepath.Join(destDir, clean)
		if header.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, tr)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
}
