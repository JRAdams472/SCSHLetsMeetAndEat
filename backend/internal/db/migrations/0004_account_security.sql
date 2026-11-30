-- 0004_account_security.sql — single-use verification/reset tokens and
-- passkey credentials (security phase 2).

-- Short-lived, single-use tokens for email verification and password reset.
-- Only the SHA-256 hash of the token is stored; the raw token exists only in
-- the emailed or operator-delivered link. Redemption is atomic so a token
-- cannot be used twice even under concurrent requests.
CREATE TABLE verification_tokens (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  TEXT    NOT NULL UNIQUE,
    purpose     TEXT    NOT NULL CHECK (purpose IN ('verify-email', 'password-reset')),
    expires_at  DATETIME NOT NULL,
    used_at     DATETIME,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Set when a superuser issued the token through operator-assisted
    -- recovery rather than the member requesting it themselves.
    created_by  INTEGER REFERENCES users (id) ON DELETE SET NULL
);

CREATE INDEX idx_verification_tokens_user ON verification_tokens (user_id, purpose);

-- Passkey (WebAuthn) credentials. Members of the admin and superuser roles
-- must present a passkey after their password at sign-in; members may
-- enroll optionally in a later phase.
CREATE TABLE passkey_credentials (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    credential_id BLOB   NOT NULL UNIQUE,
    public_key   BLOB    NOT NULL,
    sign_count   INTEGER NOT NULL DEFAULT 0,
    -- human label so people can tell their devices apart ("Margaret's laptop")
    label        TEXT    NOT NULL DEFAULT '',
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_used_at DATETIME
);

CREATE INDEX idx_passkey_credentials_user ON passkey_credentials (user_id);

-- Whether the session completed the second-factor ceremony. Privileged
-- accounts may not use the admin area on a password-only session.
ALTER TABLE sessions ADD COLUMN mfa_verified INTEGER NOT NULL DEFAULT 0;
