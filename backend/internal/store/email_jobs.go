package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// EmailJobInput contains the required fields for queueing an outbound email.
type EmailJobInput struct {
	EventID     *int64
	SignupID    *int64
	ToAddress   string
	Subject     string
	Body        string
	ScheduledAt time.Time
}

// CreateEmailJob queues an email in pending status.
func (s *Store) CreateEmailJob(ctx context.Context, in EmailJobInput) (EmailJob, error) {
	if err := validateEmailJobInput(in); err != nil {
		return EmailJob{}, err
	}

	const query = `INSERT INTO email_jobs (event_id, signup_id, to_address, subject, body, scheduled_at)
		VALUES (?, ?, ?, ?, ?, ?)
		RETURNING id, event_id, signup_id, to_address, subject, body, status, attempts, scheduled_at,
			sent_at, last_error, created_at, updated_at`

	job, err := scanEmailJob(s.db.QueryRowContext(ctx, query,
		in.EventID, in.SignupID, in.ToAddress, in.Subject, in.Body, formatContentEmailSQLiteTime(in.ScheduledAt)))
	if err != nil {
		return EmailJob{}, fmt.Errorf("creating email job: %w", err)
	}
	return job, nil
}

// ListEmailJobs lists jobs in scheduled order. An empty status includes every
// status; a positive limit caps the number of returned rows.
func (s *Store) ListEmailJobs(ctx context.Context, status string, limit int) ([]EmailJob, error) {
	query := `SELECT id, event_id, signup_id, to_address, subject, body, status, attempts, scheduled_at,
		sent_at, last_error, created_at, updated_at
		FROM email_jobs`
	args := make([]any, 0, 2)
	if status != "" {
		query += " WHERE status = ?"
		args = append(args, status)
	}
	query += " ORDER BY scheduled_at ASC, id ASC"
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	return s.queryEmailJobs(ctx, query, args...)
}

// ListDueEmailJobs lists pending jobs whose scheduled time is now or earlier,
// in the order they should be processed.
func (s *Store) ListDueEmailJobs(ctx context.Context, now time.Time, limit int) ([]EmailJob, error) {
	query := `SELECT id, event_id, signup_id, to_address, subject, body, status, attempts, scheduled_at,
		sent_at, last_error, created_at, updated_at
		FROM email_jobs
		WHERE status = 'pending' AND scheduled_at <= ?
		ORDER BY scheduled_at ASC, id ASC`
	args := []any{formatContentEmailSQLiteTime(now)}
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	return s.queryEmailJobs(ctx, query, args...)
}

// MarkEmailJobSent marks a job sent at sentAt. It returns ErrNotFound when
// the job does not exist.
func (s *Store) MarkEmailJobSent(ctx context.Context, id int64, sentAt time.Time) error {
	const query = `UPDATE email_jobs
		SET status = 'sent', sent_at = ?, last_error = NULL, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`

	result, err := s.db.ExecContext(ctx, query, formatContentEmailSQLiteTime(sentAt), id)
	if err != nil {
		return fmt.Errorf("marking email job %d sent: %w", id, err)
	}
	return rowsAffectedOrNotFound(result, id)
}

// MarkEmailJobFailed marks a job failed, increments its attempt count, and
// stores the failure message. It returns ErrNotFound when the job does not exist.
func (s *Store) MarkEmailJobFailed(ctx context.Context, id int64, message string) error {
	const query = `UPDATE email_jobs
		SET status = 'failed', attempts = attempts + 1, last_error = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`

	result, err := s.db.ExecContext(ctx, query, message, id)
	if err != nil {
		return fmt.Errorf("marking email job %d failed: %w", id, err)
	}
	return rowsAffectedOrNotFound(result, id)
}

// FailEmailJobAttempt records a failed delivery attempt atomically: the
// attempt count is incremented, the error message stored, and the job is
// moved to failed status only once it has reached maxAttempts. Jobs below the
// limit stay pending so the worker retries them on a later pass.
func (s *Store) FailEmailJobAttempt(ctx context.Context, id int64, message string, maxAttempts int) error {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	const query = `UPDATE email_jobs
		SET attempts = attempts + 1,
			last_error = ?,
			status = CASE WHEN attempts + 1 >= ? THEN 'failed' ELSE status END,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`

	result, err := s.db.ExecContext(ctx, query, message, maxAttempts, id)
	if err != nil {
		return fmt.Errorf("recording failed attempt for email job %d: %w", id, err)
	}
	return rowsAffectedOrNotFound(result, id)
}

// CountEmailJobsByStatus returns the number of jobs in each status, for
// administrative visibility.
func (s *Store) CountEmailJobsByStatus(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM email_jobs GROUP BY status`)
	if err != nil {
		return nil, fmt.Errorf("counting email jobs: %w", err)
	}
	defer rows.Close()

	counts := map[string]int{"pending": 0, "sent": 0, "failed": 0}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, fmt.Errorf("scanning email job count: %w", err)
		}
		counts[status] = count
	}
	return counts, rows.Err()
}

func validateEmailJobInput(in EmailJobInput) error {
	if strings.TrimSpace(in.ToAddress) == "" {
		return errors.New("email recipient is required")
	}
	if strings.TrimSpace(in.Subject) == "" {
		return errors.New("email subject is required")
	}
	if strings.TrimSpace(in.Body) == "" {
		return errors.New("email body is required")
	}
	return nil
}

func (s *Store) queryEmailJobs(ctx context.Context, query string, args ...any) ([]EmailJob, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing email jobs: %w", err)
	}
	defer rows.Close()

	jobs := make([]EmailJob, 0)
	for rows.Next() {
		job, err := scanEmailJob(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning email job: %w", err)
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing email jobs: %w", err)
	}
	return jobs, nil
}

func scanEmailJob(row contentEmailRowScanner) (EmailJob, error) {
	var job EmailJob
	var eventID sql.NullInt64
	var signupID sql.NullInt64
	var scheduledAt any
	var sentAt any
	var lastError sql.NullString
	var createdAt any
	var updatedAt any

	err := row.Scan(
		&job.ID,
		&eventID,
		&signupID,
		&job.ToAddress,
		&job.Subject,
		&job.Body,
		&job.Status,
		&job.Attempts,
		&scheduledAt,
		&sentAt,
		&lastError,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return EmailJob{}, err
	}

	if eventID.Valid {
		id := eventID.Int64
		job.EventID = &id
	}
	if signupID.Valid {
		id := signupID.Int64
		job.SignupID = &id
	}

	job.ScheduledAt, err = scanContentEmailSQLiteTime(scheduledAt)
	if err != nil {
		return EmailJob{}, fmt.Errorf("scanning email job scheduled_at: %w", err)
	}
	job.SentAt, err = scanNullableContentEmailSQLiteTime(sentAt)
	if err != nil {
		return EmailJob{}, fmt.Errorf("scanning email job sent_at: %w", err)
	}
	job.CreatedAt, err = scanContentEmailSQLiteTime(createdAt)
	if err != nil {
		return EmailJob{}, fmt.Errorf("scanning email job created_at: %w", err)
	}
	job.UpdatedAt, err = scanContentEmailSQLiteTime(updatedAt)
	if err != nil {
		return EmailJob{}, fmt.Errorf("scanning email job updated_at: %w", err)
	}
	if lastError.Valid {
		job.LastError = lastError.String
	}
	return job, nil
}

func rowsAffectedOrNotFound(result sql.Result, id int64) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking email job %d update: %w", id, err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// PurgeSentEmails removes sent reminder emails older than the retention
// window (finding F12): delivered reminders contain member names and event
// details, and there is no operational reason to keep them once delivered.
// Pending and failed jobs are untouched — they still need delivery or
// operator attention.
func (s *Store) PurgeSentEmails(ctx context.Context, olderThan time.Time) (int, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM email_jobs WHERE status = 'sent' AND sent_at < ?`, olderThan)
	if err != nil {
		return 0, fmt.Errorf("purging sent emails: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// ReconcileEventReminders atomically replaces an event's pending reminder
// jobs with a freshly computed set. Event edits change both the schedule and
// the message copy, so any job queued before the edit is wrong; jobs already
// sent are history and stay untouched.
func (s *Store) ReconcileEventReminders(ctx context.Context, eventID int64, jobs []EmailJobInput) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning reminder reconciliation: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
DELETE FROM email_jobs
WHERE event_id = ? AND status = 'pending'`, eventID); err != nil {
		return fmt.Errorf("clearing pending reminders for event %d: %w", eventID, err)
	}

	for _, job := range jobs {
		if err := validateEmailJobInput(job); err != nil {
			return fmt.Errorf("validating reconciled reminder: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO email_jobs (event_id, signup_id, to_address, subject, body, scheduled_at)
VALUES (?, ?, ?, ?, ?, ?)`,
			job.EventID, job.SignupID, job.ToAddress, job.Subject, job.Body,
			formatContentEmailSQLiteTime(job.ScheduledAt)); err != nil {
			return fmt.Errorf("inserting reconciled reminder: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing reminder reconciliation: %w", err)
	}
	return nil
}

// DeleteStaleReminderJobs removes pending event-reminder jobs whose event
// date has passed in Pacific time, returning how many were dropped. Without
// this, re-enabling SMTP after downtime flushes every reminder queued during
// the outage — including reminders for events that already happened, which
// is exactly the wrong time to tell a senior about a dinner. Jobs without an
// event (verification and reset emails) are not reminders and are untouched;
// their tokens carry their own expiry.
func (s *Store) DeleteStaleReminderJobs(ctx context.Context, todayPacific string) (int, error) {
	res, err := s.db.ExecContext(ctx, `
DELETE FROM email_jobs
WHERE status = 'pending'
  AND event_id IN (SELECT id FROM events WHERE strftime('%Y-%m-%d', event_date) < ?)`, todayPacific)
	if err != nil {
		return 0, fmt.Errorf("deleting stale reminder jobs: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
