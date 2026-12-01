package emailworker

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	appdb "github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/sitetime"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

type fakeSender struct {
	calls    []string
	failWith error
}

func (f *fakeSender) Send(to, subject, body string) error {
	f.calls = append(f.calls, to)
	return f.failWith
}

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	database, err := appdb.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if err := appdb.Migrate(database); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return store.New(database)
}

func queueJob(t *testing.T, st *store.Store, scheduledAt time.Time) store.EmailJob {
	t.Helper()
	job, err := st.CreateEmailJob(context.Background(), store.EmailJobInput{
		ToAddress:   "member@example.com",
		Subject:     "Reminder",
		Body:        "Your event is coming up.",
		ScheduledAt: scheduledAt,
	})
	if err != nil {
		t.Fatalf("queue job: %v", err)
	}
	return job
}

func TestPassDeliversDueJob(t *testing.T) {
	st := newTestStore(t)
	past := time.Now().Add(-time.Hour)
	queueJob(t, st, past)

	sender := &fakeSender{}
	w := New(st, sender, Config{})
	w.pass(context.Background())

	if len(sender.calls) != 1 {
		t.Fatalf("expected 1 delivery, got %d", len(sender.calls))
	}
	jobs, err := st.ListEmailJobs(context.Background(), "sent", 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("expected job marked sent, got %d", len(jobs))
	}
}

func TestPassSkipsFutureJob(t *testing.T) {
	st := newTestStore(t)
	queueJob(t, st, time.Now().Add(24*time.Hour))

	sender := &fakeSender{}
	New(st, sender, Config{}).pass(context.Background())

	if len(sender.calls) != 0 {
		t.Fatalf("future job should not be delivered, got %d sends", len(sender.calls))
	}
}

func TestFailedAttemptStaysPendingBelowMax(t *testing.T) {
	st := newTestStore(t)
	queueJob(t, st, time.Now().Add(-time.Hour))

	sender := &fakeSender{failWith: errors.New("connection refused")}
	w := New(st, sender, Config{MaxAttempts: 3})
	w.pass(context.Background())

	pending, err := st.ListEmailJobs(context.Background(), "pending", 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("job should stay pending after first failure, got %d", len(pending))
	}
	if pending[0].Attempts != 1 {
		t.Fatalf("expected attempts 1, got %d", pending[0].Attempts)
	}
	if pending[0].LastError == "" {
		t.Fatal("expected last error recorded")
	}
}

func TestJobMarkedFailedAtMaxAttempts(t *testing.T) {
	st := newTestStore(t)
	queueJob(t, st, time.Now().Add(-time.Hour))

	sender := &fakeSender{failWith: errors.New("connection refused")}
	w := New(st, sender, Config{MaxAttempts: 2})
	w.pass(context.Background())
	// Second pass: job is pending again (still due), fails once more, hits max.
	w.pass(context.Background())

	failed, err := st.ListEmailJobs(context.Background(), "failed", 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(failed) != 1 {
		t.Fatalf("expected job marked failed at max attempts, got %d", len(failed))
	}
}

func TestStartWithNilSenderReturnsImmediately(t *testing.T) {
	st := newTestStore(t)
	w := New(st, nil, Config{})
	if err := w.Start(context.Background()); err != nil {
		t.Fatalf("nil sender start should be a no-op, got %v", err)
	}
}

func TestStartStopsOnCancel(t *testing.T) {
	st := newTestStore(t)
	sender := &fakeSender{}
	w := New(st, sender, Config{Interval: time.Hour})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Start(ctx) }()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("start: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop on cancel")
	}
}

func TestPassSweepsStaleEventRemindersBeforeDelivering(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	// A reminder for an event that happened yesterday in Pacific time —
	// queued in the past, so without the sweep it would be delivered right
	// now. Pacific matters: near midnight UTC the UTC and Pacific dates
	// differ, and the sweep is defined in Pacific.
	yesterday := time.Now().In(sitetime.Location).AddDate(0, 0, -1).Format("2006-01-02")
	event, err := st.CreateEvent(ctx, store.EventInput{
		Title:     "Yesterday's Dinner",
		EventDate: yesterday,
		Capacity:  10,
		Published: true,
	})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	if _, err := st.CreateEmailJob(ctx, store.EmailJobInput{
		EventID:     &event.ID,
		ToAddress:   "member@example.com",
		Subject:     "Tonight!",
		Body:        "Do not forget.",
		ScheduledAt: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatalf("queue stale job: %v", err)
	}
	// A due job with no event — verification mail must still be delivered.
	queueJob(t, st, time.Now().Add(-time.Hour))

	sender := &fakeSender{}
	w := New(st, sender, Config{})
	w.pass(ctx)

	if len(sender.calls) != 1 {
		t.Fatalf("expected only the non-event job to be delivered, got %d calls", len(sender.calls))
	}
	pending, err := st.ListEmailJobs(ctx, "pending", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs: %v", err)
	}
	for _, job := range pending {
		if job.EventID != nil {
			t.Fatal("stale event reminder should have been swept, not left pending")
		}
	}
}
