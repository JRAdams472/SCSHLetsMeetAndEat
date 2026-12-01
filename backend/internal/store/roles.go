package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Attestation methods an operator may record when promoting a member. These
// describe out-of-band identity verification only; they are not proof of
// mailbox ownership.
var validAttestationMethods = map[string]bool{
	"in-person": true,
	"phone":     true,
	"video":     true,
}

// ValidAttestationMethod reports whether method is an accepted identity
// attestation method.
func ValidAttestationMethod(method string) bool {
	return validAttestationMethods[method]
}

// IdentityAttestation records that an operator verified a member's identity
// out of band. Created once per promotion; never proof of email ownership.
type IdentityAttestation struct {
	ID         int64  `json:"id"`
	UserID     int64  `json:"user_id"`
	AttestedBy int64  `json:"attested_by"`
	Method     string `json:"method"`
	Note       string `json:"note,omitempty"`
}

// CreateIdentityAttestation inserts an attestation row.
func (s *Store) CreateIdentityAttestation(ctx context.Context, att IdentityAttestation) error {
	if att.UserID <= 0 || att.AttestedBy <= 0 {
		return errors.New("attestation user and operator are required")
	}
	if !ValidAttestationMethod(att.Method) {
		return errors.New("invalid attestation method")
	}
	if len(att.Note) > 500 {
		return errors.New("attestation note is too long")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO identity_attestations
		(user_id, attested_by, method, note) VALUES (?, ?, ?, ?)`,
		att.UserID, att.AttestedBy, att.Method, att.Note)
	if err != nil {
		return fmt.Errorf("creating identity attestation: %w", err)
	}
	return nil
}

// RoleAuditEvent is one append-only record of a privilege or account-state
// change. It never contains credentials, tokens, or passwords.
type RoleAuditEvent struct {
	ID                int64  `json:"id"`
	ActorID           int64  `json:"actor_id"`
	TargetID          int64  `json:"target_id"`
	Action            string `json:"action"`
	OldRole           string `json:"old_role,omitempty"`
	NewRole           string `json:"new_role,omitempty"`
	AttestationMethod string `json:"attestation_method,omitempty"`
}

// CreateRoleAuditEvent appends an audit record. action must be one of
// provision, promote, demote, disable, enable, delete_account,
// self_delete_account, reset_link_issued, passkey_enrolled, passkey_removed.
func (s *Store) CreateRoleAuditEvent(ctx context.Context, ev RoleAuditEvent) error {
	if ev.ActorID <= 0 || ev.TargetID <= 0 {
		return errors.New("audit actor and target are required")
	}
	switch ev.Action {
	case "provision", "promote", "demote", "disable", "enable",
		"delete_account", "self_delete_account",
		"reset_link_issued", "passkey_enrolled", "passkey_removed":
	default:
		return errors.New("invalid audit action")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO role_audit_events
		(actor_id, target_id, action, old_role, new_role, attestation_method)
		VALUES (?, ?, ?, ?, ?, ?)`,
		ev.ActorID, ev.TargetID, ev.Action,
		nullIfEmpty(ev.OldRole), nullIfEmpty(ev.NewRole), nullIfEmpty(ev.AttestationMethod))
	if err != nil {
		return fmt.Errorf("creating role audit event: %w", err)
	}
	return nil
}

// ListRoleAuditEvents returns audit records newest-first, bounded for display.
func (s *Store) ListRoleAuditEvents(ctx context.Context, limit int) ([]RoleAuditEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, actor_id, target_id, action,
		COALESCE(old_role, ''), COALESCE(new_role, ''), COALESCE(attestation_method, '')
		FROM role_audit_events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("listing role audit events: %w", err)
	}
	defer rows.Close()

	events := make([]RoleAuditEvent, 0)
	for rows.Next() {
		var ev RoleAuditEvent
		if err := rows.Scan(&ev.ID, &ev.ActorID, &ev.TargetID, &ev.Action,
			&ev.OldRole, &ev.NewRole, &ev.AttestationMethod); err != nil {
			return nil, fmt.Errorf("scanning role audit event: %w", err)
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}

func nullIfEmpty(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

// RoleAuditEventDetail is an audit record joined with whatever actor and
// target identity rows still exist. Deleted accounts leave no row to join,
// so the email and display name are simply empty — the numeric ids in the
// audit record itself are the durable evidence.
type RoleAuditEventDetail struct {
	RoleAuditEvent
	ActorEmail  string `json:"actor_email,omitempty"`
	ActorName   string `json:"actor_name,omitempty"`
	TargetEmail string `json:"target_email,omitempty"`
	TargetName  string `json:"target_name,omitempty"`
	CreatedAt   string `json:"created_at"`
}

// ListRoleAuditEventDetails returns audit records newest-first with actor
// and target identity details joined in where the users still exist.
func (s *Store) ListRoleAuditEventDetails(ctx context.Context, limit int) ([]RoleAuditEventDetail, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.actor_id, e.target_id, e.action,
		COALESCE(e.old_role, ''), COALESCE(e.new_role, ''), COALESCE(e.attestation_method, ''),
		COALESCE(a.email, ''), COALESCE(a.display_name, ''),
		COALESCE(t.email, ''), COALESCE(t.display_name, ''),
		CAST(e.created_at AS TEXT)
		FROM role_audit_events e
		LEFT JOIN users a ON a.id = e.actor_id
		LEFT JOIN users t ON t.id = e.target_id
		ORDER BY e.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("listing role audit event details: %w", err)
	}
	defer rows.Close()

	events := make([]RoleAuditEventDetail, 0)
	for rows.Next() {
		var ev RoleAuditEventDetail
		if err := rows.Scan(&ev.ID, &ev.ActorID, &ev.TargetID, &ev.Action,
			&ev.OldRole, &ev.NewRole, &ev.AttestationMethod,
			&ev.ActorEmail, &ev.ActorName, &ev.TargetEmail, &ev.TargetName,
			&ev.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning role audit event detail: %w", err)
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}
