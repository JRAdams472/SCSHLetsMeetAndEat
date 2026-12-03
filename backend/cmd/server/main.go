// Command server runs the MeetAndEat backend HTTP service.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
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

// validateProductionConfig implements the fail-closed production perimeter:
// unsafe or contradictory configuration must stop the boot before residents
// can reach a half-configured site. In particular, email links must belong
// to the public virtual host, rate limiting must know which proxy
// addresses to trust, and enabling email requires complete SMTP settings.
func validateProductionConfig(cfg config.Config) error {
	if len(cfg.SessionSecret) < 32 {
		return errors.New("SESSION_SECRET must be at least 32 characters in production")
	}

	u, err := url.Parse(cfg.PublicURL)
	if err != nil || u.Scheme != "https" || u.Host == "" ||
		strings.HasPrefix(u.Host, "localhost") || strings.HasPrefix(u.Host, "127.") || u.Host == "[::1]" {
		return fmt.Errorf("PUBLIC_URL must be the public https address of the site in production (got %q)", cfg.PublicURL)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return fmt.Errorf("PUBLIC_URL must be only the site's public https origin in production (got %q)", cfg.PublicURL)
	}
	if port := u.Port(); port != "" && port != "443" {
		return fmt.Errorf("PUBLIC_URL must use the standard https port in production (got port %q)", port)
	}

	siteDomain := normalizeDomain(cfg.SiteDomain)
	if siteDomain == "" {
		return errors.New("SITE_DOMAIN must be set to the public virtual host in production")
	}
	publicHost := normalizeDomain(u.Hostname())
	if siteDomain != publicHost {
		return fmt.Errorf("SITE_DOMAIN %q must match the PUBLIC_URL host %q", cfg.SiteDomain, publicHost)
	}

	if len(cfg.TrustedProxies) == 0 {
		return errors.New("TRUSTED_PROXIES must name the Docker proxy network in production")
	}
	for _, entry := range cfg.TrustedProxies {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			return errors.New("TRUSTED_PROXIES contains an empty entry")
		}
		if strings.Contains(entry, "/") {
			if _, err := netip.ParsePrefix(entry); err != nil {
				return fmt.Errorf("TRUSTED_PROXIES entry %q is not a valid CIDR range", entry)
			}
			continue
		}
		if _, err := netip.ParseAddr(entry); err != nil {
			return fmt.Errorf("TRUSTED_PROXIES entry %q is not a valid IP address or CIDR range", entry)
		}
	}

	if cfg.EmailEnabled {
		if strings.TrimSpace(cfg.SMTPHost) == "" {
			return errors.New("SMTP_HOST is required when EMAIL_ENABLED=true in production; set EMAIL_ENABLED=false to run without reminders")
		}
		if strings.TrimSpace(cfg.SMTPFrom) == "" {
			return errors.New("SMTP_FROM is required when EMAIL_ENABLED=true in production")
		}
		port, err := strconv.Atoi(cfg.SMTPPort)
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("SMTP_PORT must be a valid TCP port when EMAIL_ENABLED=true (got %q)", cfg.SMTPPort)
		}
		switch cfg.SMTPTLSMode {
		case "none", "starttls", "tls":
		default:
			return fmt.Errorf("SMTP_TLS_MODE must be none, starttls, or tls (got %q)", cfg.SMTPTLSMode)
		}
	}
	return nil
}

func normalizeDomain(value string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), ".")
}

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

	if cfg.IsProduction() {
		if err := validateProductionConfig(cfg); err != nil {
			return err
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
