package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func createSessionTestUser(t *testing.T, store *Store, email string) User {
	t.Helper()
	user, err := store.CreateUser(context.Background(), email, "hash", "Session User", "member")
	if err != nil {
		t.Fatalf("CreateUser for session test: %v", err)
	}
	return user
}

func TestCreateAndReadSessionRoundTrip(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()
	user := createSessionTestUser(t, store, "roundtrip@example.com")
	expiresAt := time.Date(2026, 3, 4, 5, 6, 7, 123000000, time.UTC)

	session := Session{
		ID:        "session-hash-1",
		UserID:    user.ID,
		CSRFToken: "csrf-token-1",
		ExpiresAt: expiresAt,
		IPAddress: "192.0.2.10",
		UserAgent: "test-agent/1.0",
	}
	if err := store.CreateSession(ctx, session); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	got, err := store.SessionByID(ctx, session.ID)
	if err != nil {
		t.Fatalf("SessionByID: %v", err)
	}
	if got.ID != session.ID {
		t.Errorf("ID = %q, want %q", got.ID, session.ID)
	}
	if got.UserID != user.ID {
		t.Errorf("UserID = %d, want %d", got.UserID, user.ID)
	}
	if got.CSRFToken != session.CSRFToken {
		t.Errorf("CSRFToken = %q, want %q", got.CSRFToken, session.CSRFToken)
	}
	if !got.ExpiresAt.Equal(expiresAt) {
		t.Errorf("ExpiresAt = %v, want %v", got.ExpiresAt, expiresAt)
	}
	if got.CreatedAt.IsZero() {
		t.Error("CreatedAt should be populated by the database default")
	}
	if got.IPAddress != session.IPAddress {
		t.Errorf("IPAddress = %q, want %q", got.IPAddress, session.IPAddress)
	}
	if got.UserAgent != session.UserAgent {
		t.Errorf("UserAgent = %q, want %q", got.UserAgent, session.UserAgent)
	}
}

func TestSessionByIDNotFound(t *testing.T) {
	store := newAuthTestStore(t)

	if _, err := store.SessionByID(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("SessionByID missing error = %v, want ErrNotFound", err)
	}
}

func TestDeleteSession(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()
	user := createSessionTestUser(t, store, "delete@example.com")

	session := Session{
		ID:        "delete-me",
		UserID:    user.ID,
		CSRFToken: "csrf",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	if err := store.CreateSession(ctx, session); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := store.DeleteSession(ctx, session.ID); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := store.SessionByID(ctx, session.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("SessionByID after delete error = %v, want ErrNotFound", err)
	}
	if err := store.DeleteSession(ctx, session.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeleteSession error = %v, want ErrNotFound", err)
	}
}

func TestDeleteSessionsForUser(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()
	userOne := createSessionTestUser(t, store, "one@example.com")
	userTwo := createSessionTestUser(t, store, "two@example.com")
	expiresAt := time.Now().UTC().Add(time.Hour)

	for _, session := range []Session{
		{ID: "user-one-a", UserID: userOne.ID, CSRFToken: "csrf", ExpiresAt: expiresAt},
		{ID: "user-one-b", UserID: userOne.ID, CSRFToken: "csrf", ExpiresAt: expiresAt},
		{ID: "user-two", UserID: userTwo.ID, CSRFToken: "csrf", ExpiresAt: expiresAt},
	} {
		if err := store.CreateSession(ctx, session); err != nil {
			t.Fatalf("CreateSession %s: %v", session.ID, err)
		}
	}

	if err := store.DeleteSessionsForUser(ctx, userOne.ID); err != nil {
		t.Fatalf("DeleteSessionsForUser: %v", err)
	}
	for _, id := range []string{"user-one-a", "user-one-b"} {
		if _, err := store.SessionByID(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("SessionByID(%q) error = %v, want ErrNotFound", id, err)
		}
	}
	if _, err := store.SessionByID(ctx, "user-two"); err != nil {
		t.Errorf("other user's session should remain: %v", err)
	}
}

func TestDeleteExpiredSessions(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()
	user := createSessionTestUser(t, store, "expiry@example.com")
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

	for _, session := range []Session{
		{ID: "expired-before", UserID: user.ID, CSRFToken: "csrf", ExpiresAt: now.Add(-time.Minute)},
		{ID: "expired-at-now", UserID: user.ID, CSRFToken: "csrf", ExpiresAt: now},
		{ID: "still-valid", UserID: user.ID, CSRFToken: "csrf", ExpiresAt: now.Add(time.Minute)},
	} {
		if err := store.CreateSession(ctx, session); err != nil {
			t.Fatalf("CreateSession %s: %v", session.ID, err)
		}
	}

	if err := store.DeleteExpiredSessions(ctx, now); err != nil {
		t.Fatalf("DeleteExpiredSessions: %v", err)
	}
	for _, id := range []string{"expired-before", "expired-at-now"} {
		if _, err := store.SessionByID(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("SessionByID(%q) error = %v, want ErrNotFound", id, err)
		}
	}
	if _, err := store.SessionByID(ctx, "still-valid"); err != nil {
		t.Errorf("unexpired session should remain: %v", err)
	}
}
