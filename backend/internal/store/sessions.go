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
