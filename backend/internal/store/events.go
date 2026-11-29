package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// EventInput contains the editable fields for an event.
type EventInput struct {
	Title           string
	BannerImage     string
	EventDate       string
	StartTime       string
	EndTime         string
	DescriptionMD   string
	DescriptionHTML string
	Location        string
	HostName        string
	HostContact     string
	Capacity        int
	Published       bool
	PublishAt       *time.Time
}

const sqliteTimeLayout = "2006-01-02 15:04:05.000000000"

const eventSelect = `
SELECT e.id,
       e.title,
       e.banner_image,
       strftime('%Y-%m-%d', e.event_date),
       e.start_time,
       e.end_time,
       e.description_md,
       e.description_html,
       e.location,
       e.host_name,
       e.host_contact,
       e.capacity,
       e.published,
       CAST(e.publish_at AS TEXT),
       CAST(e.created_at AS TEXT),
       CAST(e.updated_at AS TEXT),
       COALESCE(SUM(s.party_size), 0)
FROM events e
LEFT JOIN event_signups s
       ON s.event_id = e.id
      AND s.status = 'confirmed'
`

type rowScanner interface {
	Scan(dest ...any) error
}

func validateEventInput(in EventInput) error {
	if strings.TrimSpace(in.Title) == "" {
		return fmt.Errorf("event title is required")
	}
	if in.Capacity <= 0 {
		return fmt.Errorf("event capacity must be greater than zero")
	}
	if len(in.EventDate) != len("2006-01-02") {
		return fmt.Errorf("event_date must be in YYYY-MM-DD format")
	}
	if _, err := time.Parse("2006-01-02", in.EventDate); err != nil {
		return fmt.Errorf("event_date must be in YYYY-MM-DD format")
	}
	if err := validateOptionalClockTime(in.StartTime, "start_time"); err != nil {
		return err
	}
	if err := validateOptionalClockTime(in.EndTime, "end_time"); err != nil {
		return err
	}
	return nil
}

func validateOptionalClockTime(value, field string) error {
	if value == "" {
		return nil
	}
	if len(value) != len("15:04") {
		return fmt.Errorf("%s must be in HH:MM format", field)
	}
	if _, err := time.Parse("15:04", value); err != nil {
		return fmt.Errorf("%s must be in HH:MM format", field)
	}
	return nil
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return formatSQLiteTime(*value)
}

func formatSQLiteTime(value time.Time) string {
	return value.UTC().Format(sqliteTimeLayout)
}

func sqliteBool(value bool) int {
	if value {
		return 1
	}
	return 0
}

func parseSQLiteTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	layouts := []string{
		"2006-01-02 15:04:05.000000000",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05Z07:00",
	}

	var lastErr error
	for _, layout := range layouts {
		var (
			parsed time.Time
			err    error
		)
		if layout == time.RFC3339Nano || strings.Contains(layout, "Z07:00") {
			parsed, err = time.Parse(layout, value)
		} else {
			parsed, err = time.ParseInLocation(layout, value, time.UTC)
		}
		if err == nil {
			return parsed.UTC(), nil
		}
		lastErr = err
	}
	return time.Time{}, fmt.Errorf("parsing SQLite time %q: %w", value, lastErr)
}

func scanEvent(scanner rowScanner) (Event, error) {
	var event Event
	var bannerImage sql.NullString
	var startTime sql.NullString
	var endTime sql.NullString
	var descriptionMD sql.NullString
	var descriptionHTML sql.NullString
	var location sql.NullString
	var hostName sql.NullString
	var hostContact sql.NullString
	var publishAt sql.NullString
	var published int
	var createdAt string
	var updatedAt string

	err := scanner.Scan(
		&event.ID,
		&event.Title,
		&bannerImage,
		&event.EventDate,
		&startTime,
		&endTime,
		&descriptionMD,
		&descriptionHTML,
		&location,
		&hostName,
		&hostContact,
		&event.Capacity,
		&published,
		&publishAt,
		&createdAt,
		&updatedAt,
		&event.SignupCount,
	)
	if err != nil {
		return Event{}, err
	}

	event.BannerImage = bannerImage.String
	event.StartTime = startTime.String
	event.EndTime = endTime.String
	event.DescriptionMD = descriptionMD.String
	event.DescriptionHTML = descriptionHTML.String
	event.Location = location.String
	event.HostName = hostName.String
	event.HostContact = hostContact.String
	event.Published = published != 0

	if len(event.EventDate) >= len("2006-01-02") {
		event.EventDate = event.EventDate[:len("2006-01-02")]
	}

	if publishAt.Valid && publishAt.String != "" {
		parsed, err := parseSQLiteTime(publishAt.String)
		if err != nil {
			return Event{}, fmt.Errorf("scanning event publish_at: %w", err)
		}
		event.PublishAt = &parsed
	}

	parsedCreatedAt, err := parseSQLiteTime(createdAt)
	if err != nil {
		return Event{}, fmt.Errorf("scanning event created_at: %w", err)
	}
	event.CreatedAt = parsedCreatedAt

	parsedUpdatedAt, err := parseSQLiteTime(updatedAt)
	if err != nil {
		return Event{}, fmt.Errorf("scanning event updated_at: %w", err)
	}
	event.UpdatedAt = parsedUpdatedAt

	return event, nil
}

// CreateEvent validates and inserts an event, then returns the stored row.
func (s *Store) CreateEvent(ctx context.Context, in EventInput) (Event, error) {
	if err := validateEventInput(in); err != nil {
		return Event{}, err
	}

	result, err := s.db.ExecContext(ctx, `
INSERT INTO events (
	title, banner_image, event_date, start_time, end_time,
	description_md, description_html, location, host_name, host_contact,
	capacity, published, publish_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Title,
		nullableString(in.BannerImage),
		in.EventDate,
		nullableString(in.StartTime),
		nullableString(in.EndTime),
		nullableString(in.DescriptionMD),
		nullableString(in.DescriptionHTML),
		nullableString(in.Location),
		nullableString(in.HostName),
		nullableString(in.HostContact),
		in.Capacity,
		sqliteBool(in.Published),
		nullableTime(in.PublishAt),
	)
	if err != nil {
		return Event{}, fmt.Errorf("creating event: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return Event{}, fmt.Errorf("reading created event id: %w", err)
	}
	return s.GetEvent(ctx, id)
}

// UpdateEvent replaces an event's editable fields and returns the stored row.
func (s *Store) UpdateEvent(ctx context.Context, id int64, in EventInput) (Event, error) {
	if err := validateEventInput(in); err != nil {
		return Event{}, err
	}

	result, err := s.db.ExecContext(ctx, `
UPDATE events
SET title = ?,
    banner_image = ?,
    event_date = ?,
    start_time = ?,
    end_time = ?,
    description_md = ?,
    description_html = ?,
    location = ?,
    host_name = ?,
    host_contact = ?,
    capacity = ?,
    published = ?,
    publish_at = ?,
    updated_at = CURRENT_TIMESTAMP
WHERE id = ?`,
		in.Title,
		nullableString(in.BannerImage),
		in.EventDate,
		nullableString(in.StartTime),
		nullableString(in.EndTime),
		nullableString(in.DescriptionMD),
		nullableString(in.DescriptionHTML),
		nullableString(in.Location),
		nullableString(in.HostName),
		nullableString(in.HostContact),
		in.Capacity,
		sqliteBool(in.Published),
		nullableTime(in.PublishAt),
		id,
	)
	if err != nil {
		return Event{}, fmt.Errorf("updating event %d: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return Event{}, fmt.Errorf("checking updated event %d: %w", id, err)
	}
	if affected == 0 {
		return Event{}, ErrNotFound
	}
	return s.GetEvent(ctx, id)
}

// GetEvent returns one event with its confirmed signup count.
func (s *Store) GetEvent(ctx context.Context, id int64) (Event, error) {
	event, err := scanEvent(s.db.QueryRowContext(ctx, eventSelect+`
WHERE e.id = ?
GROUP BY e.id`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, fmt.Errorf("getting event %d: %w", id, err)
	}
	return event, nil
}

// ListEvents returns all events for administration, ordered by date then id.
func (s *Store) ListEvents(ctx context.Context) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, eventSelect+`
GROUP BY e.id
ORDER BY e.event_date ASC, e.id ASC`)
	if err != nil {
		return nil, fmt.Errorf("listing events: %w", err)
	}
	defer rows.Close()

	events := []Event{}
	for rows.Next() {
		event, err := scanEvent(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning event list: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing events: %w", err)
	}
	return events, nil
}

// ListPublicEvents returns events visible to the public at now, ordered by date then id.
func (s *Store) ListPublicEvents(ctx context.Context, now time.Time) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, eventSelect+`
WHERE e.published != 0
  AND (e.publish_at IS NULL OR e.publish_at <= ?)
GROUP BY e.id
ORDER BY e.event_date ASC, e.id ASC`, formatSQLiteTime(now))
	if err != nil {
		return nil, fmt.Errorf("listing public events: %w", err)
	}
	defer rows.Close()

	events := []Event{}
	for rows.Next() {
		event, err := scanEvent(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning public event list: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing public events: %w", err)
	}
	return events, nil
}

// DeleteEvent removes an event by id.
func (s *Store) DeleteEvent(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM events WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting event %d: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking deleted event %d: %w", id, err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// PublicationState classifies an event as draft, scheduled, or live.
func (s *Store) PublicationState(event Event, now time.Time) string {
	if !event.Published {
		return "draft"
	}
	if event.PublishAt != nil && event.PublishAt.After(now) {
		return "scheduled"
	}
	return "live"
}
