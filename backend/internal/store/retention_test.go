package store

import (
	"context"
	"testing"
	"time"
)

// F12: delivered reminder emails are purged after the retention window;
// pending and recently-sent jobs are untouched.
func TestPurgeSentEmails(t *testing.T) {
	s := newContentEmailTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC()

	mk := func(sent bool, sentAt time.Time) int64 {
		t.Helper()
		job := mustCreateEmailJob(t, s, validEmailJobInput(now.Add(-time.Hour)))
		if sent {
			if err := s.MarkEmailJobSent(ctx, job.ID, sentAt); err != nil {
				t.Fatalf("MarkEmailJobSent: %v", err)
			}
		}
		return job.ID
	}
	mk(true, now.AddDate(0, 0, -100)) // older than 90 days: purge
	mk(true, now.AddDate(0, 0, -10))  // recent: keep
	mk(false, time.Time{})            // pending: keep

	purged, err := s.PurgeSentEmails(ctx, now.AddDate(0, 0, -90))
	if err != nil {
		t.Fatal(err)
	}
	if purged != 1 {
		t.Fatalf("purged %d jobs, want 1", purged)
	}
	jobs, err := s.ListEmailJobs(ctx, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 {
		t.Fatalf("%d jobs remain, want 2 (recent sent + pending)", len(jobs))
	}
}

// F12: deleting a user cancels their upcoming confirmed signups (freeing
// spots) while past signups become anonymous historical counts.
func TestDeleteUserCancelsOnlyUpcomingSignups(t *testing.T) {
	s := newContentEmailTestStore(t)
	ctx := context.Background()

	user, err := s.CreateUser(ctx, "deleteme@example.com", "hash", "Delete Me", "member")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	future, err := s.CreateEvent(ctx, EventInput{
		Title: "Future dinner", EventDate: time.Now().UTC().AddDate(0, 0, 7).Format("2006-01-02"), Capacity: 10, Published: true,
	})
	if err != nil {
		t.Fatalf("create future event: %v", err)
	}
	past, err := s.CreateEvent(ctx, EventInput{
		Title: "Past dinner", EventDate: time.Now().UTC().AddDate(0, 0, -7).Format("2006-01-02"), Capacity: 10, Published: true,
	})
	if err != nil {
		t.Fatalf("create past event: %v", err)
	}
	// CreateSignup validates the event is open (a past event is not), so the
	// historical signup is inserted directly — it represents history written
	// while the event was still upcoming.
	if _, err := s.CreateSignup(ctx, SignupInput{EventID: future.ID, UserID: &user.ID, PartySize: 2}); err != nil {
		t.Fatalf("create signup: %v", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO event_signups (event_id, user_id, party_size, status) VALUES (?, ?, 2, 'confirmed')`,
		past.ID, user.ID); err != nil {
		t.Fatalf("insert past signup: %v", err)
	}

	cancelled, err := s.DeleteUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if cancelled != 1 {
		t.Fatalf("cancelled %d signups, want 1 (only the upcoming one)", cancelled)
	}

	futureSignups, err := s.ListSignupsForEvent(ctx, future.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(futureSignups) != 1 || futureSignups[0].Status != "cancelled" {
		t.Fatalf("future signup status = %+v, want cancelled", futureSignups)
	}
	pastSignups, err := s.ListSignupsForEvent(ctx, past.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The past signup remains confirmed — it happened — but is anonymized.
	if len(pastSignups) != 1 || pastSignups[0].Status != "confirmed" {
		t.Fatalf("past signup status = %+v, want confirmed historical record", pastSignups)
	}
	if pastSignups[0].UserID != nil {
		t.Fatalf("past signup still linked to deleted user: %+v", pastSignups[0])
	}
}
