// Command server runs the MeetAndEat backend HTTP service.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/config"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/emailworker"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/mailer"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/server"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	return runWithSignals(nil)
}

// runWithSignals contains the server lifecycle so tests can exercise startup
// and graceful shutdown without depending on OS-specific signal delivery.
func runWithSignals(stop <-chan os.Signal) error {
	cfg := config.Load()

	if cfg.IsProduction() && len(cfg.SessionSecret) < 32 {
		return errors.New("SESSION_SECRET must be at least 32 characters in production")
	}

	// In production the PUBLIC_URL goes into every email link members click.
	// A localhost or insecure value is always a misconfiguration, so refuse
	// to start rather than sending members broken or spoofable links.
	if cfg.IsProduction() {
		u, err := url.Parse(cfg.PublicURL)
		if err != nil || u.Scheme != "https" || u.Host == "" ||
			strings.HasPrefix(u.Host, "localhost") || strings.HasPrefix(u.Host, "127.") || u.Host == "[::1]" {
			return fmt.Errorf("PUBLIC_URL must be the public https address of the site in production (got %q)", cfg.PublicURL)
		}
	}

	// The web bootstrap admin path was removed: registration can no longer
	// grant any privileged role, so a leftover BOOTSTRAP_ADMIN_EMAIL would be
	// a dangerous false promise — operators might believe they have an admin
	// account when they do not, or worse, that the variable still confers
	// privilege through some other path. Refuse to start while it is set.
	if os.Getenv("BOOTSTRAP_ADMIN_EMAIL") != "" {
		return errors.New("BOOTSTRAP_ADMIN_EMAIL is no longer supported and must be removed from the environment — use the offline provision-superuser command instead (see docs/operations.md)")
	}

	// Ensure the database directory exists for local development. When
	// running in Docker the data directory is a mounted volume.
	if dir := filepath.Dir(cfg.DatabasePath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating database directory: %w", err)
		}
	}

	database, err := db.Open(cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer database.Close()

	if err := db.Migrate(database); err != nil {
		return err
	}
	slog.Info("database ready", "path", cfg.DatabasePath)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.NewHandlerWithDB(cfg, database),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("server listening", "addr", srv.Addr, "environment", cfg.Environment)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	// Email reminders are opt-in: many VPS providers block outbound SMTP
	// ports, so the site must work fully with email disabled. When enabled,
	// the worker delivers queued reminder jobs in the background and delivery
	// failures are visible to administrators on the dashboard.
	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	if cfg.EmailEnabled {
		sender := mailer.NewSender(mailer.Config{
			Host:     cfg.SMTPHost,
			Port:     cfg.SMTPPort,
			Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword,
			From:     cfg.SMTPFrom,
			TLSMode:  cfg.SMTPTLSMode,
		})
		worker := emailworker.New(store.New(database), sender, emailworker.Config{
			Interval: time.Duration(cfg.EmailWorkerIntervalSeconds) * time.Second,
		})
		go func() {
			if err := worker.Start(workerCtx); err != nil {
				slog.Error("email worker exited with error", "error", err)
			}
		}()
		slog.Info("email reminders enabled", "smtp_host", cfg.SMTPHost, "smtp_port", cfg.SMTPPort)
	} else {
		slog.Info("email reminders disabled: set EMAIL_ENABLED=true with SMTP settings to enable")
	}

	// Session hygiene: expired sessions are never honored at sign-in time,
	// but sweeping them hourly keeps the table honest — a member reviewing
	// where they are signed in should not share storage with months of dead
	// sessions, and the inventory stays meaningful.
	go func() {
		janitorStore := store.New(database)
		sweep := func() {
			if err := janitorStore.DeleteExpiredSessions(workerCtx, time.Now().UTC()); err != nil {
				slog.Warn("expired session sweep failed", "error", err)
			}
			// Retention (finding F12): delivered reminder emails contain
			// member personal data and are purged 90 days after sending.
			// Session IP/user-agent rows disappear with the sessions
			// themselves in the sweep above.
			if _, err := janitorStore.PurgeSentEmails(workerCtx, time.Now().UTC().AddDate(0, 0, -90)); err != nil {
				slog.Warn("sent email purge failed", "error", err)
			}
		}
		sweep()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
				sweep()
			}
		}
	}()

	if stop == nil {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
		defer signal.Stop(ch)
		stop = ch
	}

	select {
	case sig := <-stop:
		slog.Info("shutdown signal received", "signal", sig.String())
	case err := <-errCh:
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	stopWorker()
	if err := srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	slog.Info("server stopped gracefully")
	return nil
}
