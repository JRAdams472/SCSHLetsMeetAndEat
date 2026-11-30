package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/auth"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

// --- Per-account login throttling (security megaplan phase 3) ---

func TestLoginThrottleEngagesAfterRepeatedFailures(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.mustRegister("throttle-target@example.com", "Target")
	h.verifyEmailForTest("throttle-target@example.com")

	// Five wrong-password attempts are ordinary failures.
	for i := 0; i < 5; i++ {
		attempt := h.client()
		response, _ := attempt.login("throttle-target@example.com", "wrong password here")
		requireStatus(t, response, http.StatusUnauthorized)
	}

	// The next attempt is throttled even when the password is correct — the
	// point is bounding guessing speed against the account, not punishing
	// one mistyped password.
	throttled := h.client()
	response, _ := throttled.login("throttle-target@example.com", testPassword)
	requireStatus(t, response, http.StatusTooManyRequests)
	if code := errorCode(t, response); code != "too_many_attempts" {
		t.Fatalf("code = %q, want too_many_attempts", code)
	}
	if response.Header.Get("Retry-After") == "" {
		t.Fatal("throttled response should carry Retry-After")
	}
}

func TestLoginThrottleDoesNotEngageBelowThreshold(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.mustRegister("below-threshold@example.com", "Below")
	h.verifyEmailForTest("below-threshold@example.com")

	for i := 0; i < 4; i++ {
		attempt := h.client()
		response, _ := attempt.login("below-threshold@example.com", "wrong password here")
		requireStatus(t, response, http.StatusUnauthorized)
	}

	// Four failures are under the threshold: the correct password still
	// signs straight in.
	good := h.client()
	response, _ := good.login("below-threshold@example.com", testPassword)
	requireStatus(t, response, http.StatusOK)
}

func TestSuccessfulLoginClearsThrottle(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.mustRegister("clears-throttle@example.com", "Clears")
	h.verifyEmailForTest("clears-throttle@example.com")

	// Four failures, a success, then four more failures — the count must
	// restart at zero after the success, so the fifth failure in the second
	// batch is still an ordinary 401 rather than a throttle.
	for i := 0; i < 4; i++ {
		attempt := h.client()
		attempt.login("clears-throttle@example.com", "wrong password here")
	}
	good := h.client()
	response, _ := good.login("clears-throttle@example.com", testPassword)
	requireStatus(t, response, http.StatusOK)

	for i := 0; i < 4; i++ {
		attempt := h.client()
		response, _ := attempt.login("clears-throttle@example.com", "wrong password here")
		requireStatus(t, response, http.StatusUnauthorized)
	}
	fifth := h.client()
	response, _ = fifth.login("clears-throttle@example.com", "wrong password here")
	requireStatus(t, response, http.StatusUnauthorized)
}

// --- Session cap, inventory, sign-out-everywhere (finding F15) ---

// signInVerifiedUser creates a verified account WITHOUT signing in, so tests
// control exactly which sessions exist. (mustRegister logs in as part of its
// convenience flow, which would add a stray session to inventory counts.)
func signInVerifiedUser(t *testing.T, h *harness, email, name string) {
	t.Helper()
	c := h.client()
	response, _ := c.register(email, testPassword, name)
	requireStatus(t, response, http.StatusCreated)
	h.verifyEmailForTest(email)
}

func TestSessionCapEvictsOldestSessions(t *testing.T) {
	h := newHarness(t)
	signInVerifiedUser(t, h, "many-sessions@example.com", "Many")

	// Sign in twelve times from separate browsers — two over the cap of ten.
	var firstSessionClient, lastSessionClient *testClient
	for i := 0; i < 12; i++ {
		c := h.client()
		response, _ := c.login("many-sessions@example.com", testPassword)
		requireStatus(t, response, http.StatusOK)
		if i == 0 {
			firstSessionClient = c
		}
		lastSessionClient = c
	}

	user, err := h.store.UserByEmail(context.Background(), "many-sessions@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	sessions, err := h.store.ListSessionsForUser(context.Background(), user.ID, time.Now().UTC())
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 10 {
		t.Fatalf("active sessions = %d, want exactly 10 after cap eviction", len(sessions))
	}

	// The oldest session is the one evicted; the newest is never refused.
	meResponse := firstSessionClient.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, meResponse, http.StatusUnauthorized)
	stillValid := lastSessionClient.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, stillValid, http.StatusOK)
}

func TestSessionInventoryShowsCurrentAndOthers(t *testing.T) {
	h := newHarness(t)
	signInVerifiedUser(t, h, "inventory@example.com", "Inventory")

	first := h.client()
	response, _ := first.login("inventory@example.com", testPassword)
	requireStatus(t, response, http.StatusOK)
	second := h.client()
	response, _ = second.login("inventory@example.com", testPassword)
	requireStatus(t, response, http.StatusOK)

	listResponse := first.doJSON(http.MethodGet, "/api/v1/auth/sessions", nil, true)
	requireStatus(t, listResponse, http.StatusOK)
	var body struct {
		Sessions []struct {
			ID      string `json:"id"`
			Current bool   `json:"current"`
		} `json:"sessions"`
	}
	listResponse.decode(t, &body)
	if len(body.Sessions) != 2 {
		t.Fatalf("inventory size = %d, want 2", len(body.Sessions))
	}
	currentCount := 0
	for _, session := range body.Sessions {
		if session.Current {
			currentCount++
		}
	}
	if currentCount != 1 {
		t.Fatalf("exactly one session should be marked current, got %d", currentCount)
	}
}

func TestSignOutEverywhereKeepsOnlyCurrentSession(t *testing.T) {
	h := newHarness(t)
	signInVerifiedUser(t, h, "signout-all@example.com", "Signout")

	first := h.client()
	first.login("signout-all@example.com", testPassword)
	second := h.client()
	second.login("signout-all@example.com", testPassword)

	response := second.doJSON(http.MethodPost, "/api/v1/auth/sign-out-everywhere", map[string]string{}, true)
	requireStatus(t, response, http.StatusOK)

	// The first browser is signed out; the one that asked survives.
	requireStatus(t, first.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false), http.StatusUnauthorized)
	requireStatus(t, second.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false), http.StatusOK)
}

func TestDeleteSessionRevokesOnlyOwnedSessions(t *testing.T) {
	h := newHarness(t)
	signInVerifiedUser(t, h, "owner-a@example.com", "Owner A")
	signInVerifiedUser(t, h, "owner-b@example.com", "Owner B")

	a := h.client()
	a.login("owner-a@example.com", testPassword)
	b := h.client()
	b.login("owner-b@example.com", testPassword)

	// B's session id is visible in B's own inventory.
	bList := b.doJSON(http.MethodGet, "/api/v1/auth/sessions", nil, true)
	requireStatus(t, bList, http.StatusOK)
	var body struct {
		Sessions []struct {
			ID string `json:"id"`
		} `json:"sessions"`
	}
	bList.decode(t, &body)
	if len(body.Sessions) != 1 {
		t.Fatalf("B inventory size = %d, want 1", len(body.Sessions))
	}
	bSessionID := body.Sessions[0].ID

	// A cannot end B's session — the delete is scoped to the caller's own
	// sessions, so the id simply does not exist from A's perspective.
	denied := a.doJSON(http.MethodDelete, "/api/v1/auth/sessions/"+bSessionID, nil, true)
	requireStatus(t, denied, http.StatusNotFound)
	requireStatus(t, b.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false), http.StatusOK)

	// B can end its own session.
	allowed := b.doJSON(http.MethodDelete, "/api/v1/auth/sessions/"+bSessionID, nil, true)
	requireStatus(t, allowed, http.StatusOK)
	requireStatus(t, b.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false), http.StatusUnauthorized)
}

func TestSessionInventoryRequiresSignIn(t *testing.T) {
	h := newHarness(t)
	anonymous := h.client()
	requireStatus(t, anonymous.doJSON(http.MethodGet, "/api/v1/auth/sessions", nil, false), http.StatusUnauthorized)
	requireStatus(t, anonymous.doJSON(http.MethodPost, "/api/v1/auth/sign-out-everywhere", map[string]string{}, false), http.StatusUnauthorized)
}

// --- Expired-session hygiene ---

func TestExpiredSessionsAbsentFromInventory(t *testing.T) {
	h := newHarness(t)
	signInVerifiedUser(t, h, "expiry-check@example.com", "Expiry")

	c := h.client()
	c.login("expiry-check@example.com", testPassword)

	// Push the session's expiry into the past through the store, as if its
	// lifetime had run out.
	user, err := h.store.UserByEmail(context.Background(), "expiry-check@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	sessions, err := h.store.ListSessionsForUser(context.Background(), user.ID, time.Now().UTC())
	if err != nil || len(sessions) != 1 {
		t.Fatalf("expected one active session, got %d (%v)", len(sessions), err)
	}

	stale := store.Session{
		ID:        auth.TokenHash("stale-expired-token"),
		UserID:    user.ID,
		CSRFToken: "stale-csrf",
		ExpiresAt: time.Now().UTC().Add(-time.Hour),
	}
	if err := h.store.CreateSession(context.Background(), stale); err != nil {
		t.Fatalf("create stale session: %v", err)
	}

	active, err := h.store.ListSessionsForUser(context.Background(), user.ID, time.Now().UTC())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(active) != 1 {
		t.Fatalf("expired sessions must not appear in inventory, got %d entries", len(active))
	}
}
