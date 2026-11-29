package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func createSignupTestEvent(t *testing.T, store *Store, capacity int) Event {
	t.Helper()
	event, err := store.CreateEvent(context.Background(), EventInput{
		Title:     "Signup Test Dinner",
		EventDate: "2099-03-15",
		Capacity:  capacity,
		Published: true,
	})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	return event
}

func createSignupTestUser(t *testing.T, store *Store, email string) int64 {
	t.Helper()
	result, err := store.DB().Exec(
		"INSERT INTO users (email, password_hash, display_name, role) VALUES (?, 'hash', ?, 'member')",
		email, email,
	)
	if err != nil {
		t.Fatalf("inserting user: %v", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("reading user id: %v", err)
	}
	return id
}

func TestCreateSignupCapacityNotExceeded(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 5)

	for i, partySize := range []int{3, 2} {
		signup, err := store.CreateSignup(ctx, SignupInput{
			EventID:   event.ID,
			GuestName: fmt.Sprintf("Guest %d", i+1),
			PartySize: partySize,
		})
		if err != nil {
			t.Fatalf("CreateSignup party size %d: %v", partySize, err)
		}
		if signup.Status != "confirmed" {
			t.Errorf("Status = %q, want confirmed", signup.Status)
		}
	}

	storedEvent, err := store.GetEvent(ctx, event.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if storedEvent.SignupCount != 5 {
		t.Errorf("SignupCount = %d, want 5", storedEvent.SignupCount)
	}

	_, err = store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		GuestName: "One Too Many",
		PartySize: 1,
	})
	if !errors.Is(err, ErrCapacityExceeded) {
		t.Errorf("CreateSignup beyond capacity error = %v, want ErrCapacityExceeded", err)
	}
}

func TestCreateSignupRejectsPartySizeFive(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)

	_, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		GuestName: "Too Large",
		PartySize: 5,
	})
	if err == nil {
		t.Fatal("expected party size 5 to be rejected")
	}

	signups, listErr := store.ListSignupsForEvent(ctx, event.ID)
	if listErr != nil {
		t.Fatalf("ListSignupsForEvent: %v", listErr)
	}
	if len(signups) != 0 {
		t.Errorf("len(signups) = %d, want 0 after validation failure", len(signups))
	}
}

func TestCreateSignupRejectsDuplicateActiveSignup(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)
	userID := createSignupTestUser(t, store, "member@example.com")

	if _, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		UserID:    &userID,
		PartySize: 1,
	}); err != nil {
		t.Fatalf("first CreateSignup: %v", err)
	}

	_, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		UserID:    &userID,
		PartySize: 1,
	})
	if !errors.Is(err, ErrDuplicateSignup) {
		t.Errorf("duplicate CreateSignup error = %v, want ErrDuplicateSignup", err)
	}
}

func TestCancelledSignupAllowsReSignup(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)
	userID := createSignupTestUser(t, store, "again@example.com")

	first, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		UserID:    &userID,
		PartySize: 1,
	})
	if err != nil {
		t.Fatalf("first CreateSignup: %v", err)
	}
	if _, err := store.CancelSignup(ctx, first.ID); err != nil {
		t.Fatalf("CancelSignup: %v", err)
	}

	second, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		UserID:    &userID,
		PartySize: 2,
	})
	if err != nil {
		t.Fatalf("CreateSignup after cancellation: %v", err)
	}
	if second.ID == first.ID {
		t.Error("re-signup should create a new row")
	}

	signups, err := store.ListSignupsForEvent(ctx, event.ID)
	if err != nil {
		t.Fatalf("ListSignupsForEvent: %v", err)
	}
	if len(signups) != 2 {
		t.Fatalf("len(signups) = %d, want 2", len(signups))
	}
	if signups[0].Status != "cancelled" || signups[1].Status != "confirmed" {
		t.Errorf("signup statuses = %q, %q; want cancelled, confirmed", signups[0].Status, signups[1].Status)
	}
}

func TestAnonymousGuestSignup(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)

	signup, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		GuestName: "Anonymous Guest",
		PartySize: 2,
		Notes:     "Vegetarian",
	})
	if err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}
	if signup.UserID != nil {
		t.Errorf("UserID = %v, want nil", *signup.UserID)
	}
	if signup.GuestName != "Anonymous Guest" {
		t.Errorf("GuestName = %q, want %q", signup.GuestName, "Anonymous Guest")
	}
	if signup.PartySize != 2 || signup.Status != "confirmed" || signup.Notes != "Vegetarian" {
		t.Errorf("signup mismatch: %+v", signup)
	}
	if signup.CreatedAt.IsZero() || signup.UpdatedAt.IsZero() {
		t.Error("created/updated timestamps should not be zero")
	}

	_, err = store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		PartySize: 1,
	})
	if err == nil {
		t.Error("expected signup without user_id or guest_name to be rejected")
	}
}

func TestCancelSignup(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)

	signup, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		GuestName: "Cancel Me",
		PartySize: 1,
	})
	if err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}

	cancelled, err := store.CancelSignup(ctx, signup.ID)
	if err != nil {
		t.Fatalf("CancelSignup: %v", err)
	}
	if cancelled.Status != "cancelled" {
		t.Errorf("Status = %q, want cancelled", cancelled.Status)
	}

	stored, err := store.GetSignup(ctx, signup.ID)
	if err != nil {
		t.Fatalf("GetSignup: %v", err)
	}
	if stored.Status != "cancelled" {
		t.Errorf("stored Status = %q, want cancelled", stored.Status)
	}

	if _, err := store.CancelSignup(ctx, 9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("CancelSignup missing error = %v, want ErrNotFound", err)
	}
	if _, err := store.GetSignup(ctx, 9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetSignup missing error = %v, want ErrNotFound", err)
	}
}
