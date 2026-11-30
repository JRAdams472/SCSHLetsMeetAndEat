package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestBcryptSemaphoreRejectsWhenSaturated proves finding F7's bound: when
// every bcrypt slot is occupied, sign-in rejects fast with 503 instead of
// queueing more CPU-heavy work. The store is nil because the rejection must
// happen before any store or hashing work is touched.
func TestBcryptSemaphoreRejectsWhenSaturated(t *testing.T) {
	app := New(nil, false)
	// Saturate every slot.
	for i := 0; i < cap(app.bcryptSem); i++ {
		if !app.bcryptAcquire() {
			t.Fatalf("slot %d should have been acquirable", i)
		}
	}
	if app.bcryptAcquire() {
		t.Fatal("semaphore should be saturated")
	}

	body := strings.NewReader(`{"email":"a@example.com","password":"whatever-here"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "token")
	req.AddCookie(&http.Cookie{Name: "meetandeat_precsrf", Value: "token"})
	rec := httptest.NewRecorder()

	app.login(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("503 should carry Retry-After")
	}
	if !strings.Contains(rec.Body.String(), "service_busy") {
		t.Fatalf("body should carry service_busy, got %s", rec.Body.String())
	}
}

// TestLoginThrottleStateMachine exercises the throttle's timing rules with a
// controlled clock: window expiry resets the count, and throttled attempts
// do not extend the victim's wait.
func TestLoginThrottleStateMachine(t *testing.T) {
	lt := newLoginThrottle()
	now := time.Now()
	lt.now = func() time.Time { return now }

	email := "victim@example.com"
	for i := 0; i < loginThrottleMaxFailures; i++ {
		lt.recordFailure(email)
	}
	if wait, throttled := lt.tooSoon(email); !throttled || wait <= 0 {
		t.Fatalf("should be throttled after %d failures", loginThrottleMaxFailures)
	}

	// Once the gap has passed, an attempt may proceed — but it is still a
	// single attempt, not a reset.
	now = now.Add(loginThrottleGap + time.Second)
	if _, throttled := lt.tooSoon(email); throttled {
		t.Fatal("attempt after the gap should be allowed through")
	}

	// A success clears the slate entirely.
	lt.recordSuccess(email)
	if _, throttled := lt.tooSoon(email); throttled {
		t.Fatal("successful sign-in should clear throttling")
	}

	// Window expiry resets the count: failures older than the window no
	// longer count.
	for i := 0; i < loginThrottleMaxFailures; i++ {
		lt.recordFailure(email)
	}
	now = now.Add(loginThrottleWindow + time.Minute)
	if _, throttled := lt.tooSoon(email); throttled {
		t.Fatal("expired window should no longer throttle")
	}
}

// TestLoginThrottleMemoryBounded proves the tracker cannot grow without
// bound when an attacker sprays distinct addresses.
func TestLoginThrottleMemoryBounded(t *testing.T) {
	lt := newLoginThrottle()
	now := time.Now()
	lt.now = func() time.Time { return now }

	for i := 0; i < loginThrottleMaxRecords+500; i++ {
		lt.recordFailure(strconv.Itoa(i) + "@example.com")
	}
	lt.mu.Lock()
	size := len(lt.records)
	lt.mu.Unlock()
	if size > loginThrottleMaxRecords {
		t.Fatalf("records = %d, exceeds cap %d", size, loginThrottleMaxRecords)
	}
}
