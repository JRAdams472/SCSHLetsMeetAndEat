package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func validEmailJobInput(scheduledAt time.Time) EmailJobInput {
	return EmailJobInput{
		ToAddress:   "member@example.com",
		Subject:     "Dinner confirmation",
		Body:        "You are confirmed.",
		ScheduledAt: scheduledAt,
	}
}

func mustCreateEmailJob(t *testing.T, s *Store, in EmailJobInput) EmailJob {
	t.Helper()

	job, err := s.CreateEmailJob(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateEmailJob: %v", err)
	}
	return job
}

func emailJobIDs(jobs []EmailJob) []int64 {
	ids := make([]int64, len(jobs))
	for i, job := range jobs {
		ids[i] = job.ID
	}
	return ids
}

func assertEmailJobIDs(t *testing.T, jobs []EmailJob, want ...int64) {
	t.Helper()

	got := emailJobIDs(jobs)
	if len(got) != len(want) {
		t.Fatalf("job IDs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("job IDs = %v, want %v", got, want)
		}
	}
}

func findEmailJob(t *testing.T, jobs []EmailJob, id int64) EmailJob {
	t.Helper()

	for _, job := range jobs {
		if job.ID == id {
			return job
		}
	}
	t.Fatalf("job %d not found in %v", id, emailJobIDs(jobs))
	return EmailJob{}
}

func TestCreateEmailJobValidatesRequiredFields(t *testing.T) {
	s := newContentEmailTestStore(t)
	scheduled := time.Date(2026, 3, 15, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		mutate func(*EmailJobInput)
	}{
		{"empty recipient", func(in *EmailJobInput) { in.ToAddress = "" }},
		{"blank recipient", func(in *EmailJobInput) { in.ToAddress = "  " }},
		{"empty subject", func(in *EmailJobInput) { in.Subject = "" }},
		{"blank subject", func(in *EmailJobInput) { in.Subject = "\t" }},
		{"empty body", func(in *EmailJobInput) { in.Body = "" }},
		{"blank body", func(in *EmailJobInput) { in.Body = "\n" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := validEmailJobInput(scheduled)
			tt.mutate(&in)
			if _, err := s.CreateEmailJob(context.Background(), in); err == nil {
				t.Error("expected validation error")
			}
		})
	}
}

func TestCreateEmailJobDefaultsAndNullableFields(t *testing.T) {
	s := newContentEmailTestStore(t)
	scheduled := time.Date(2026, 3, 15, 18, 30, 0, 123456789, time.FixedZone("UTC+2", 2*60*60))
	in := validEmailJobInput(scheduled)

	job, err := s.CreateEmailJob(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateEmailJob: %v", err)
	}
	if job.ID == 0 {
		t.Error("job ID is zero")
	}
	if job.ToAddress != in.ToAddress || job.Subject != in.Subject || job.Body != in.Body {
		t.Errorf("job input fields mismatch: %+v", job)
	}
	if job.Status != "pending" {
		t.Errorf("Status = %q, want pending", job.Status)
	}
	if job.Attempts != 0 {
		t.Errorf("Attempts = %d, want 0", job.Attempts)
	}
	if !job.ScheduledAt.Equal(scheduled) {
		t.Errorf("ScheduledAt = %v, want %v", job.ScheduledAt, scheduled)
	}
	if job.SentAt != nil {
		t.Errorf("SentAt = %v, want NULL", *job.SentAt)
	}
	if job.LastError != "" {
		t.Errorf("LastError = %q, want empty for NULL", job.LastError)
	}
	if job.CreatedAt.IsZero() || job.UpdatedAt.IsZero() {
		t.Error("created_at and updated_at should be populated")
	}
}

func TestListEmailJobsOrderingFilteringAndLimit(t *testing.T) {
	s := newContentEmailTestStore(t)
	ctx := context.Background()
	base := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)

	futurePending := mustCreateEmailJob(t, s, validEmailJobInput(base.Add(2*time.Hour)))
	earlyPending := mustCreateEmailJob(t, s, validEmailJobInput(base))
	middleSent := mustCreateEmailJob(t, s, validEmailJobInput(base.Add(time.Hour)))
	lateFailed := mustCreateEmailJob(t, s, validEmailJobInput(base.Add(3*time.Hour)))
	if err := s.MarkEmailJobSent(ctx, middleSent.ID, base.Add(90*time.Minute)); err != nil {
		t.Fatalf("MarkEmailJobSent: %v", err)
	}
	if err := s.MarkEmailJobFailed(ctx, lateFailed.ID, "smtp unavailable"); err != nil {
		t.Fatalf("MarkEmailJobFailed: %v", err)
	}

	all, err := s.ListEmailJobs(ctx, "", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs all: %v", err)
	}
	assertEmailJobIDs(t, all, earlyPending.ID, middleSent.ID, futurePending.ID, lateFailed.ID)

	pending, err := s.ListEmailJobs(ctx, "pending", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs pending: %v", err)
	}
	assertEmailJobIDs(t, pending, earlyPending.ID, futurePending.ID)

	sent, err := s.ListEmailJobs(ctx, "sent", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs sent: %v", err)
	}
	assertEmailJobIDs(t, sent, middleSent.ID)

	limited, err := s.ListEmailJobs(ctx, "", 2)
	if err != nil {
		t.Fatalf("ListEmailJobs limited: %v", err)
	}
	assertEmailJobIDs(t, limited, earlyPending.ID, middleSent.ID)

	none, err := s.ListEmailJobs(ctx, "does-not-exist", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs unmatched status: %v", err)
	}
	if len(none) != 0 {
		t.Errorf("unmatched status returned %d jobs, want 0", len(none))
	}
}

func TestListDueEmailJobsFiltersOrdersAndLimits(t *testing.T) {
	s := newContentEmailTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 4, 1, 18, 0, 0, 0, time.UTC)

	mustCreateEmailJob(t, s, validEmailJobInput(now.Add(time.Hour)))                 // future: excluded
	older := mustCreateEmailJob(t, s, validEmailJobInput(now.Add(-2*time.Hour)))     // first
	tieA := mustCreateEmailJob(t, s, validEmailJobInput(now.Add(-time.Hour)))        // tie, lower id first
	tieB := mustCreateEmailJob(t, s, validEmailJobInput(now.Add(-time.Hour)))        // tie, higher id second
	newer := mustCreateEmailJob(t, s, validEmailJobInput(now.Add(-30*time.Minute)))  // due
	boundary := mustCreateEmailJob(t, s, validEmailJobInput(now))                    // exactly now: due
	sentDue := mustCreateEmailJob(t, s, validEmailJobInput(now.Add(-3*time.Hour)))   // wrong status
	failedDue := mustCreateEmailJob(t, s, validEmailJobInput(now.Add(-4*time.Hour))) // wrong status
	if err := s.MarkEmailJobSent(ctx, sentDue.ID, now.Add(-2*time.Hour)); err != nil {
		t.Fatalf("MarkEmailJobSent: %v", err)
	}
	if err := s.MarkEmailJobFailed(ctx, failedDue.ID, "permanent failure"); err != nil {
		t.Fatalf("MarkEmailJobFailed: %v", err)
	}

	due, err := s.ListDueEmailJobs(ctx, now, 0)
	if err != nil {
		t.Fatalf("ListDueEmailJobs: %v", err)
	}
	assertEmailJobIDs(t, due, older.ID, tieA.ID, tieB.ID, newer.ID, boundary.ID)

	limited, err := s.ListDueEmailJobs(ctx, now, 2)
	if err != nil {
		t.Fatalf("ListDueEmailJobs limited: %v", err)
	}
	assertEmailJobIDs(t, limited, older.ID, tieA.ID)
}

func TestMarkEmailJobSent(t *testing.T) {
	s := newContentEmailTestStore(t)
	ctx := context.Background()
	job := mustCreateEmailJob(t, s, validEmailJobInput(time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)))
	sentAt := time.Date(2026, 4, 1, 12, 5, 0, 0, time.UTC)

	if err := s.MarkEmailJobSent(ctx, job.ID, sentAt); err != nil {
		t.Fatalf("MarkEmailJobSent: %v", err)
	}

	jobs, err := s.ListEmailJobs(ctx, "sent", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs sent: %v", err)
	}
	got := findEmailJob(t, jobs, job.ID)
	if got.SentAt == nil {
		t.Fatal("SentAt is NULL after MarkEmailJobSent")
	}
	if !got.SentAt.Equal(sentAt) {
		t.Errorf("SentAt = %v, want %v", *got.SentAt, sentAt)
	}
	if got.Attempts != 0 {
		t.Errorf("Attempts = %d, want unchanged 0", got.Attempts)
	}
	if got.LastError != "" {
		t.Errorf("LastError = %q, want empty", got.LastError)
	}

	if err := s.MarkEmailJobSent(ctx, 999999, sentAt); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing job error = %v, want ErrNotFound", err)
	}
}

func TestMarkEmailJobFailed(t *testing.T) {
	s := newContentEmailTestStore(t)
	ctx := context.Background()
	job := mustCreateEmailJob(t, s, validEmailJobInput(time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)))

	if err := s.MarkEmailJobFailed(ctx, job.ID, "smtp unavailable"); err != nil {
		t.Fatalf("MarkEmailJobFailed: %v", err)
	}

	jobs, err := s.ListEmailJobs(ctx, "failed", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs failed: %v", err)
	}
	got := findEmailJob(t, jobs, job.ID)
	if got.Attempts != 1 {
		t.Errorf("Attempts = %d, want 1", got.Attempts)
	}
	if got.LastError != "smtp unavailable" {
		t.Errorf("LastError = %q, want %q", got.LastError, "smtp unavailable")
	}
	if got.SentAt != nil {
		t.Errorf("SentAt = %v, want NULL", *got.SentAt)
	}

	if err := s.MarkEmailJobFailed(ctx, 999999, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing job error = %v, want ErrNotFound", err)
	}
}

func TestFailEmailJobAttemptRetriesThenFails(t *testing.T) {
	s := newContentEmailTestStore(t)
	job, err := s.CreateEmailJob(context.Background(), EmailJobInput{
		ToAddress:   "member@example.com",
		Subject:     "Reminder",
		Body:        "body",
		ScheduledAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := s.FailEmailJobAttempt(context.Background(), job.ID, "first failure", 2); err != nil {
		t.Fatalf("first attempt: %v", err)
	}
	pending, err := s.ListEmailJobs(context.Background(), "pending", 0)
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if len(pending) != 1 || pending[0].Attempts != 1 {
		t.Fatalf("expected one pending job with 1 attempt, got %+v", pending)
	}

	if err := s.FailEmailJobAttempt(context.Background(), job.ID, "second failure", 2); err != nil {
		t.Fatalf("second attempt: %v", err)
	}
	failed, err := s.ListEmailJobs(context.Background(), "failed", 0)
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(failed) != 1 || failed[0].Attempts != 2 {
		t.Fatalf("expected one failed job with 2 attempts, got %+v", failed)
	}
	if failed[0].LastError != "second failure" {
		t.Fatalf("expected last error recorded, got %q", failed[0].LastError)
	}
}

func TestCountEmailJobsByStatus(t *testing.T) {
	s := newContentEmailTestStore(t)
	counts, err := s.CountEmailJobsByStatus(context.Background())
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if counts["pending"] != 0 || counts["sent"] != 0 || counts["failed"] != 0 {
		t.Fatalf("expected zero counts on empty store, got %+v", counts)
	}

	job, err := s.CreateEmailJob(context.Background(), EmailJobInput{
		ToAddress:   "member@example.com",
		Subject:     "Reminder",
		Body:        "body",
		ScheduledAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.MarkEmailJobSent(context.Background(), job.ID, time.Now()); err != nil {
		t.Fatalf("mark sent: %v", err)
	}

	counts, err = s.CountEmailJobsByStatus(context.Background())
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if counts["sent"] != 1 {
		t.Fatalf("expected 1 sent, got %+v", counts)
	}
}
