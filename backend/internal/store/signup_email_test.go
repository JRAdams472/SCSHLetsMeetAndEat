package store

import (
	"context"
	"testing"
	"time"
)

func TestCancelSignupDeletesPendingReminderJobs(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	event, err := store.CreateEvent(ctx, EventInput{
		Title:     "Future Dinner",
		EventDate: "2099-06-15",
		Capacity:  10,
		Published: true,
	})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	user, err := store.CreateUser(ctx, "member@example.com", "hash", "Member", "member")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	signup, err := store.CreateSignup(ctx, SignupInput{EventID: event.ID, UserID: &user.ID, PartySize: 2})
	if err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}

	pending, err := store.CreateEmailJob(ctx, EmailJobInput{
		EventID:     &event.ID,
		SignupID:    &signup.ID,
		ToAddress:   user.Email,
		Subject:     "Pending reminder",
		Body:        "pending",
		ScheduledAt: time.Now().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateEmailJob pending: %v", err)
	}
	sent, err := store.CreateEmailJob(ctx, EmailJobInput{
		EventID:     &event.ID,
		SignupID:    &signup.ID,
		ToAddress:   user.Email,
		Subject:     "Sent reminder",
		Body:        "sent",
		ScheduledAt: time.Now().Add(-24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateEmailJob sent: %v", err)
	}
	if err := store.MarkEmailJobSent(ctx, sent.ID, time.Now()); err != nil {
		t.Fatalf("MarkEmailJobSent: %v", err)
	}

	if _, err := store.CancelSignup(ctx, signup.ID); err != nil {
		t.Fatalf("CancelSignup: %v", err)
	}

	pendingJobs, err := store.ListEmailJobs(ctx, "pending", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs pending: %v", err)
	}
	for _, job := range pendingJobs {
		if job.ID == pending.ID {
			t.Fatalf("pending reminder job %d was not deleted when signup was cancelled", pending.ID)
		}
	}
	sentJobs, err := store.ListEmailJobs(ctx, "sent", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs sent: %v", err)
	}
	foundSent := false
	for _, job := range sentJobs {
		if job.ID == sent.ID {
			foundSent = true
		}
	}
	if !foundSent {
		t.Error("sent reminder audit row should remain after signup cancellation")
	}
}

func TestDeleteEventCascadesReminderJobs(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	event, err := store.CreateEvent(ctx, EventInput{
		Title:     "Cascade Dinner",
		EventDate: "2099-06-15",
		Capacity:  10,
		Published: true,
	})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	user, err := store.CreateUser(ctx, "cascade@example.com", "hash", "Member", "member")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	signup, err := store.CreateSignup(ctx, SignupInput{EventID: event.ID, UserID: &user.ID, PartySize: 1})
	if err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}
	job, err := store.CreateEmailJob(ctx, EmailJobInput{
		EventID:     &event.ID,
		SignupID:    &signup.ID,
		ToAddress:   user.Email,
		Subject:     "Reminder",
		Body:        "reminder",
		ScheduledAt: time.Now().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateEmailJob: %v", err)
	}

	if err := store.DeleteEvent(ctx, event.ID); err != nil {
		t.Fatalf("DeleteEvent: %v", err)
	}
	jobs, err := store.ListEmailJobs(ctx, "", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs: %v", err)
	}
	for _, remaining := range jobs {
		if remaining.ID == job.ID {
			t.Fatalf("email job %d remained after deleting its event", job.ID)
		}
	}
}
