package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	// Ensure a clean environment for the defaults test.
	for _, key := range []string{"PORT", "DATABASE_PATH", "ENVIRONMENT", "ENABLE_HSTS", "SHUTDOWN_TIMEOUT_SECONDS", "SESSION_SECRET"} {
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
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("DATABASE_PATH", "/tmp/test.db")
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("SHUTDOWN_TIMEOUT_SECONDS", "30")
	t.Setenv("SESSION_SECRET", "test-secret")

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
