package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func createTestSession(t *testing.T, store *Store, userID int64, suffix string, age time.Duration) string {
	t.Helper()
	id := fmt.Sprintf("session-hash-%s", suffix)
	session := Session{
		ID:        id,
		UserID:    userID,
		CSRFToken: "csrf-" + suffix,
		CreatedAt: time.Now().UTC().Add(-age),
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}
	if err := store.CreateSession(context.Background(), session); err != nil {
		t.Fatalf("create session %s: %v", suffix, err)
	}
	return id
}

func TestEnforceSessionCapKeepsNewest(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()
	user := createSessionTestUser(t, store, "cap@example.com")

	// Twelve sessions, oldest first.
	ids := make([]string, 0, 12)
	for i := 0; i < 12; i++ {
		ids = append(ids, createTestSession(t, store, user.ID, fmt.Sprintf("%02d", i), time.Duration(12-i)*time.Hour))
	}

	if err := store.EnforceSessionCap(ctx, user.ID, 10, time.Now().UTC()); err != nil {
		t.Fatalf("enforce cap: %v", err)
	}

	sessions, err := store.ListSessionsForUser(ctx, user.ID, time.Now().UTC())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(sessions) != 10 {
		t.Fatalf("sessions after cap = %d, want 10", len(sessions))
	}
	remaining := make(map[string]bool, len(sessions))
	for _, s := range sessions {
		remaining[s.ID] = true
	}
	// The two oldest (suffixes 00 and 01) must be gone; the newest survives.
	if remaining[ids[0]] || remaining[ids[1]] {
		t.Fatal("oldest sessions should have been evicted")
	}
	if !remaining[ids[11]] {
		t.Fatal("newest session must survive eviction")
	}
}

func TestEnforceSessionCapIgnoresExpired(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()
	user := createSessionTestUser(t, store, "cap-expired@example.com")

	// Five expired sessions should not consume cap room.
	for i := 0; i < 5; i++ {
		stale := Session{
			ID:        fmt.Sprintf("stale-%d", i),
			UserID:    user.ID,
			CSRFToken: "csrf",
			ExpiresAt: time.Now().UTC().Add(-time.Hour),
		}
		if err := store.CreateSession(ctx, stale); err != nil {
			t.Fatalf("create stale: %v", err)
		}
	}
	for i := 0; i < 10; i++ {
		createTestSession(t, store, user.ID, fmt.Sprintf("active-%02d", i), time.Duration(i)*time.Minute)
	}
	if err := store.EnforceSessionCap(ctx, user.ID, 10, time.Now().UTC()); err != nil {
		t.Fatalf("enforce: %v", err)
	}
	active, err := store.ListSessionsForUser(ctx, user.ID, time.Now().UTC())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(active) != 10 {
		t.Fatalf("active sessions = %d, want all 10 (expired ones must not count)", len(active))
	}
}

func TestDeleteOtherSessionsForUser(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()
	user := createSessionTestUser(t, store, "others@example.com")

	keep := createTestSession(t, store, user.ID, "keep", time.Hour)
	createTestSession(t, store, user.ID, "drop-a", 2*time.Hour)
	createTestSession(t, store, user.ID, "drop-b", 3*time.Hour)

	if err := store.DeleteOtherSessionsForUser(ctx, user.ID, keep); err != nil {
		t.Fatalf("delete others: %v", err)
	}
	sessions, err := store.ListSessionsForUser(ctx, user.ID, time.Now().UTC())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(sessions) != 1 || sessions[0].ID != keep {
		t.Fatalf("only the kept session should remain, got %+v", sessions)
	}
}

func TestDeleteSessionForUserScoped(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()
	owner := createSessionTestUser(t, store, "owner@example.com")
	stranger := createSessionTestUser(t, store, "stranger@example.com")

	id := createTestSession(t, store, owner.ID, "owned", time.Hour)

	// A different user cannot delete it.
	if err := store.DeleteSessionForUser(ctx, stranger.ID, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stranger delete = %v, want ErrNotFound", err)
	}
	if err := store.DeleteSessionForUser(ctx, owner.ID, id); err != nil {
		t.Fatalf("owner delete: %v", err)
	}
	if _, err := store.SessionByID(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session should be gone, lookup = %v", err)
	}
}

func TestListSessionsForUserNewestFirst(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()
	user := createSessionTestUser(t, store, "ordering@example.com")

	createTestSession(t, store, user.ID, "older", 2*time.Hour)
	newest := createTestSession(t, store, user.ID, "newest", time.Hour)

	sessions, err := store.ListSessionsForUser(ctx, user.ID, time.Now().UTC())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(sessions) != 2 || sessions[0].ID != newest {
		t.Fatalf("newest session should sort first, got %+v", sessions)
	}
}
