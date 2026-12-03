package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/config"
)

func TestRunStartsMigratesAndShutsDown(t *testing.T) {
	t.Setenv("PORT", "0")
	t.Setenv("DATABASE_PATH", filepath.Join(t.TempDir(), "meetandeat-test.db"))
	t.Setenv("ENVIRONMENT", "test")

	sig := make(chan os.Signal, 1)

	errCh := make(chan error, 1)
	go func() {
		errCh <- runWithSignals(sig)
	}()

	// Give the listener a moment to enter its serving loop, then send a signal value into
	// the test-controlled channel. This drives the same graceful-shutdown path
	// as OS signal delivery without depending on platform signal semantics.
	time.Sleep(100 * time.Millisecond)
	sig <- os.Interrupt

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runWithSignals returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down within timeout")
	}
}

func TestRunReturnsListenError(t *testing.T) {
	t.Setenv("PORT", "not-a-port")
	t.Setenv("DATABASE_PATH", filepath.Join(t.TempDir(), "meetandeat-test.db"))
	t.Setenv("ENVIRONMENT", "test")

	if err := runWithSignals(make(chan os.Signal)); err == nil {
		t.Fatal("expected invalid listen address to return an error")
	}
}

func TestProductionRequiresSessionSecret(t *testing.T) {
	t.Setenv("PORT", "0")
	t.Setenv("DATABASE_PATH", filepath.Join(t.TempDir(), "meetandeat-test.db"))
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("SESSION_SECRET", "")

	if err := runWithSignals(make(chan os.Signal)); err == nil {
		t.Fatal("expected production startup without SESSION_SECRET to fail")
	}
}

func TestProductionRejectsLocalhostPublicURL(t *testing.T) {
	for _, bad := range []string{
		"http://localhost:13000",
		"https://localhost",
		"http://127.0.0.1:13000",
		"http://example.com", // not https
		"not-a-url",
		"",
	} {
		t.Run(bad, func(t *testing.T) {
			t.Setenv("PORT", "0")
			t.Setenv("DATABASE_PATH", filepath.Join(t.TempDir(), "meetandeat-test.db"))
			t.Setenv("ENVIRONMENT", "production")
			t.Setenv("SESSION_SECRET", "this-is-a-long-enough-session-secret-for-production")
			t.Setenv("PUBLIC_URL", bad)

			err := runWithSignals(make(chan os.Signal))
			if err == nil {
				t.Fatalf("expected production startup with PUBLIC_URL %q to fail", bad)
			}
		})
	}
}

func validProductionConfigForTest() config.Config {
	return config.Config{
		SessionSecret:  "this-is-a-long-enough-session-secret-for-production",
		PublicURL:      "https://meetandeat.example.org",
		SiteDomain:     "meetandeat.example.org",
		TrustedProxies: []string{"172.16.0.0/12"},
		EmailEnabled:   false,
		SMTPPort:       "587",
		SMTPTLSMode:    "starttls",
	}
}

func TestValidateProductionConfigAcceptsEmailDisabled(t *testing.T) {
	if err := validateProductionConfig(validProductionConfigForTest()); err != nil {
		t.Fatalf("valid email-disabled production config rejected: %v", err)
	}
}

func TestValidateProductionConfigAcceptsCompleteSMTPConfig(t *testing.T) {
	cfg := validProductionConfigForTest()
	cfg.EmailEnabled = true
	cfg.SMTPHost = "smtp.example.com"
	cfg.SMTPFrom = "club@example.org"
	if err := validateProductionConfig(cfg); err != nil {
		t.Fatalf("valid email-enabled production config rejected: %v", err)
	}
}

func TestValidateProductionConfigRejectsContradictions(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*config.Config)
	}{
		{"site domain mismatch", func(c *config.Config) { c.SiteDomain = "other.example.org" }},
		{"missing site domain", func(c *config.Config) { c.SiteDomain = "" }},
		{"public url path", func(c *config.Config) { c.PublicURL = "https://meetandeat.example.org/app" }},
		{"public url nonstandard port", func(c *config.Config) { c.PublicURL = "https://meetandeat.example.org:8443" }},
		{"missing trusted proxies", func(c *config.Config) { c.TrustedProxies = nil }},
		{"invalid trusted proxy", func(c *config.Config) { c.TrustedProxies = []string{"not-a-network"} }},
		{"missing smtp host", func(c *config.Config) {
			c.EmailEnabled = true
			c.SMTPHost = ""
			c.SMTPFrom = "club@example.org"
		}},
		{"missing smtp sender", func(c *config.Config) {
			c.EmailEnabled = true
			c.SMTPHost = "smtp.example.com"
			c.SMTPFrom = ""
		}},
		{"invalid smtp port", func(c *config.Config) {
			c.EmailEnabled = true
			c.SMTPHost = "smtp.example.com"
			c.SMTPFrom = "club@example.org"
			c.SMTPPort = "not-a-port"
		}},
		{"invalid smtp tls mode", func(c *config.Config) {
			c.EmailEnabled = true
			c.SMTPHost = "smtp.example.com"
			c.SMTPFrom = "club@example.org"
			c.SMTPTLSMode = "sometimes"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validProductionConfigForTest()
			tt.mutate(&cfg)
			if err := validateProductionConfig(cfg); err == nil {
				t.Fatalf("expected %s to be rejected", tt.name)
			}
		})
	}
}
