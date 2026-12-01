package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAPIRateLimitsAuthAndMutationRoutes(t *testing.T) {
	called := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		w.WriteHeader(http.StatusNoContent)
	})
	handler := APIRateLimits(NewRateLimiter(0.01, 1), NewRateLimiter(0.01, 1))(next)

	// First auth request consumes the single burst token; second is throttled.
	for i, want := range []int{http.StatusNoContent, http.StatusTooManyRequests} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "192.0.2.10:1234"
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("auth request %d status = %d, want %d", i, rec.Code, want)
		}
	}

	// Another IP still has its own bucket.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "192.0.2.11:1234"
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Errorf("different client IP status = %d, want %d", rec.Code, http.StatusNoContent)
	}

	// API mutations use the mutation bucket.
	for i, want := range []int{http.StatusNoContent, http.StatusTooManyRequests} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/events/1/signups", nil)
		req.RemoteAddr = "192.0.2.12:1234"
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("mutation request %d status = %d, want %d", i, rec.Code, want)
		}
	}

	if called != 3 {
		t.Errorf("next called %d times, want 3 successful requests", called)
	}
}

func TestAPIRateLimitsAllowsSafeAndNonAPIRoutes(t *testing.T) {
	called := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called++ })
	handler := APIRateLimits(NewRateLimiter(0.01, 1), NewRateLimiter(0.01, 1))(next)
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/v1/events", nil),
		httptest.NewRequest(http.MethodGet, "/api/v1/events", nil),
		httptest.NewRequest(http.MethodPost, "/not-api", nil),
		httptest.NewRequest(http.MethodPost, "/not-api", nil),
	} {
		req.RemoteAddr = "192.0.2.20:1234"
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
	if called != 4 {
		t.Errorf("next called %d times, want 4", called)
	}
}

func TestAPIRateLimitsNilLimitersAllowRequests(t *testing.T) {
	called := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called++ })
	handler := APIRateLimits(nil, nil)(next)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "192.0.2.30:1234"
	handler.ServeHTTP(httptest.NewRecorder(), req)
	if called != 1 {
		t.Errorf("next called %d times, want 1", called)
	}
}

func TestAPIRateLimitRetryAfterHeader(t *testing.T) {
	now := time.Now()
	authLimiter := NewRateLimiter(0.01, 1)
	authLimiter.now = func() time.Time { return now }
	handler := APIRateLimits(authLimiter, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "192.0.2.40:1234"
		handler.ServeHTTP(rec, req)
		if i == 1 {
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("status = %d, want 429", rec.Code)
			}
			if rec.Header().Get("Retry-After") != "1" {
				t.Errorf("Retry-After = %q, want 1", rec.Header().Get("Retry-After"))
			}
		}
	}
}

func TestAPIRateLimitsRoutineAuthReadsUseNoStrictBucket(t *testing.T) {
	called := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called++ })
	// Both limiters nearly frozen: if a request lands in either bucket more
	// than once it is throttled.
	handler := APIRateLimits(NewRateLimiter(0.0001, 1), NewRateLimiter(0.0001, 1))(next)

	// Routine authenticated reads must never be throttled at all: every page
	// render fetches /auth/me, so members would hit password-guessing limits
	// just by browsing.
	for i := 0; i < 5; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
		req.RemoteAddr = "192.0.2.50:1234"
		handler.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("GET /auth/me request %d was throttled", i)
		}
	}

	// Credential-bearing endpoints still hit the strict bucket.
	for i, want := range []int{0, http.StatusTooManyRequests} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password", nil)
		req.RemoteAddr = "192.0.2.51:1234"
		handler.ServeHTTP(rec, req)
		if i == 1 && rec.Code != want {
			t.Fatalf("forgot-password request %d status = %d, want %d", i, rec.Code, want)
		}
	}

	// Non-credential auth mutations (sign-out everywhere, passkey removal)
	// use the moderate mutation bucket, not the strict one.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sign-out-everywhere", nil)
	req.RemoteAddr = "192.0.2.52:1234"
	handler.ServeHTTP(rec, req)
	if rec.Code == http.StatusTooManyRequests {
		// First use of the mutation bucket for this IP must pass.
		t.Fatal("first mutation-bucket request was throttled")
	}
}
