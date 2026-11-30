package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// CreateSession persists a session. The session ID must already be the hash of
// the opaque bearer token; it is never generated or re-hashed here.
func (s *Store) CreateSession(ctx context.Context, session Session) error {
	if session.ID == "" {
		return errors.New("session id is required")
	}
	if session.UserID <= 0 {
		return errors.New("session user id is required")
	}
	if session.ExpiresAt.IsZero() {
		return errors.New("session expiration is required")
	}

	expiresAt := formatAuthSQLiteTime(session.ExpiresAt)
	if session.CreatedAt.IsZero() {
		_, err := s.db.ExecContext(ctx, `INSERT INTO sessions
			(id, user_id, csrf_token, expires_at, ip_address, user_agent, mfa_verified)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			session.ID, session.UserID, session.CSRFToken, expiresAt,
			session.IPAddress, session.UserAgent, session.MFAVerified)
		if err != nil {
			return fmt.Errorf("creating session: %w", err)
		}
		return nil
	}

	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions
		(id, user_id, csrf_token, created_at, expires_at, ip_address, user_agent, mfa_verified)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		session.ID, session.UserID, session.CSRFToken,
		formatAuthSQLiteTime(session.CreatedAt), expiresAt,
		session.IPAddress, session.UserAgent, session.MFAVerified)
	if err != nil {
		return fmt.Errorf("creating session: %w", err)
	}
	return nil
}

// SessionByID returns the session with the supplied token-hash ID.
func (s *Store) SessionByID(ctx context.Context, id string) (Session, error) {
	session, err := scanSession(s.db.QueryRowContext(ctx, `SELECT id, user_id, csrf_token,
		created_at, expires_at, ip_address, user_agent, mfa_verified
		FROM sessions WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("scanning session: %w", err)
	}
	return session, nil
}

// DeleteSession removes one session by ID.
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting session: %w", err)
	}
	if affected, err := result.RowsAffected(); err != nil {
		return fmt.Errorf("checking deleted session rows: %w", err)
	} else if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteSessionsForUser removes every session belonging to userID. It is not
// an error when the user has no sessions.
func (s *Store) DeleteSessionsForUser(ctx context.Context, userID int64) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", userID); err != nil {
		return fmt.Errorf("deleting sessions for user: %w", err)
	}
	return nil
}

// DeleteExpiredSessions removes sessions whose expiration is at or before
// now. It is not an error when no sessions have expired.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		"DELETE FROM sessions WHERE expires_at <= ?", formatAuthSQLiteTime(now)); err != nil {
		return fmt.Errorf("deleting expired sessions: %w", err)
	}
	return nil
}

func scanSession(scanner storeRowScanner) (Session, error) {
	var (
		session   Session
		createdAt any
		expiresAt any
		ipAddress sql.NullString
		userAgent sql.NullString
		mfa       int64
	)

	err := scanner.Scan(
		&session.ID,
		&session.UserID,
		&session.CSRFToken,
		&createdAt,
		&expiresAt,
		&ipAddress,
		&userAgent,
		&mfa,
	)
	session.MFAVerified = mfa != 0
	if err != nil {
		return Session{}, err
	}

	if ipAddress.Valid {
		session.IPAddress = ipAddress.String
	}
	if userAgent.Valid {
		session.UserAgent = userAgent.String
	}
	session.CreatedAt, err = scanSQLiteTime(createdAt)
	if err != nil {
		return Session{}, fmt.Errorf("scanning created_at: %w", err)
	}
	session.ExpiresAt, err = scanSQLiteTime(expiresAt)
	if err != nil {
		return Session{}, fmt.Errorf("scanning expires_at: %w", err)
	}
	return session, nil
}

// SetSessionMFAVerified marks a session as having completed the second-factor
// ceremony. Called only after a successful passkey assertion or enrollment.
func (s *Store) SetSessionMFAVerified(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE sessions SET mfa_verified = 1 WHERE id = ?", id)
	return err
}

const sessionColumns = `id, user_id, csrf_token, created_at, expires_at, ip_address, user_agent, mfa_verified`

// ListSessionsForUser returns the user's unexpired sessions, newest first,
// so the account holder can review where they are signed in (finding F15).
func (s *Store) ListSessionsForUser(ctx context.Context, userID int64, now time.Time) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+sessionColumns+` FROM sessions
		WHERE user_id = ? AND expires_at > ?
		ORDER BY created_at DESC`, userID, formatAuthSQLiteTime(now))
	if err != nil {
		return nil, fmt.Errorf("listing sessions for user: %w", err)
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning session: %w", err)
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

// DeleteOtherSessionsForUser removes every session belonging to userID except
// keepID — the "sign out all other devices" action. It is not an error when
// no other sessions exist.
func (s *Store) DeleteOtherSessionsForUser(ctx context.Context, userID int64, keepID string) error {
	if _, err := s.db.ExecContext(ctx,
		"DELETE FROM sessions WHERE user_id = ? AND id != ?", userID, keepID); err != nil {
		return fmt.Errorf("deleting other sessions for user: %w", err)
	}
	return nil
}

// DeleteSessionForUser removes one session only when it belongs to userID, so
// members can revoke individual devices without being able to touch anyone
// else's sessions. Returns ErrNotFound when no matching row exists.
func (s *Store) DeleteSessionForUser(ctx context.Context, userID int64, id string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE id = ? AND user_id = ?", id, userID)
	if err != nil {
		return fmt.Errorf("deleting session for user: %w", err)
	}
	if affected, err := result.RowsAffected(); err != nil {
		return fmt.Errorf("checking deleted session rows: %w", err)
	} else if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// EnforceSessionCap keeps at most cap active sessions for userID by deleting
// the oldest excess ones (finding F15). Evicting the oldest — rather than
// rejecting the newest sign-in — means a resident is never locked out of
// their own account for having signed in too many times.
func (s *Store) EnforceSessionCap(ctx context.Context, userID int64, cap int, now time.Time) error {
	if cap <= 0 {
		return nil
	}
	// created_at ties are broken by rowid so the ordering is deterministic:
	// sessions created in the same second would otherwise evict arbitrarily.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE rowid IN (
		SELECT rowid FROM sessions
		WHERE user_id = ? AND expires_at > ?
		ORDER BY created_at DESC, rowid DESC
		LIMIT -1 OFFSET ?)`, userID, formatAuthSQLiteTime(now), cap); err != nil {
		return fmt.Errorf("enforcing session cap: %w", err)
	}
	return nil
}
