package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	// Ensure a clean environment for the defaults test.
	for _, key := range []string{"PORT", "DATABASE_PATH", "ENVIRONMENT", "ENABLE_HSTS", "SHUTDOWN_TIMEOUT_SECONDS", "SESSION_SECRET", "BOOTSTRAP_ADMIN_EMAIL", "RATE_LIMIT_GLOBAL_RPS", "RATE_LIMIT_GLOBAL_BURST", "RATE_LIMIT_AUTH_RPS", "RATE_LIMIT_AUTH_BURST", "RATE_LIMIT_MUTATION_RPS", "RATE_LIMIT_MUTATION_BURST"} {
		t.Setenv(key, "")
	}

	cfg := Load()

	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want %q", cfg.Port, "8080")
	}
	if cfg.DatabasePath != "./data/meetandeat.db" {
		t.Errorf("DatabasePath = %q, want %q", cfg.DatabasePath, "./data/meetandeat.db")
	}
	if cfg.Environment != "development" {
		t.Errorf("Environment = %q, want %q", cfg.Environment, "development")
	}
	if cfg.EnableHSTS {
		t.Error("EnableHSTS should default to false in development")
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v, want 10s", cfg.ShutdownTimeout)
	}
	if cfg.IsProduction() {
		t.Error("IsProduction should be false in development")
	}
	if cfg.RateLimitGlobalRPS != 20 || cfg.RateLimitGlobalBurst != 40 {
		t.Errorf("global rate limit = %v/%v, want 20/40", cfg.RateLimitGlobalRPS, cfg.RateLimitGlobalBurst)
	}
	if cfg.RateLimitAuthRPS != 0.1 || cfg.RateLimitAuthBurst != 5 {
		t.Errorf("auth rate limit = %v/%v, want 0.1/5", cfg.RateLimitAuthRPS, cfg.RateLimitAuthBurst)
	}
	if cfg.RateLimitMutationRPS != 1 || cfg.RateLimitMutationBurst != 10 {
		t.Errorf("mutation rate limit = %v/%v, want 1/10", cfg.RateLimitMutationRPS, cfg.RateLimitMutationBurst)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("DATABASE_PATH", "/tmp/test.db")
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("SHUTDOWN_TIMEOUT_SECONDS", "30")
	t.Setenv("SESSION_SECRET", "test-secret")
	t.Setenv("BOOTSTRAP_ADMIN_EMAIL", "admin@example.com")

	cfg := Load()

	if cfg.Port != "9090" {
		t.Errorf("Port = %q, want %q", cfg.Port, "9090")
	}
	if cfg.DatabasePath != "/tmp/test.db" {
		t.Errorf("DatabasePath = %q, want %q", cfg.DatabasePath, "/tmp/test.db")
	}
	if cfg.Environment != "production" {
		t.Errorf("Environment = %q, want %q", cfg.Environment, "production")
	}
	if !cfg.EnableHSTS {
		t.Error("EnableHSTS should default to true in production")
	}
	if !cfg.IsProduction() {
		t.Error("IsProduction should be true in production")
	}
	if cfg.SessionSecret != "test-secret" {
		t.Errorf("SessionSecret = %q, want %q", cfg.SessionSecret, "test-secret")
	}
	if cfg.BootstrapAdminEmail != "admin@example.com" {
		t.Errorf("BootstrapAdminEmail = %q, want admin@example.com", cfg.BootstrapAdminEmail)
	}
	if cfg.ShutdownTimeout != 30*time.Second {
		t.Errorf("ShutdownTimeout = %v, want 30s", cfg.ShutdownTimeout)
	}
}

func TestEnableHSTSExplicitOverride(t *testing.T) {
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("ENABLE_HSTS", "true")
	if !Load().EnableHSTS {
		t.Error("ENABLE_HSTS=true should force HSTS on in development")
	}

	t.Setenv("ENABLE_HSTS", "false")
	if Load().EnableHSTS {
		t.Error("ENABLE_HSTS=false should force HSTS off")
	}

	t.Setenv("ENVIRONMENT", "production")
	if Load().EnableHSTS {
		t.Error("ENABLE_HSTS=false should override the production default")
	}
}

func TestInvalidShutdownTimeoutIgnored(t *testing.T) {
	t.Setenv("SHUTDOWN_TIMEOUT_SECONDS", "not-a-number")
	if got := Load().ShutdownTimeout; got != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v, want default 10s for invalid input", got)
	}

	t.Setenv("SHUTDOWN_TIMEOUT_SECONDS", "-5")
	if got := Load().ShutdownTimeout; got != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v, want default 10s for negative input", got)
	}
}

func TestInvalidEnableHSTSIgnored(t *testing.T) {
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("ENABLE_HSTS", "bogus")
	if !Load().EnableHSTS {
		t.Error("invalid ENABLE_HSTS should fall back to the environment default (true in production)")
	}
}

func TestRateLimitOverrides(t *testing.T) {
	t.Setenv("RATE_LIMIT_GLOBAL_RPS", "50")
	t.Setenv("RATE_LIMIT_GLOBAL_BURST", "100")
	t.Setenv("RATE_LIMIT_AUTH_RPS", "2")
	t.Setenv("RATE_LIMIT_AUTH_BURST", "20")
	t.Setenv("RATE_LIMIT_MUTATION_RPS", "5")
	t.Setenv("RATE_LIMIT_MUTATION_BURST", "50")

	cfg := Load()
	if cfg.RateLimitGlobalRPS != 50 || cfg.RateLimitGlobalBurst != 100 {
		t.Errorf("global rate limit = %v/%v, want 50/100", cfg.RateLimitGlobalRPS, cfg.RateLimitGlobalBurst)
	}
	if cfg.RateLimitAuthRPS != 2 || cfg.RateLimitAuthBurst != 20 {
		t.Errorf("auth rate limit = %v/%v, want 2/20", cfg.RateLimitAuthRPS, cfg.RateLimitAuthBurst)
	}
	if cfg.RateLimitMutationRPS != 5 || cfg.RateLimitMutationBurst != 50 {
		t.Errorf("mutation rate limit = %v/%v, want 5/50", cfg.RateLimitMutationRPS, cfg.RateLimitMutationBurst)
	}
}

func TestInvalidRateLimitsIgnored(t *testing.T) {
	for _, key := range []string{"RATE_LIMIT_GLOBAL_RPS", "RATE_LIMIT_GLOBAL_BURST", "RATE_LIMIT_AUTH_RPS", "RATE_LIMIT_AUTH_BURST", "RATE_LIMIT_MUTATION_RPS", "RATE_LIMIT_MUTATION_BURST"} {
		t.Setenv(key, "not-a-number")
	}
	cfg := Load()
	if cfg.RateLimitGlobalRPS != 20 || cfg.RateLimitAuthRPS != 0.1 || cfg.RateLimitMutationRPS != 1 {
		t.Error("non-numeric rate limits should fall back to defaults")
	}

	for _, key := range []string{"RATE_LIMIT_GLOBAL_RPS", "RATE_LIMIT_AUTH_RPS", "RATE_LIMIT_MUTATION_RPS"} {
		t.Setenv(key, "-3")
	}
	cfg = Load()
	if cfg.RateLimitGlobalRPS != 20 || cfg.RateLimitAuthRPS != 0.1 || cfg.RateLimitMutationRPS != 1 {
		t.Error("negative rate limits should fall back to defaults")
	}
}
