package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/sitetime"
)

// SignupInput contains the editable fields for an event signup.
type SignupInput struct {
	EventID   int64
	UserID    *int64
	GuestName string
	PartySize int
	Notes     string
	// Reminders are queued atomically in the same transaction as the signup,
	// so a member can never end up signed up with no reminder emails (or vice
	// versa). The signup_id foreign key is filled in automatically.
	Reminders []EmailJobInput
}

const signupSelect = `
SELECT id,
       event_id,
       user_id,
       guest_name,
       party_size,
       status,
       notes,
       CAST(created_at AS TEXT),
       CAST(updated_at AS TEXT)
FROM event_signups
`

func scanSignup(scanner rowScanner) (Signup, error) {
	var signup Signup
	var userID sql.NullInt64
	var guestName sql.NullString
	var notes sql.NullString
	var createdAt string
	var updatedAt string

	err := scanner.Scan(
		&signup.ID,
		&signup.EventID,
		&userID,
		&guestName,
		&signup.PartySize,
		&signup.Status,
		&notes,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return Signup{}, err
	}

	if userID.Valid {
		id := userID.Int64
		signup.UserID = &id
	}
	signup.GuestName = guestName.String
	signup.Notes = notes.String

	parsedCreatedAt, err := parseSQLiteTime(createdAt)
	if err != nil {
		return Signup{}, fmt.Errorf("scanning signup created_at: %w", err)
	}
	signup.CreatedAt = parsedCreatedAt

	parsedUpdatedAt, err := parseSQLiteTime(updatedAt)
	if err != nil {
		return Signup{}, fmt.Errorf("scanning signup updated_at: %w", err)
	}
	signup.UpdatedAt = parsedUpdatedAt

	return signup, nil
}

func validateSignupInput(in SignupInput) error {
	if in.PartySize < 1 || in.PartySize > 4 {
		return fmt.Errorf("party_size must be between 1 and 4")
	}
	if in.UserID == nil && strings.TrimSpace(in.GuestName) == "" {
		return fmt.Errorf("user_id or guest_name is required")
	}
	return nil
}

func isUniqueConstraintError(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unique constraint")
}

// CreateSignup validates capacity inside an immediate SQLite transaction and
// inserts a confirmed signup.
func (s *Store) CreateSignup(ctx context.Context, in SignupInput) (Signup, error) {
	if err := validateSignupInput(in); err != nil {
		return Signup{}, err
	}

	conn, err := s.db.Conn(ctx)
	if err != nil {
		return Signup{}, fmt.Errorf("opening signup transaction connection: %w", err)
	}

	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
		_ = conn.Close()
	}()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return Signup{}, fmt.Errorf("beginning signup transaction: %w", err)
	}

	var (
		eventDate string
		capacity  int
		published int
		publishAt sql.NullString
	)
	err = conn.QueryRowContext(ctx, `
SELECT strftime('%Y-%m-%d', event_date), capacity, published, CAST(publish_at AS TEXT)
FROM events
WHERE id = ?`, in.EventID).Scan(&eventDate, &capacity, &published, &publishAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Signup{}, ErrNotFound
	}
	if err != nil {
		return Signup{}, fmt.Errorf("reading signup event %d: %w", in.EventID, err)
	}

	now := time.Now().UTC()
	if published == 0 {
		return Signup{}, ErrEventUnavailable
	}
	if publishAt.Valid && publishAt.String != "" {
		parsedPublishAt, err := parseSQLiteTime(publishAt.String)
		if err != nil {
			return Signup{}, fmt.Errorf("reading event publication time: %w", err)
		}
		if parsedPublishAt.After(now) {
			return Signup{}, ErrEventUnavailable
		}
	}
	// The cutoff is the civil date in Pacific time, not UTC: an event "today"
	// in Indio must remain open even when UTC has already rolled into
	// tomorrow, and an event "yesterday" locally must be closed even while
	// UTC still shows the event date.
	if eventDate < sitetime.TodayString(now) {
		return Signup{}, ErrEventUnavailable
	}

	var confirmedSeats int
	if err := conn.QueryRowContext(ctx, `
SELECT COALESCE(SUM(party_size), 0)
FROM event_signups
WHERE event_id = ? AND status = 'confirmed'`, in.EventID).Scan(&confirmedSeats); err != nil {
		return Signup{}, fmt.Errorf("counting confirmed signups for event %d: %w", in.EventID, err)
	}
	if confirmedSeats+in.PartySize > capacity {
		return Signup{}, ErrCapacityExceeded
	}

	result, err := conn.ExecContext(ctx, `
INSERT INTO event_signups (event_id, user_id, guest_name, party_size, status, notes)
VALUES (?, ?, ?, ?, 'confirmed', ?)`,
		in.EventID,
		in.UserID,
		nullableString(in.GuestName),
		in.PartySize,
		nullableString(in.Notes),
	)
	if err != nil {
		if isUniqueConstraintError(err) {
			return Signup{}, ErrDuplicateSignup
		}
		return Signup{}, fmt.Errorf("creating signup for event %d: %w", in.EventID, err)
	}

	signupID, err := result.LastInsertId()
	if err != nil {
		return Signup{}, fmt.Errorf("reading created signup id: %w", err)
	}

	for _, job := range in.Reminders {
		job.SignupID = &signupID
		if job.EventID == nil {
			job.EventID = &in.EventID
		}
		if err := validateEmailJobInput(job); err != nil {
			return Signup{}, fmt.Errorf("validating reminder job: %w", err)
		}
		if _, err := conn.ExecContext(ctx, `
INSERT INTO email_jobs (event_id, signup_id, to_address, subject, body, scheduled_at)
VALUES (?, ?, ?, ?, ?, ?)`,
			job.EventID, job.SignupID, job.ToAddress, job.Subject, job.Body,
			formatContentEmailSQLiteTime(job.ScheduledAt)); err != nil {
			return Signup{}, fmt.Errorf("queueing signup reminder: %w", err)
		}
	}

	signup, err := scanSignup(conn.QueryRowContext(ctx, signupSelect+`
WHERE id = ?`, signupID))
	if err != nil {
		return Signup{}, fmt.Errorf("reading created signup %d: %w", signupID, err)
	}

	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return Signup{}, fmt.Errorf("committing signup transaction: %w", err)
	}
	committed = true

	return signup, nil
}

// ListSignupsForEvent returns all signups for an event in insertion order.
func (s *Store) ListSignupsForEvent(ctx context.Context, eventID int64) ([]Signup, error) {
	rows, err := s.db.QueryContext(ctx, signupSelect+`
WHERE event_id = ?
ORDER BY id ASC`, eventID)
	if err != nil {
		return nil, fmt.Errorf("listing signups for event %d: %w", eventID, err)
	}
	defer rows.Close()

	signups := []Signup{}
	for rows.Next() {
		signup, err := scanSignup(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning signup list: %w", err)
		}
		signups = append(signups, signup)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing signups for event %d: %w", eventID, err)
	}
	return signups, nil
}

// ListSignupsForUser returns a user's signups in insertion order, optionally
// including cancelled rows. Active signups are what a member sees as "my
// signups" in the public interface.
func (s *Store) ListSignupsForUser(ctx context.Context, userID int64) ([]Signup, error) {
	rows, err := s.db.QueryContext(ctx, signupSelect+`
WHERE user_id = ?
ORDER BY id ASC`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing signups for user %d: %w", userID, err)
	}
	defer rows.Close()

	signups := []Signup{}
	for rows.Next() {
		signup, err := scanSignup(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning user signup list: %w", err)
		}
		signups = append(signups, signup)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing signups for user %d: %w", userID, err)
	}
	return signups, nil
}

// GetSignup returns one signup by id.
func (s *Store) GetSignup(ctx context.Context, id int64) (Signup, error) {
	signup, err := scanSignup(s.db.QueryRowContext(ctx, signupSelect+`
WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Signup{}, ErrNotFound
	}
	if err != nil {
		return Signup{}, fmt.Errorf("getting signup %d: %w", id, err)
	}
	return signup, nil
}

// CancelSignup marks a signup cancelled, removes its pending reminder jobs,
// and returns the updated signup row.
func (s *Store) CancelSignup(ctx context.Context, id int64) (Signup, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Signup{}, fmt.Errorf("beginning cancellation transaction: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
UPDATE event_signups
SET status = 'cancelled', updated_at = CURRENT_TIMESTAMP
WHERE id = ?`, id)
	if err != nil {
		return Signup{}, fmt.Errorf("cancelling signup %d: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return Signup{}, fmt.Errorf("checking cancelled signup %d: %w", id, err)
	}
	if affected == 0 {
		return Signup{}, ErrNotFound
	}

	if _, err := tx.ExecContext(ctx, `
DELETE FROM email_jobs
WHERE signup_id = ? AND status = 'pending'`, id); err != nil {
		return Signup{}, fmt.Errorf("removing pending reminders for signup %d: %w", id, err)
	}

	if err := tx.Commit(); err != nil {
		return Signup{}, fmt.Errorf("committing cancellation transaction: %w", err)
	}
	return s.GetSignup(ctx, id)
}

// RosterEntry is the administrator-facing view of a signup: the signup
// record itself plus the signed-in member's name and email when the signup
// is attached to an account. Guest signups carry only their guest name.
type RosterEntry struct {
	Signup
	MemberName  string `json:"member_name,omitempty"`
	MemberEmail string `json:"member_email,omitempty"`
}

// ListRosterForEvent returns all signups for an event with member contact
// details joined in, ordered by insertion. Intended for admin roster views.
func (s *Store) ListRosterForEvent(ctx context.Context, eventID int64) ([]RosterEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT es.id,
       es.event_id,
       es.user_id,
       es.guest_name,
       es.party_size,
       es.status,
       es.notes,
       CAST(es.created_at AS TEXT),
       CAST(es.updated_at AS TEXT),
       COALESCE(u.display_name, ''),
       COALESCE(u.email, '')
FROM event_signups es
LEFT JOIN users u ON u.id = es.user_id
WHERE es.event_id = ?
ORDER BY es.id ASC`, eventID)
	if err != nil {
		return nil, fmt.Errorf("listing roster for event %d: %w", eventID, err)
	}
	defer rows.Close()

	entries := []RosterEntry{}
	for rows.Next() {
		var entry RosterEntry
		var userID sql.NullInt64
		var guestName sql.NullString
		var notes sql.NullString
		var createdAt string
		var updatedAt string

		if err := rows.Scan(
			&entry.ID,
			&entry.EventID,
			&userID,
			&guestName,
			&entry.PartySize,
			&entry.Status,
			&notes,
			&createdAt,
			&updatedAt,
			&entry.MemberName,
			&entry.MemberEmail,
		); err != nil {
			return nil, fmt.Errorf("scanning roster entry: %w", err)
		}
		if userID.Valid {
			id := userID.Int64
			entry.UserID = &id
		}
		if guestName.Valid {
			entry.GuestName = guestName.String
		}
		if notes.Valid {
			entry.Notes = notes.String
		}
		parsedCreatedAt, err := parseSQLiteTime(createdAt)
		if err != nil {
			return nil, fmt.Errorf("scanning roster created_at: %w", err)
		}
		entry.CreatedAt = parsedCreatedAt
		parsedUpdatedAt, err := parseSQLiteTime(updatedAt)
		if err != nil {
			return nil, fmt.Errorf("scanning roster updated_at: %w", err)
		}
		entry.UpdatedAt = parsedUpdatedAt
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing roster for event %d: %w", eventID, err)
	}
	return entries, nil
}
