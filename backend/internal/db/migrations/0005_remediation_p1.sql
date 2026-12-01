-- 0005_remediation_p1.sql — full WebAuthn credential persistence and
-- expanded audit actions (deep-dive remediation phase 1).

-- WebAuthn v0.18 expects the complete credential record to be persisted:
-- authenticator flags (including backup eligibility/state), attestation
-- type/format, transports, and authenticator metadata. Without these, the
-- library rejects sign-ins from backup-eligible passkeys (most synced
-- phone/password-manager passkeys) and clone detection is weakened.
-- credential_json holds the library-serialized credential record; it is
-- rewritten after every successful assertion with the updated counter and
-- flags. Rows enrolled before this column existed fall back to the legacy
-- reconstruction and self-heal on their next successful sign-in.
ALTER TABLE passkey_credentials ADD COLUMN credential_json BLOB;

-- SQLite cannot alter a CHECK constraint, so the audit table is rebuilt
-- with the expanded action set. The new actions cover account deletion
-- (previously rejected by the whitelist and silently dropped) and
-- security-sensitive credential/recovery events.
-- The audit trail is append-only evidence: rows must survive the deletion
-- of the accounts they describe. The previous schema referenced users with
-- ON DELETE CASCADE, which both erased audit history when a user was
-- deleted and made it impossible to record a deletion at all (the actor no
-- longer existed by the time the row was written). actor_id and target_id
-- are now plain integers — they are historical references, not live links.
CREATE TABLE role_audit_events_new (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    actor_id           INTEGER NOT NULL,
    target_id          INTEGER NOT NULL,
    action             TEXT    NOT NULL
                               CHECK (action IN ('provision', 'promote', 'demote', 'disable', 'enable',
                                                 'delete_account', 'self_delete_account',
                                                 'reset_link_issued', 'passkey_enrolled', 'passkey_removed')),
    old_role           TEXT,
    new_role           TEXT,
    attestation_method TEXT,
    created_at         DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO role_audit_events_new
    (id, actor_id, target_id, action, old_role, new_role, attestation_method, created_at)
SELECT
    id, actor_id, target_id, action, old_role, new_role, attestation_method, created_at
FROM role_audit_events;

DROP TABLE role_audit_events;
ALTER TABLE role_audit_events_new RENAME TO role_audit_events;

CREATE INDEX idx_role_audit_events_target ON role_audit_events (target_id);
CREATE INDEX idx_role_audit_events_created ON role_audit_events (created_at);
