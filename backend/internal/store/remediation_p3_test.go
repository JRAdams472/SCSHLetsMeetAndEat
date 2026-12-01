package store

import (
	"context"
	"testing"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/sitetime"
)

// createEventOnDate builds a published event on an exact date.
func createEventOnDate(t *testing.T, store *Store, date string) Event {
	t.Helper()
	event, err := store.CreateEvent(context.Background(), EventInput{
		Title:     "Timezone Test Dinner",
		EventDate: date,
		Capacity:  10,
		Published: true,
	})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	return event
}

func TestSignupCutoffUsesPacificDate(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	today := sitetime.TodayString(time.Now().UTC())

	// An event dated today in Pacific is still open even though UTC may
	// already be tomorrow — this is the "event is still happening locally"
	// case.
	event := createEventOnDate(t, store, today)
	if _, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		GuestName: "Pacific Guest",
		PartySize: 1,
	}); err != nil {
		t.Fatalf("same-day Pacific event should be open, got %v", err)
	}
}

func TestSignupCutoffClosedForYesterdayPacific(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	yesterday := time.Now().In(sitetime.Location).AddDate(0, 0, -1).Format("2006-01-02")

	event := createEventOnDate(t, store, yesterday)
	if _, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		GuestName: "Late Guest",
		PartySize: 1,
	}); err == nil {
		t.Fatal("yesterday's event must be closed to signups")
	}
}

func TestSignupRemindersAreAtomic(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)
	userID := createSignupTestUser(t, store, "atomic@example.com")

	when := time.Now().UTC().Add(24 * time.Hour)
	signup, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		UserID:    &userID,
		PartySize: 2,
		Reminders: []EmailJobInput{
			{ToAddress: "atomic@example.com", Subject: "one", Body: "first", ScheduledAt: when},
			{ToAddress: "atomic@example.com", Subject: "two", Body: "second", ScheduledAt: when},
		},
	})
	if err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}

	jobs, err := store.ListEmailJobs(ctx, "pending", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs: %v", err)
	}
	var mine []EmailJob
	for _, job := range jobs {
		if job.SignupID != nil && *job.SignupID == signup.ID {
			mine = append(mine, job)
		}
	}
	if len(mine) != 2 {
		t.Fatalf("expected 2 reminder jobs, got %d", len(mine))
	}
	for _, job := range mine {
		if job.EventID == nil || *job.EventID != event.ID {
			t.Fatal("event id should be filled in automatically")
		}
	}
}

func TestSignupReminderValidationFailureAbortsSignup(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)
	userID := createSignupTestUser(t, store, "atomic2@example.com")

	// An invalid reminder job (empty subject fails validation) must abort
	// the whole transaction — no half-created signup without its reminders.
	_, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		UserID:    &userID,
		PartySize: 1,
		Reminders: []EmailJobInput{
			{ToAddress: "atomic2@example.com", Subject: "", Body: "broken", ScheduledAt: time.Now().UTC()},
		},
	})
	if err == nil {
		t.Fatal("expected validation failure")
	}
	signups, lerr := store.ListSignupsForEvent(ctx, event.ID)
	if lerr != nil {
		t.Fatalf("ListSignupsForEvent: %v", lerr)
	}
	if len(signups) != 0 {
		t.Fatalf("signup should not exist after aborted transaction, got %d", len(signups))
	}
}

func TestReconcileEventReminders(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)
	userID := createSignupTestUser(t, store, "reconcile@example.com")

	signup, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		UserID:    &userID,
		PartySize: 1,
		Reminders: []EmailJobInput{
			{ToAddress: "reconcile@example.com", Subject: "old copy", Body: "old schedule", ScheduledAt: time.Now().UTC().Add(time.Hour)},
		},
	})
	if err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}

	// The event edit produces a freshly computed set: old job gone, new job present.
	newWhen := time.Now().UTC().Add(48 * time.Hour)
	err = store.ReconcileEventReminders(ctx, event.ID, []EmailJobInput{
		{EventID: &event.ID, SignupID: &signup.ID, ToAddress: "reconcile@example.com", Subject: "new copy", Body: "new schedule", ScheduledAt: newWhen},
	})
	if err != nil {
		t.Fatalf("ReconcileEventReminders: %v", err)
	}

	jobs, err := store.ListEmailJobs(ctx, "pending", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs: %v", err)
	}
	var mine []EmailJob
	for _, job := range jobs {
		if job.SignupID != nil && *job.SignupID == signup.ID {
			mine = append(mine, job)
		}
	}
	if len(mine) != 1 {
		t.Fatalf("expected exactly 1 reconciled job, got %d", len(mine))
	}
	if mine[0].Subject != "new copy" {
		t.Fatalf("subject = %q, want reconciled copy", mine[0].Subject)
	}
}

func TestDeleteStaleReminderJobs(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	yesterday := time.Now().In(sitetime.Location).AddDate(0, 0, -1).Format("2006-01-02")
	tomorrow := time.Now().In(sitetime.Location).AddDate(0, 0, 1).Format("2006-01-02")

	pastEvent := createEventOnDate(t, store, yesterday)
	futureEvent := createEventOnDate(t, store, tomorrow)

	stale := EmailJobInput{EventID: &pastEvent.ID, ToAddress: "a@example.com", Subject: "stale", Body: "x", ScheduledAt: time.Now().UTC().Add(-time.Hour)}
	fresh := EmailJobInput{EventID: &futureEvent.ID, ToAddress: "a@example.com", Subject: "fresh", Body: "x", ScheduledAt: time.Now().UTC().Add(time.Hour)}
	noEvent := EmailJobInput{ToAddress: "a@example.com", Subject: "verify", Body: "x", ScheduledAt: time.Now().UTC().Add(-time.Hour)}
	for _, job := range []EmailJobInput{stale, fresh, noEvent} {
		if _, err := store.CreateEmailJob(ctx, job); err != nil {
			t.Fatalf("CreateEmailJob: %v", err)
		}
	}

	dropped, err := store.DeleteStaleReminderJobs(ctx, sitetime.TodayString(time.Now().UTC()))
	if err != nil {
		t.Fatalf("DeleteStaleReminderJobs: %v", err)
	}
	if dropped != 1 {
		t.Fatalf("dropped = %d, want 1", dropped)
	}

	remaining, err := store.ListEmailJobs(ctx, "pending", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs: %v", err)
	}
	subjects := map[string]bool{}
	for _, job := range remaining {
		subjects[job.Subject] = true
	}
	if subjects["stale"] {
		t.Fatal("stale reminder should be deleted")
	}
	if !subjects["fresh"] {
		t.Fatal("future-event reminder must survive")
	}
	if !subjects["verify"] {
		t.Fatal("non-event email (verification/reset) must survive")
	}
}
