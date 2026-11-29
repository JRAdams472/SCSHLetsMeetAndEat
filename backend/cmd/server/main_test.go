package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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
