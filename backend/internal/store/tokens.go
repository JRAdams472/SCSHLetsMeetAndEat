package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Verification token purposes. verify-email proves control of the mailbox;
// password-reset authorizes exactly one password change.
const (
	PurposeVerifyEmail   = "verify-email"
	PurposePasswordReset = "password-reset"
)

// CreateVerificationToken stores the hash of a single-use token for user.
// The raw token is never stored — it exists only in the link handed to the
// member. Any previous unused tokens for the same purpose are consumed so
// only the newest link works.
func (s *Store) CreateVerificationToken(ctx context.Context, userID int64, tokenHash, purpose string, expiresAt time.Time, createdBy *int64) error {
	if userID <= 0 || tokenHash == "" {
		return errors.New("user and token are required")
	}
	if purpose != PurposeVerifyEmail && purpose != PurposePasswordReset {
		return errors.New("invalid token purpose")
	}

	if _, err := s.db.ExecContext(ctx,
		"UPDATE verification_tokens SET used_at = CURRENT_TIMESTAMP WHERE user_id = ? AND purpose = ? AND used_at IS NULL",
		userID, purpose); err != nil {
		return fmt.Errorf("consuming previous tokens: %w", err)
	}

	_, err := s.db.ExecContext(ctx, `INSERT INTO verification_tokens
		(user_id, token_hash, purpose, expires_at, created_by)
		VALUES (?, ?, ?, ?, ?)`,
		userID, tokenHash, purpose, formatAuthSQLiteTime(expiresAt.UTC()), createdBy)
	if err != nil {
		return fmt.Errorf("creating verification token: %w", err)
	}
	return nil
}

// RedeemVerificationToken atomically marks a token used and returns the
// owning user id. It fails — even under concurrent redemption — when the
// token is unknown, already used, or expired for the given purpose.
func (s *Store) RedeemVerificationToken(ctx context.Context, tokenHash, purpose string, now time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE verification_tokens
		SET used_at = CURRENT_TIMESTAMP
		WHERE token_hash = ? AND purpose = ? AND used_at IS NULL AND expires_at > ?`,
		tokenHash, purpose, formatAuthSQLiteTime(now.UTC()))
	if err != nil {
		return 0, fmt.Errorf("redeeming verification token: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil || affected == 0 {
		return 0, ErrNotFound
	}

	var userID int64
	if err := s.db.QueryRowContext(ctx,
		"SELECT user_id FROM verification_tokens WHERE token_hash = ?", tokenHash).Scan(&userID); err != nil {
		return 0, fmt.Errorf("reading redeemed token owner: %w", err)
	}
	return userID, nil
}

// VerificationTokenIssuer returns the operator who created the token, or
// nil when the member requested it themselves through the emailed flow.
// Redemption consumes the token but the row remains, so this stays
// answerable after use. It matters because only a self-requested —
// therefore email-delivered — reset token proves mailbox ownership.
func (s *Store) VerificationTokenIssuer(ctx context.Context, tokenHash string) (*int64, error) {
	var createdBy sql.NullInt64
	err := s.db.QueryRowContext(ctx,
		"SELECT created_by FROM verification_tokens WHERE token_hash = ?", tokenHash).Scan(&createdBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reading token issuer: %w", err)
	}
	if !createdBy.Valid {
		return nil, nil
	}
	id := createdBy.Int64
	return &id, nil
}

// MarkEmailVerified records that the address owner proved control of the
// mailbox by redeeming a verification token. This is the ONLY path that may
// set email_verified_at — operator attestation never marks it, because
// attestation is not proof of mailbox ownership.
func (s *Store) MarkEmailVerified(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE users SET email_verified_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE id = ?", userID)
	return err
}

// HasIdentityAttestation reports whether any operator has attested the
// member's identity out of band. Attestation is an alternative identity
// verification path for sign-in when email is unavailable; it never
// substitutes for mailbox ownership.
func (s *Store) HasIdentityAttestation(ctx context.Context, userID int64) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM identity_attestations WHERE user_id = ?", userID).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("checking attestations: %w", err)
	}
	return count > 0, nil
}

// IdentityVerifiedForSignIn reports whether the account may sign in: either
// the mailbox is verified, or an operator attested the member's identity.
func (s *Store) IdentityVerifiedForSignIn(ctx context.Context, user User) (bool, error) {
	if user.EmailVerifiedAt != nil {
		return true, nil
	}
	return s.HasIdentityAttestation(ctx, user.ID)
}

// passkey credential row.
type PasskeyCredential struct {
	ID           int64
	UserID       int64
	CredentialID []byte
	PublicKey    []byte
	SignCount    int64
	Label        string
	// CredentialJSON is the full WebAuthn credential record serialized by
	// the go-webauthn library (flags, attestation metadata, transports).
	// It is nil only for rows enrolled before the record was persisted;
	// those rows self-heal on their next successful sign-in.
	CredentialJSON []byte
	CreatedAt      time.Time
	LastUsedAt     *time.Time
}

// CreatePasskeyCredential stores a newly enrolled credential.
func (s *Store) CreatePasskeyCredential(ctx context.Context, cred PasskeyCredential) error {
	if cred.UserID <= 0 || len(cred.CredentialID) == 0 || len(cred.PublicKey) == 0 {
		return errors.New("credential user, id, and public key are required")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO passkey_credentials
		(user_id, credential_id, public_key, sign_count, label, credential_json)
		VALUES (?, ?, ?, ?, ?, ?)`,
		cred.UserID, cred.CredentialID, cred.PublicKey, cred.SignCount, cred.Label, cred.CredentialJSON)
	if err != nil {
		if isUniqueEmailViolation(err) {
			return errors.New("this passkey is already registered")
		}
		return fmt.Errorf("storing passkey: %w", err)
	}
	return nil
}

// PasskeysForUser returns all credentials for a user, for authentication.
func (s *Store) PasskeysForUser(ctx context.Context, userID int64) ([]PasskeyCredential, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, user_id, credential_id, public_key, sign_count, label, credential_json, created_at, last_used_at
		FROM passkey_credentials WHERE user_id = ?`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing passkeys: %w", err)
	}
	defer rows.Close()

	creds := make([]PasskeyCredential, 0)
	for rows.Next() {
		var c PasskeyCredential
		var createdAt, lastUsed any
		if err := rows.Scan(&c.ID, &c.UserID, &c.CredentialID, &c.PublicKey, &c.SignCount, &c.Label, &c.CredentialJSON, &createdAt, &lastUsed); err != nil {
			return nil, fmt.Errorf("scanning passkey: %w", err)
		}
		var err2 error
		c.CreatedAt, err2 = scanSQLiteTime(createdAt)
		if err2 != nil {
			return nil, err2
		}
		c.LastUsedAt, err2 = scanNullableSQLiteTime(lastUsed)
		if err2 != nil {
			return nil, err2
		}
		creds = append(creds, c)
	}
	return creds, rows.Err()
}

// PasskeyByCredentialID finds one credential by its WebAuthn credential id.
func (s *Store) PasskeyByCredentialID(ctx context.Context, credentialID []byte) (PasskeyCredential, error) {
	var c PasskeyCredential
	var createdAt, lastUsed any
	err := s.db.QueryRowContext(ctx, `SELECT id, user_id, credential_id, public_key, sign_count, label, credential_json, created_at, last_used_at
		FROM passkey_credentials WHERE credential_id = ?`, credentialID).
		Scan(&c.ID, &c.UserID, &c.CredentialID, &c.PublicKey, &c.SignCount, &c.Label, &c.CredentialJSON, &createdAt, &lastUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return PasskeyCredential{}, ErrNotFound
	}
	if err != nil {
		return PasskeyCredential{}, fmt.Errorf("reading passkey: %w", err)
	}
	var err2 error
	c.CreatedAt, err2 = scanSQLiteTime(createdAt)
	if err2 != nil {
		return PasskeyCredential{}, err2
	}
	c.LastUsedAt, err2 = scanNullableSQLiteTime(lastUsed)
	if err2 != nil {
		return PasskeyCredential{}, err2
	}
	return c, nil
}

// UpdatePasskeySignCount records the authenticator's signature counter after
// a successful ceremony.
func (s *Store) UpdatePasskeySignCount(ctx context.Context, id int64, signCount int64) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE passkey_credentials SET sign_count = ?, last_used_at = CURRENT_TIMESTAMP WHERE id = ?",
		signCount, id)
	return err
}

// UpdatePasskeyCredential rewrites the full credential record after a
// successful assertion: the library returns an updated record with the new
// signature counter and authenticator flags, and persisting it wholesale is
// what keeps backup-eligibility validation and clone detection accurate.
func (s *Store) UpdatePasskeyCredential(ctx context.Context, id int64, signCount int64, credentialJSON []byte) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE passkey_credentials SET sign_count = ?, credential_json = ?, last_used_at = CURRENT_TIMESTAMP WHERE id = ?",
		signCount, credentialJSON, id)
	return err
}

// HasRecentIdentityAttestation reports whether an operator attested the
// member's identity within the given window ending at now. A fresh
// attestation is the operator-assisted recovery path for members who lost
// every passkey: it lets them enroll a replacement without first verifying
// a passkey they no longer hold.
func (s *Store) HasRecentIdentityAttestation(ctx context.Context, userID int64, since time.Time) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM identity_attestations WHERE user_id = ? AND created_at >= ?",
		userID, formatAuthSQLiteTime(since.UTC())).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("checking recent attestations: %w", err)
	}
	return count > 0, nil
}

// CountPasskeys reports how many credentials a user has enrolled.
func (s *Store) CountPasskeys(ctx context.Context, userID int64) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM passkey_credentials WHERE user_id = ?", userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("counting passkeys: %w", err)
	}
	return count, nil
}

// DeletePasskeyForUser removes one credential owned by userID. Ownership is
// part of the lookup so one member cannot remove another's passkey.
func (s *Store) DeletePasskeyForUser(ctx context.Context, userID, id int64) error {
	result, err := s.db.ExecContext(ctx,
		"DELETE FROM passkey_credentials WHERE id = ? AND user_id = ?", id, userID)
	if err != nil {
		return fmt.Errorf("deleting passkey: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking deleted passkey rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
