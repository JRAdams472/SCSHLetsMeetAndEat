package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func requestFrom(ip string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
	req.RemoteAddr = ip + ":12345"
	return req
}

func TestRateLimiterAllowsUnderLimit(t *testing.T) {
	rl := NewRateLimiter(1, 3)
	handler := rl.Middleware(okHandler())

	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, requestFrom("10.0.0.1"))
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want %d", i+1, rec.Code, http.StatusOK)
		}
	}
}

func TestRateLimiterRejectsOverLimit(t *testing.T) {
	rl := NewRateLimiter(0.0001, 2) // effectively no refill during the test
	handler := rl.Middleware(okHandler())

	// Drain the burst.
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, requestFrom("10.0.0.1"))
		if rec.Code != http.StatusOK {
			t.Fatalf("burst request %d: status = %d, want 200", i+1, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, requestFrom("10.0.0.1"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("over-limit status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if ra := rec.Header().Get("Retry-After"); ra == "" {
		t.Error("Retry-After header should be set on 429 responses")
	}
}

func TestRateLimiterIndependentPerIP(t *testing.T) {
	rl := NewRateLimiter(0.0001, 1)
	handler := rl.Middleware(okHandler())

	// First IP consumes its only token.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, requestFrom("10.0.0.1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("first IP first request: status = %d, want 200", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, requestFrom("10.0.0.1"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("first IP second request: status = %d, want 429", rec.Code)
	}

	// A different IP is unaffected.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, requestFrom("10.0.0.2"))
	if rec.Code != http.StatusOK {
		t.Fatalf("second IP first request: status = %d, want 200", rec.Code)
	}
}

func TestRateLimiterRefills(t *testing.T) {
	rl := NewRateLimiter(10, 1) // 10 tokens/sec, burst 1

	current := time.Now()
	rl.now = func() time.Time { return current }

	if !rl.allow("10.0.0.1") {
		t.Fatal("first request should be allowed")
	}
	if rl.allow("10.0.0.1") {
		t.Fatal("immediate second request should be rejected")
	}

	// Advance time past a full refill.
	current = current.Add(500 * time.Millisecond)
	if !rl.allow("10.0.0.1") {
		t.Fatal("request after refill interval should be allowed")
	}
}

func TestRateLimiterInvalidParamsDefaulted(t *testing.T) {
	rl := NewRateLimiter(0, 0)
	if rl.rate != 1 || rl.burst != 1 {
		t.Errorf("rate/burst = %v/%v, want 1/1 for invalid input", rl.rate, rl.burst)
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.10:5050"
	if got := clientIP(req); got != "192.168.1.10" {
		t.Errorf("clientIP = %q, want 192.168.1.10", got)
	}

	// Malformed RemoteAddr (no port) falls back to the raw value.
	req.RemoteAddr = "192.168.1.10"
	if got := clientIP(req); got != "192.168.1.10" {
		t.Errorf("clientIP with no port = %q, want 192.168.1.10", got)
	}
}
