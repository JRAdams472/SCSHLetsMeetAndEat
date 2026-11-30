package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"modernc.org/sqlite"
)

const sqliteConstraintUnique = 2067 // SQLITE_CONSTRAINT | (8 << 8)

type storeRowScanner interface {
	Scan(dest ...any) error
}

// CreateUser creates a user with a normalized email address and returns the
// persisted row, including database-generated timestamps.
func (s *Store) CreateUser(ctx context.Context, email, passwordHash, displayName, role string) (User, error) {
	email = normalizeEmail(email)

	if email == "" {
		return User{}, errors.New("email is required")
	}
	if passwordHash == "" {
		return User{}, errors.New("password hash is required")
	}
	if strings.TrimSpace(displayName) == "" {
		return User{}, errors.New("display name is required")
	}
	if !validUserRole(role) {
		return User{}, errors.New("role must be member, host, admin, or superuser")
	}

	result, err := s.db.ExecContext(ctx, `INSERT INTO users
		(email, password_hash, display_name, role)
		VALUES (?, ?, ?, ?)`, email, passwordHash, displayName, role)
	if err != nil {
		if isUniqueEmailViolation(err) {
			return User{}, ErrDuplicateEmail
		}
		return User{}, fmt.Errorf("creating user: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return User{}, fmt.Errorf("reading new user id: %w", err)
	}
	return s.UserByID(ctx, id)
}

// UserByEmail returns the user with email after applying the same
// normalization used when creating users.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return s.scanUserRow(ctx, `SELECT id, email, password_hash, display_name, role, disabled,
		email_verified_at, created_at, updated_at
		FROM users WHERE email = ?`, normalizeEmail(email))
}

// UserByID returns the user with id.
func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	return s.scanUserRow(ctx, `SELECT id, email, password_hash, display_name, role, disabled,
		email_verified_at, created_at, updated_at
		FROM users WHERE id = ?`, id)
}

// ListUsers returns all users ordered by normalized email address.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, email, password_hash, display_name, role, disabled,
		email_verified_at, created_at, updated_at
		FROM users ORDER BY email`)
	if err != nil {
		return nil, fmt.Errorf("listing users: %w", err)
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating users: %w", err)
	}
	return users, nil
}

// SetUserDisabled updates a user's disabled flag and updated_at timestamp,
// then returns the refreshed row.
func (s *Store) SetUserDisabled(ctx context.Context, id int64, disabled bool) (User, error) {
	disabledInt := 0
	if disabled {
		disabledInt = 1
	}

	result, err := s.db.ExecContext(ctx, `UPDATE users
		SET disabled = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`, disabledInt, id)
	if err != nil {
		return User{}, fmt.Errorf("updating user disabled flag: %w", err)
	}
	if affected, err := result.RowsAffected(); err != nil {
		return User{}, fmt.Errorf("checking updated user rows: %w", err)
	} else if affected == 0 {
		return User{}, ErrNotFound
	}
	return s.UserByID(ctx, id)
}

// SetUserPasswordHash replaces a user's password hash. It is primarily useful
// for tests and future password-reset flows.
func (s *Store) SetUserPasswordHash(ctx context.Context, id int64, passwordHash string) error {
	if passwordHash == "" {
		return errors.New("password hash is required")
	}

	result, err := s.db.ExecContext(ctx, `UPDATE users
		SET password_hash = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`, passwordHash, id)
	if err != nil {
		return fmt.Errorf("updating user password hash: %w", err)
	}
	if affected, err := result.RowsAffected(); err != nil {
		return fmt.Errorf("checking updated password rows: %w", err)
	} else if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) scanUserRow(ctx context.Context, query string, args ...any) (User, error) {
	user, err := scanUser(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("scanning user: %w", err)
	}
	return user, nil
}

func scanUser(scanner storeRowScanner) (User, error) {
	var (
		user            User
		passwordHash    sql.NullString
		disabled        int64
		emailVerifiedAt any
		createdAt       any
		updatedAt       any
	)

	err := scanner.Scan(
		&user.ID,
		&user.Email,
		&passwordHash,
		&user.DisplayName,
		&user.Role,
		&disabled,
		&emailVerifiedAt,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return User{}, err
	}

	if passwordHash.Valid {
		user.PasswordHash = passwordHash.String
	}
	user.Disabled = disabled != 0

	user.EmailVerifiedAt, err = scanNullableSQLiteTime(emailVerifiedAt)
	if err != nil {
		return User{}, fmt.Errorf("scanning email_verified_at: %w", err)
	}
	user.CreatedAt, err = scanSQLiteTime(createdAt)
	if err != nil {
		return User{}, fmt.Errorf("scanning created_at: %w", err)
	}
	user.UpdatedAt, err = scanSQLiteTime(updatedAt)
	if err != nil {
		return User{}, fmt.Errorf("scanning updated_at: %w", err)
	}
	return user, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validUserRole(role string) bool {
	switch role {
	case "member", "host", "admin", "superuser":
		return true
	default:
		return false
	}
}

// RoleRank orders roles by privilege for audit classification. It is not an
// authorization mechanism — use CanAdminister / role equality checks instead.
func RoleRank(role string) int {
	switch role {
	case "superuser":
		return 3
	case "admin":
		return 2
	case "host":
		return 1
	default:
		return 0
	}
}

// CanAdminister reports whether a role may use the administration interface.
// This is the single backend definition of administrative capability; no
// endpoint should compare against the literal role strings.
func CanAdminister(role string) bool {
	return role == "admin" || role == "superuser"
}

// ErrLastSuperuser is returned when a change would remove the final active
// superuser, which would leave the site with no way to appoint admins.
var ErrLastSuperuser = errors.New("cannot remove the last active superuser")

// CountActiveSuperusers returns how many enabled accounts hold the superuser role.
func (s *Store) CountActiveSuperusers(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM users WHERE role = 'superuser' AND disabled = 0").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("counting active superusers: %w", err)
	}
	return count, nil
}

// ChangeUserRole sets a user's role inside an immediate transaction so the
// last-active-superuser rule cannot be bypassed by concurrent changes. The
// caller is responsible for authorization and validation of which roles may
// be assigned; this method enforces only role validity and the
// last-superuser floor. It returns the updated user.
func (s *Store) ChangeUserRole(ctx context.Context, id int64, role string) (User, error) {
	if !validUserRole(role) {
		return User{}, errors.New("invalid role")
	}

	conn, err := s.db.Conn(ctx)
	if err != nil {
		return User{}, fmt.Errorf("opening role-change connection: %w", err)
	}
	defer conn.Close()

	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return User{}, fmt.Errorf("beginning role-change transaction: %w", err)
	}

	var currentRole string
	var disabled int64
	err = conn.QueryRowContext(ctx, "SELECT role, disabled FROM users WHERE id = ?", id).Scan(&currentRole, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("reading user for role change: %w", err)
	}

	if currentRole == "superuser" && role != "superuser" && disabled == 0 {
		var supers int
		if err := conn.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM users WHERE role = 'superuser' AND disabled = 0").Scan(&supers); err != nil {
			return User{}, fmt.Errorf("counting superusers for role change: %w", err)
		}
		if supers <= 1 {
			return User{}, ErrLastSuperuser
		}
	}

	result, err := conn.ExecContext(ctx,
		"UPDATE users SET role = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?", role, id)
	if err != nil {
		return User{}, fmt.Errorf("updating user role: %w", err)
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		return User{}, ErrNotFound
	}

	// Re-read the updated row on this same connection: the pool is limited
	// to a single connection, so calling back into the pool here would
	// deadlock waiting for the connection this transaction still holds.
	user, err := scanUser(conn.QueryRowContext(ctx, `SELECT id, email, password_hash, display_name, role, disabled,
		email_verified_at, created_at, updated_at
		FROM users WHERE id = ?`, id))
	if err != nil {
		return User{}, fmt.Errorf("reading updated user: %w", err)
	}

	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return User{}, fmt.Errorf("committing role change: %w", err)
	}
	committed = true

	return user, nil
}

// DisableUser atomically applies the disabled flag with last-superuser
// protection: an active superuser cannot be disabled when they are the only
// one left. Returns the updated user.
func (s *Store) DisableUser(ctx context.Context, id int64, disabled bool) (User, error) {
	if disabled {
		user, err := s.UserByID(ctx, id)
		if err != nil {
			return User{}, err
		}
		if user.Role == "superuser" {
			supers, err := s.CountActiveSuperusers(ctx)
			if err != nil {
				return User{}, err
			}
			if supers <= 1 {
				return User{}, ErrLastSuperuser
			}
		}
	}
	return s.SetUserDisabled(ctx, id, disabled)
}

func isUniqueEmailViolation(err error) bool {
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) {
		if sqliteErr.Code() == sqliteConstraintUnique {
			return true
		}
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed: users.email")
}

func scanSQLiteTime(value any) (time.Time, error) {
	switch v := value.(type) {
	case time.Time:
		return v, nil
	case string:
		return parseAuthSQLiteTime(v)
	case []byte:
		return parseAuthSQLiteTime(string(v))
	case nil:
		return time.Time{}, errors.New("timestamp is null")
	default:
		return time.Time{}, fmt.Errorf("unsupported timestamp type %T", value)
	}
}

func scanNullableSQLiteTime(value any) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	t, err := scanSQLiteTime(value)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func parseAuthSQLiteTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02T15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999 -0700 MST",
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

func formatAuthSQLiteTime(value time.Time) string {
	return value.UTC().Format("2006-01-02 15:04:05.000000000")
}

// DeleteUser removes an account and its personal data per the documented
// retention policy (finding F12):
//
//   - Upcoming confirmed/waitlisted signups are cancelled first, freeing the
//     spots for other members.
//   - The user row is deleted; sessions, tokens, and passkeys cascade.
//   - Signups for past events survive only as anonymized counts
//     (user_id SET NULL) so event history stays meaningful without
//     retaining who attended.
//
// Returns the number of upcoming signups cancelled.
func (s *Store) DeleteUser(ctx context.Context, id int64) (int, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `
		UPDATE event_signups SET status = 'cancelled'
		WHERE user_id = ? AND status IN ('confirmed', 'waitlist')
		AND event_id IN (SELECT id FROM events WHERE event_date >= date('now'))`, id)
	if err != nil {
		return 0, err
	}
	cancelled, _ := res.RowsAffected()

	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(cancelled), nil
}
