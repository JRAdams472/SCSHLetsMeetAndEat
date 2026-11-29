package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// UpsertContent creates or replaces the content block identified by key.
// On update it refreshes updated_at and replaces updated_by, including with
// NULL when updatedBy is nil.
func (s *Store) UpsertContent(ctx context.Context, key, markdown, html string, updatedBy *int64) (SiteContent, error) {
	if strings.TrimSpace(key) == "" {
		return SiteContent{}, errors.New("content key is required")
	}

	var updater sql.NullInt64
	if updatedBy != nil {
		updater = sql.NullInt64{Int64: *updatedBy, Valid: true}
	}

	const query = `INSERT INTO site_content
		(content_key, content_md, content_html, updated_by)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(content_key) DO UPDATE SET
			content_md = excluded.content_md,
			content_html = excluded.content_html,
			updated_by = excluded.updated_by,
			updated_at = CURRENT_TIMESTAMP
		RETURNING id, content_key, content_md, content_html, updated_by, created_at, updated_at`

	row := s.db.QueryRowContext(ctx, query, key, markdown, html, updater)
	content, err := scanSiteContent(row)
	if err != nil {
		return SiteContent{}, fmt.Errorf("upserting content %q: %w", key, err)
	}
	return content, nil
}

// ContentByKey returns the content block identified by key, or ErrNotFound
// when no such block exists.
func (s *Store) ContentByKey(ctx context.Context, key string) (SiteContent, error) {
	if strings.TrimSpace(key) == "" {
		return SiteContent{}, errors.New("content key is required")
	}

	const query = `SELECT id, content_key, content_md, content_html, updated_by, created_at, updated_at
		FROM site_content
		WHERE content_key = ?`

	content, err := scanSiteContent(s.db.QueryRowContext(ctx, query, key))
	if errors.Is(err, sql.ErrNoRows) {
		return SiteContent{}, ErrNotFound
	}
	if err != nil {
		return SiteContent{}, fmt.Errorf("reading content %q: %w", key, err)
	}
	return content, nil
}

// ListContent returns all content blocks in stable key order.
func (s *Store) ListContent(ctx context.Context) ([]SiteContent, error) {
	const query = `SELECT id, content_key, content_md, content_html, updated_by, created_at, updated_at
		FROM site_content
		ORDER BY content_key ASC, id ASC`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("listing content: %w", err)
	}
	defer rows.Close()

	contents := make([]SiteContent, 0)
	for rows.Next() {
		content, err := scanSiteContent(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning content: %w", err)
		}
		contents = append(contents, content)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing content: %w", err)
	}
	return contents, nil
}

func scanSiteContent(row contentEmailRowScanner) (SiteContent, error) {
	var content SiteContent
	var contentMD sql.NullString
	var contentHTML sql.NullString
	var updatedBy sql.NullInt64
	var createdAt any
	var updatedAt any

	err := row.Scan(
		&content.ID,
		&content.ContentKey,
		&contentMD,
		&contentHTML,
		&updatedBy,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return SiteContent{}, err
	}

	content.ContentMD = contentMD.String
	content.ContentHTML = contentHTML.String
	if updatedBy.Valid {
		id := updatedBy.Int64
		content.UpdatedBy = &id
	}

	content.CreatedAt, err = scanContentEmailSQLiteTime(createdAt)
	if err != nil {
		return SiteContent{}, fmt.Errorf("scanning content created_at: %w", err)
	}
	content.UpdatedAt, err = scanContentEmailSQLiteTime(updatedAt)
	if err != nil {
		return SiteContent{}, fmt.Errorf("scanning content updated_at: %w", err)
	}
	return content, nil
}

type contentEmailRowScanner interface {
	Scan(dest ...any) error
}

func scanContentEmailSQLiteTime(value any) (time.Time, error) {
	switch v := value.(type) {
	case time.Time:
		return v.UTC(), nil
	case string:
		return parseContentEmailSQLiteTime(v)
	case []byte:
		return parseContentEmailSQLiteTime(string(v))
	case nil:
		return time.Time{}, errors.New("timestamp is null")
	default:
		return time.Time{}, fmt.Errorf("unsupported timestamp type %T", value)
	}
}

func scanNullableContentEmailSQLiteTime(value any) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	parsed, err := scanContentEmailSQLiteTime(value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func parseContentEmailSQLiteTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02T15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04",
		"2006-01-02",
	}

	var lastErr error
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed.UTC(), nil
		}
		lastErr = err
	}
	return time.Time{}, fmt.Errorf("parsing timestamp %q: %w", value, lastErr)
}

func formatContentEmailSQLiteTime(value time.Time) string {
	return value.UTC().Format("2006-01-02 15:04:05.000000000")
}
