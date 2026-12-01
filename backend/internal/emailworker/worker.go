// Package emailworker delivers queued reminder emails in the background.
// It is designed to degrade gracefully: when email is disabled by
// configuration, or the SMTP server is unreachable (many VPS providers block
// outbound SMTP ports by default), the rest of the site keeps working
// normally and the failure state is visible to administrators.
package emailworker

import (
	"context"
	"log/slog"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/sitetime"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

// Sender is the delivery interface the worker needs, satisfied by
// mailer.Sender and trivially faked in tests.
type Sender interface {
	Send(toAddress, subject, body string) error
}

// Config controls worker behavior.
type Config struct {
	// Interval between polling passes. Default 1 minute.
	Interval time.Duration
	// BatchSize caps jobs processed per pass. Default 25.
	BatchSize int
	// MaxAttempts before a job is marked failed. Default 3.
	MaxAttempts int
}

// Worker polls the email job queue and delivers due jobs.
type Worker struct {
	store  *store.Store
	sender Sender
	cfg    Config
	now    func() time.Time
}

// New builds a worker. A nil sender is valid only when the worker is never
// started — Start logs and returns immediately in that case.
func New(st *store.Store, sender Sender, cfg Config) *Worker {
	if cfg.Interval <= 0 {
		cfg.Interval = time.Minute
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 25
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 3
	}
	return &Worker{store: st, sender: sender, cfg: cfg, now: time.Now}
}

// Start runs the polling loop until ctx is cancelled. It is intended to run
// in its own goroutine and returns nil on graceful shutdown.
func (w *Worker) Start(ctx context.Context) error {
	if w.sender == nil {
		slog.Warn("email worker not started: no sender configured")
		return nil
	}
	slog.Info("email worker started", "interval", w.cfg.Interval, "batch", w.cfg.BatchSize)
	// Run one pass immediately so a restart does not delay due reminders.
	w.pass(ctx)

	ticker := time.NewTicker(w.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			slog.Info("email worker stopped")
			return nil
		case <-ticker.C:
			w.pass(ctx)
		}
	}
}

// pass delivers one batch of due jobs. It never panics the caller: every
// failure is recorded on the job and logged.
func (w *Worker) pass(ctx context.Context) {
	// Drop reminders whose event has already passed in Pacific time before
	// delivering anything. Without this sweep, re-enabling SMTP after a
	// downtime flushes every reminder queued during the outage — including
	// "don't forget dinner tonight!" for a dinner last week.
	if dropped, err := w.store.DeleteStaleReminderJobs(ctx, sitetime.TodayString(w.now())); err != nil {
		slog.Error("email worker could not sweep stale reminders", "error", err)
	} else if dropped > 0 {
		slog.Info("email worker dropped stale reminders for past events", "count", dropped)
	}

	jobs, err := w.store.ListDueEmailJobs(ctx, w.now(), w.cfg.BatchSize)
	if err != nil {
		slog.Error("email worker could not list due jobs", "error", err)
		return
	}
	for _, job := range jobs {
		if ctx.Err() != nil {
			return
		}
		w.deliver(ctx, job)
	}
}

func (w *Worker) deliver(ctx context.Context, job store.EmailJob) {
	err := w.sender.Send(job.ToAddress, job.Subject, job.Body)
	if err == nil {
		if markErr := w.store.MarkEmailJobSent(ctx, job.ID, w.now()); markErr != nil {
			slog.Error("email worker could not mark job sent", "job", job.ID, "error", markErr)
		}
		// Recipient addresses stay out of permanent logs: the job row already
		// records them for operators with legitimate access, and Docker logs
		// have no retention control or access boundary.
		slog.Info("reminder email sent", "job", job.ID)
		return
	}

	slog.Warn("reminder email delivery failed", "job", job.ID, "error", err)
	if markErr := w.store.FailEmailJobAttempt(ctx, job.ID, err.Error(), w.cfg.MaxAttempts); markErr != nil {
		slog.Error("email worker could not record failed attempt", "job", job.ID, "error", markErr)
	}
}
