// Package config loads runtime configuration from environment variables
// with safe local-development defaults.
package config

import (
	"os"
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
	// SessionSecret is the secret material reserved for signing login sessions.
	// Production startup rejects missing or short values. Env: SESSION_SECRET.
	SessionSecret string
	// ShutdownTimeout bounds graceful shutdown of the HTTP server.
	// Env: SHUTDOWN_TIMEOUT_SECONDS (default 10).
	ShutdownTimeout time.Duration
}

// Load reads configuration from the process environment, applying safe
// local-development defaults for anything unset.
func Load() Config {
	env := getenv("ENVIRONMENT", "development")

	cfg := Config{
		Port:            getenv("PORT", "8080"),
		DatabasePath:    getenv("DATABASE_PATH", "./data/meetandeat.db"),
		Environment:     env,
		EnableHSTS:      strings.EqualFold(env, "production"),
		SessionSecret:   os.Getenv("SESSION_SECRET"),
		ShutdownTimeout: 10 * time.Second,
	}

	if v, ok := lookupBool("ENABLE_HSTS"); ok {
		cfg.EnableHSTS = v
	}

	if secs, err := strconv.Atoi(os.Getenv("SHUTDOWN_TIMEOUT_SECONDS")); err == nil && secs > 0 {
		cfg.ShutdownTimeout = time.Duration(secs) * time.Second
	}

	return cfg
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
