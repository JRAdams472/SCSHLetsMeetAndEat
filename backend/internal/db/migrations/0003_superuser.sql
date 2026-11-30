-- 0003_superuser.sql — superuser role and role-management audit trail.
--
-- SQLite cannot alter a CHECK constraint, so the users table is rebuilt.
-- This migration must run with foreign_keys enforcement disabled: dropping
-- users would otherwise cascade-delete dependent rows. The migration runner
-- disables enforcement for the duration of migrations and re-enables it
-- afterwards, and the table is repopulated before the old one is dropped.

CREATE TABLE users_new (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    email         TEXT    NOT NULL UNIQUE,
    password_hash TEXT,
    display_name  TEXT    NOT NULL,
    role          TEXT    NOT NULL DEFAULT 'member'
                          CHECK (role IN ('member', 'host', 'admin', 'superuser')),
    disabled      INTEGER NOT NULL DEFAULT 0,
    email_verified_at DATETIME,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO users_new
    (id, email, password_hash, display_name, role, disabled, email_verified_at, created_at, updated_at)
SELECT
    id, email, password_hash, display_name, role, disabled, email_verified_at, created_at, updated_at
FROM users;

DROP TABLE users;
ALTER TABLE users_new RENAME TO users;

-- An operator's record that they verified a member's identity out of band
-- before promoting them. This is NOT proof of mailbox ownership; that arrives
-- with email verification in a later phase.
CREATE TABLE identity_attestations (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    attested_by INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    method      TEXT    NOT NULL CHECK (method IN ('in-person', 'phone', 'video')),
    note        TEXT,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_identity_attestations_user ON identity_attestations (user_id);

-- Append-only audit trail for privilege and account-state changes. Records
-- never carry credentials, session tokens, or passwords.
CREATE TABLE role_audit_events (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    actor_id           INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    target_id          INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    action             TEXT    NOT NULL
                               CHECK (action IN ('provision', 'promote', 'demote', 'disable', 'enable')),
    old_role           TEXT,
    new_role           TEXT,
    attestation_method TEXT,
    created_at         DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_role_audit_events_target ON role_audit_events (target_id);
CREATE INDEX idx_role_audit_events_created ON role_audit_events (created_at);
