// Package store implements the SQLite persistence layer for the domain model.
package store

import (
	"database/sql"
	"errors"
	"time"
)

var (
	// ErrNotFound is returned when a requested row does not exist.
	ErrNotFound = errors.New("not found")
	// ErrDuplicateEmail is returned when registering an existing email address.
	ErrDuplicateEmail = errors.New("email address is already registered")
	// ErrCapacityExceeded is returned when a signup would exceed event capacity.
	ErrCapacityExceeded = errors.New("event capacity exceeded")
	// ErrDuplicateSignup is returned when a user already has an active signup.
	ErrDuplicateSignup = errors.New("user is already signed up for this event")
	// ErrEventUnavailable is returned when an event is not open for signup.
	ErrEventUnavailable = errors.New("event is not open for signup")
)

// Store provides access to all application persistence.
type Store struct {
	db *sql.DB
}

// New creates a Store backed by db.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// DB exposes the underlying database for integration tests and careful
// transactional operations inside this package.
func (s *Store) DB() *sql.DB {
	return s.db
}

// User is a registered site user. PasswordHash is never serialized to JSON.
type User struct {
	ID              int64      `json:"id"`
	Email           string     `json:"email"`
	PasswordHash    string     `json:"-"`
	DisplayName     string     `json:"display_name"`
	Role            string     `json:"role"`
	Disabled        bool       `json:"disabled"`
	EmailVerifiedAt *time.Time `json:"email_verified_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// Session is the server-side record for a login session. ID is the hash of
// the opaque bearer token, not the token itself.
type Session struct {
	ID        string    `json:"-"`
	UserID    int64     `json:"user_id"`
	CSRFToken string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	IPAddress string    `json:"-"`
	UserAgent string    `json:"-"`
	// MFAVerified records that the second-factor ceremony completed on this
	// session. Privileged accounts cannot use the admin area without it.
	MFAVerified bool `json:"mfa_verified"`
}

// Event is a club event with Markdown source and sanitized rendered HTML.
type Event struct {
	ID              int64      `json:"id"`
	Title           string     `json:"title"`
	BannerImage     string     `json:"banner_image,omitempty"`
	EventDate       string     `json:"event_date"`
	StartTime       string     `json:"start_time,omitempty"`
	EndTime         string     `json:"end_time,omitempty"`
	DescriptionMD   string     `json:"description_md,omitempty"`
	DescriptionHTML string     `json:"description_html,omitempty"`
	Location        string     `json:"location,omitempty"`
	HostName        string     `json:"host_name,omitempty"`
	HostContact     string     `json:"host_contact,omitempty"`
	Capacity        int        `json:"capacity"`
	Published       bool       `json:"published"`
	PublishAt       *time.Time `json:"publish_at,omitempty"`
	SignupCount     int        `json:"signup_count"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// Signup is a user's confirmed/waitlisted/cancelled event signup.
type Signup struct {
	ID        int64     `json:"id"`
	EventID   int64     `json:"event_id"`
	UserID    *int64    `json:"user_id,omitempty"`
	GuestName string    `json:"guest_name,omitempty"`
	PartySize int       `json:"party_size"`
	Status    string    `json:"status"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SiteContent is an editable CMS content block.
type SiteContent struct {
	ID          int64     `json:"id"`
	ContentKey  string    `json:"content_key"`
	ContentMD   string    `json:"content_md"`
	ContentHTML string    `json:"content_html"`
	UpdatedBy   *int64    `json:"updated_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// EmailJob is a queued outbound email.
type EmailJob struct {
	ID          int64      `json:"id"`
	EventID     *int64     `json:"event_id,omitempty"`
	SignupID    *int64     `json:"signup_id,omitempty"`
	ToAddress   string     `json:"to_address"`
	Subject     string     `json:"subject"`
	Body        string     `json:"body"`
	Status      string     `json:"status"`
	Attempts    int        `json:"attempts"`
	ScheduledAt time.Time  `json:"scheduled_at"`
	SentAt      *time.Time `json:"sent_at,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}
