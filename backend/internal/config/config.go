// Package config loads runtime configuration from environment variables
// with safe local-development defaults.
package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config holds the runtime configuration for the backend server.
type Config struct {
	// Port is the TCP port the HTTP server listens on. Env: PORT (default "8080").
	Port string
	// DatabasePath is the filesystem path of the SQLite database file.
	// Env: DATABASE_PATH (default "./data/meetandeat.db").
	DatabasePath string
	// Environment is the deployment environment name, e.g. "development",
	// "staging" or "production". Env: ENVIRONMENT (default "development").
	Environment string
	// EnableHSTS controls whether the Strict-Transport-Security header is
	// emitted. It defaults to true in production and can be overridden with
	// the ENABLE_HSTS environment variable ("true"/"false").
	EnableHSTS bool
	// SessionSecret is the backup encryption passphrase. Login sessions are
	// random server-side tokens stored hashed, so they need no signing key;
	// this secret's documented purpose is encrypting backups at rest with
	// age (see cmd/backup and docs/operations.md). Production startup rejects
	// missing or short values. Env: SESSION_SECRET.
	SessionSecret string
	// ShutdownTimeout bounds graceful shutdown of the HTTP server.
	// Env: SHUTDOWN_TIMEOUT_SECONDS (default 10).
	ShutdownTimeout time.Duration
	// RateLimitGlobalRPS and RateLimitGlobalBurst configure the per-IP token
	// bucket applied to every request. Env: RATE_LIMIT_GLOBAL_RPS (default 20),
	// RATE_LIMIT_GLOBAL_BURST (default 40).
	RateLimitGlobalRPS   float64
	RateLimitGlobalBurst float64
	// RateLimitAuthRPS and RateLimitAuthBurst configure the strictest per-IP
	// bucket applied to authentication endpoints. Env: RATE_LIMIT_AUTH_RPS
	// (default 0.1), RATE_LIMIT_AUTH_BURST (default 5).
	RateLimitAuthRPS   float64
	RateLimitAuthBurst float64
	// RateLimitMutationRPS and RateLimitMutationBurst configure the per-IP
	// bucket applied to non-auth API mutations. Env: RATE_LIMIT_MUTATION_RPS
	// (default 1), RATE_LIMIT_MUTATION_BURST (default 10).
	RateLimitMutationRPS   float64
	RateLimitMutationBurst float64
	// UploadsDir is the directory where admin-uploaded images are stored.
	// Env: UPLOADS_DIR (default: an "uploads" directory beside the database).
	UploadsDir string
	// EmailEnabled controls whether the background email worker runs.
	// Defaults to false: many VPS providers block outbound SMTP ports, so
	// email is opt-in and the site works fully without it. Env: EMAIL_ENABLED.
	EmailEnabled bool

	// PublicURL is the externally visible site address used to build links in
	// verification and recovery emails.
	PublicURL string
	// SiteDomain is the public virtual host served by the outer edge proxy.
	// Production startup requires it to match PublicURL so email links and the
	// TLS virtual host cannot drift apart. Env: SITE_DOMAIN.
	SiteDomain string
	// SMTPHost, SMTPPort, SMTPUsername, SMTPPassword, SMTPFrom and SMTPTLSMode
	// configure delivery. TLS mode is none | starttls | tls.
	// Env: SMTP_HOST, SMTP_PORT (default 587), SMTP_USERNAME, SMTP_PASSWORD,
	// SMTP_FROM, SMTP_TLS_MODE (default starttls).
	SMTPHost     string
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	SMTPTLSMode  string
	// EmailWorkerIntervalSeconds tunes the polling interval.
	// Env: EMAIL_WORKER_INTERVAL_SECONDS (default 60).
	EmailWorkerIntervalSeconds int
	// TrustedProxies lists proxy IP addresses whose X-Forwarded-For headers
	// are trusted for rate limiting. Required when the site sits behind the
	// Caddy reverse proxy or the frontend dev proxy, otherwise every client
	// shares the proxy's rate-limit bucket. Env: TRUSTED_PROXIES (comma-separated).
	TrustedProxies []string
}

// Load reads configuration from the process environment, applying safe
// local-development defaults for anything unset.
func Load() Config {
	env := getenv("ENVIRONMENT", "development")

	cfg := Config{
		Port:                   getenv("PORT", "8080"),
		DatabasePath:           getenv("DATABASE_PATH", "./data/meetandeat.db"),
		Environment:            env,
		EnableHSTS:             strings.EqualFold(env, "production"),
		SessionSecret:          os.Getenv("SESSION_SECRET"),
		ShutdownTimeout:        10 * time.Second,
		RateLimitGlobalRPS:     20,
		RateLimitGlobalBurst:   40,
		RateLimitAuthRPS:       0.1,
		RateLimitAuthBurst:     5,
		RateLimitMutationRPS:   1,
		RateLimitMutationBurst: 10,
	}

	if v, ok := lookupBool("ENABLE_HSTS"); ok {
		cfg.EnableHSTS = v
	}

	if secs, err := strconv.Atoi(os.Getenv("SHUTDOWN_TIMEOUT_SECONDS")); err == nil && secs > 0 {
		cfg.ShutdownTimeout = time.Duration(secs) * time.Second
	}

	cfg.RateLimitGlobalRPS = getenvFloat("RATE_LIMIT_GLOBAL_RPS", cfg.RateLimitGlobalRPS)
	cfg.RateLimitGlobalBurst = getenvFloat("RATE_LIMIT_GLOBAL_BURST", cfg.RateLimitGlobalBurst)
	cfg.RateLimitAuthRPS = getenvFloat("RATE_LIMIT_AUTH_RPS", cfg.RateLimitAuthRPS)
	cfg.RateLimitAuthBurst = getenvFloat("RATE_LIMIT_AUTH_BURST", cfg.RateLimitAuthBurst)
	cfg.RateLimitMutationRPS = getenvFloat("RATE_LIMIT_MUTATION_RPS", cfg.RateLimitMutationRPS)
	cfg.RateLimitMutationBurst = getenvFloat("RATE_LIMIT_MUTATION_BURST", cfg.RateLimitMutationBurst)

	cfg.UploadsDir = os.Getenv("UPLOADS_DIR")
	if cfg.UploadsDir == "" {
		cfg.UploadsDir = filepath.Join(filepath.Dir(cfg.DatabasePath), "uploads")
	}

	if v, ok := lookupBool("EMAIL_ENABLED"); ok {
		cfg.EmailEnabled = v
	}
	cfg.PublicURL = getenv("PUBLIC_URL", "http://localhost:13000")
	cfg.SiteDomain = os.Getenv("SITE_DOMAIN")
	cfg.SMTPHost = os.Getenv("SMTP_HOST")
	cfg.SMTPPort = getenv("SMTP_PORT", "587")
	cfg.SMTPUsername = os.Getenv("SMTP_USERNAME")
	cfg.SMTPPassword = os.Getenv("SMTP_PASSWORD")
	cfg.SMTPFrom = os.Getenv("SMTP_FROM")
	cfg.SMTPTLSMode = getenv("SMTP_TLS_MODE", "starttls")
	if secs, err := strconv.Atoi(os.Getenv("EMAIL_WORKER_INTERVAL_SECONDS")); err == nil && secs > 0 {
		cfg.EmailWorkerIntervalSeconds = secs
	} else {
		cfg.EmailWorkerIntervalSeconds = 60
	}
	if v := os.Getenv("TRUSTED_PROXIES"); v != "" {
		for _, part := range strings.Split(v, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				cfg.TrustedProxies = append(cfg.TrustedProxies, trimmed)
			}
		}
	}

	return cfg
}

func getenvFloat(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return fallback
	}
	return f
}

// IsProduction reports whether the configured environment is production.
func (c Config) IsProduction() bool {
	return strings.EqualFold(c.Environment, "production")
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func lookupBool(key string) (bool, bool) {
	v := os.Getenv(key)
	if v == "" {
		return false, false
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, false
	}
	return b, true
}
