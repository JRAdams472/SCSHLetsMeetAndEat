// Command backup creates an encrypted, retention-limited backup of the
// database and uploads. Run it against the deployment volume — in Docker:
//
//	docker compose exec backend /app/backup
//
// or on a schedule from the host cron. The backup file is encrypted with
// age in passphrase mode keyed by SESSION_SECRET, so it is safe to copy
// off-site; without the passphrase it is noise.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/backup"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/config"
	_ "modernc.org/sqlite"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "backup failed:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()
	if len(cfg.SessionSecret) < 32 {
		return fmt.Errorf("SESSION_SECRET must be at least 32 characters — it is the backup encryption passphrase")
	}
	db, err := sql.Open("sqlite", cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer db.Close()

	// Default to a backups directory inside the data volume, beside the
	// database — the one location the unprivileged container user can
	// always write.
	backupDir := os.Getenv("BACKUP_DIR")
	if backupDir == "" {
		backupDir = filepath.Join(filepath.Dir(cfg.DatabasePath), "backups")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	path, err := backup.Create(ctx, db, cfg.UploadsDir, backupDir, cfg.SessionSecret)
	if err != nil {
		return err
	}
	fmt.Println("backup written:", path)

	// Retention: keep the newest 7 encrypted backups (a week of daily runs).
	deleted, err := backup.Prune(backupDir, 7)
	if err != nil {
		return fmt.Errorf("backup written but pruning failed: %w", err)
	}
	if deleted > 0 {
		fmt.Printf("pruned %d backup(s) past the retention limit\n", deleted)
	}
	return nil
}
