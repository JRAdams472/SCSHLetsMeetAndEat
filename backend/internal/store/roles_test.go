package store

import (
	"context"
	"strings"
	"testing"
)

func mustCreateUser(t *testing.T, st *Store, email, role string) User {
	t.Helper()
	user, err := st.CreateUser(context.Background(), email, "hash", "Test User", role)
	if err != nil {
		t.Fatalf("creating user %s: %v", email, err)
	}
	return user
}

func TestValidAttestationMethod(t *testing.T) {
	for _, method := range []string{"in-person", "phone", "video"} {
		if !ValidAttestationMethod(method) {
			t.Errorf("method %q should be valid", method)
		}
	}
	for _, method := range []string{"", "email", "carrier-pigeon", "IN-PERSON"} {
		if ValidAttestationMethod(method) {
			t.Errorf("method %q should be invalid", method)
		}
	}
}

func TestRoleRankAndCanAdminister(t *testing.T) {
	if RoleRank("superuser") <= RoleRank("admin") || RoleRank("admin") <= RoleRank("member") {
		t.Error("role ranks must order superuser > admin > member")
	}
	if RoleRank("member") != RoleRank("unknown") {
		t.Error("unknown roles rank with member")
	}
	if !CanAdminister("admin") || !CanAdminister("superuser") {
		t.Error("admin and superuser must administer")
	}
	if CanAdminister("member") || CanAdminister("host") || CanAdminister("") {
		t.Error("member, host and empty roles must not administer")
	}
}

func TestCreateIdentityAttestationValidation(t *testing.T) {
	st := newAuthTestStore(t)
	ctx := context.Background()

	user := mustCreateUser(t, st, "member@example.com", "member")
	operator := mustCreateUser(t, st, "root@example.com", "superuser")

	for _, att := range []IdentityAttestation{
		{UserID: 0, AttestedBy: operator.ID, Method: "in-person"},
		{UserID: user.ID, AttestedBy: 0, Method: "in-person"},
		{UserID: user.ID, AttestedBy: operator.ID, Method: "bogus"},
		{UserID: user.ID, AttestedBy: operator.ID, Method: "in-person", Note: strings.Repeat("x", 501)},
	} {
		if err := st.CreateIdentityAttestation(ctx, att); err == nil {
			t.Errorf("attestation %+v should be rejected", att)
		}
	}

	if err := st.CreateIdentityAttestation(ctx, IdentityAttestation{
		UserID: user.ID, AttestedBy: operator.ID, Method: "in-person", Note: "met at the clubhouse",
	}); err != nil {
		t.Fatalf("valid attestation rejected: %v", err)
	}

	var count int
	if err := st.db.QueryRow("SELECT COUNT(*) FROM identity_attestations WHERE user_id = ?", user.ID).Scan(&count); err != nil {
		t.Fatalf("counting attestations: %v", err)
	}
	if count != 1 {
		t.Errorf("attestation count = %d, want 1", count)
	}
}

func TestRoleAuditEventValidationAndListing(t *testing.T) {
	st := newAuthTestStore(t)
	ctx := context.Background()

	user := mustCreateUser(t, st, "member@example.com", "member")

	for _, ev := range []RoleAuditEvent{
		{ActorID: 0, TargetID: user.ID, Action: "promote"},
		{ActorID: user.ID, TargetID: 0, Action: "promote"},
		{ActorID: user.ID, TargetID: user.ID, Action: "bogus"},
	} {
		if err := st.CreateRoleAuditEvent(ctx, ev); err == nil {
			t.Errorf("audit event %+v should be rejected", ev)
		}
	}

	// Valid events, oldest to newest.
	for _, action := range []string{"provision", "promote", "demote"} {
		if err := st.CreateRoleAuditEvent(ctx, RoleAuditEvent{
			ActorID: user.ID, TargetID: user.ID, Action: action,
			OldRole: "member", NewRole: "admin", AttestationMethod: "in-person",
		}); err != nil {
			t.Fatalf("valid audit event %q rejected: %v", action, err)
		}
	}

	events, err := st.ListRoleAuditEvents(ctx, 0) // invalid limit falls back to default
	if err != nil {
		t.Fatalf("listing audit events: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("audit events = %d, want 3", len(events))
	}
	// Newest first.
	if events[0].Action != "demote" || events[2].Action != "provision" {
		t.Errorf("audit events not newest-first: %q then %q", events[0].Action, events[2].Action)
	}
	if events[0].AttestationMethod != "in-person" || events[0].OldRole != "member" {
		t.Errorf("audit event detail lost: %+v", events[0])
	}

	// Bounded listing.
	limited, err := st.ListRoleAuditEvents(ctx, 1)
	if err != nil || len(limited) != 1 {
		t.Errorf("limited listing = %d, %v; want 1", len(limited), err)
	}
}

func TestChangeUserRoleValidationAndProtection(t *testing.T) {
	st := newAuthTestStore(t)
	ctx := context.Background()

	user := mustCreateUser(t, st, "member@example.com", "member")

	if _, err := st.ChangeUserRole(ctx, user.ID, "overlord"); err == nil {
		t.Error("invalid role accepted")
	}
	if _, err := st.ChangeUserRole(ctx, 9999, "admin"); err != ErrNotFound {
		t.Errorf("missing user error = %v, want ErrNotFound", err)
	}

	updated, err := st.ChangeUserRole(ctx, user.ID, "admin")
	if err != nil {
		t.Fatalf("valid role change failed: %v", err)
	}
	if updated.Role != "admin" {
		t.Errorf("role = %q, want admin", updated.Role)
	}

	// The last-superuser floor: make them the only superuser, then demotion
	// must fail.
	if _, err := st.ChangeUserRole(ctx, user.ID, "superuser"); err != nil {
		t.Fatalf("promoting to superuser failed: %v", err)
	}
	if _, err := st.ChangeUserRole(ctx, user.ID, "member"); err != ErrLastSuperuser {
		t.Errorf("demoting last superuser error = %v, want ErrLastSuperuser", err)
	}

	// With a second active superuser, demotion is allowed again.
	second := mustCreateUser(t, st, "second@example.com", "superuser")
	if _, err := st.ChangeUserRole(ctx, user.ID, "member"); err != nil {
		t.Fatalf("demoting one of two superusers failed: %v", err)
	}
	_ = second
}

func TestDisableUserSuperuserProtection(t *testing.T) {
	st := newAuthTestStore(t)
	ctx := context.Background()

	super := mustCreateUser(t, st, "root@example.com", "superuser")

	if _, err := st.DisableUser(ctx, super.ID, true); err != ErrLastSuperuser {
		t.Errorf("disabling last superuser error = %v, want ErrLastSuperuser", err)
	}

	// Re-enabling never triggers the protection, and ordinary members are unaffected.
	member := mustCreateUser(t, st, "member@example.com", "member")
	disabled, err := st.DisableUser(ctx, member.ID, true)
	if err != nil || !disabled.Disabled {
		t.Errorf("disabling member = %v, %v", disabled.Disabled, err)
	}

	// A second active superuser lifts the floor.
	mustCreateUser(t, st, "second@example.com", "superuser")
	disabledSuper, err := st.DisableUser(ctx, super.ID, true)
	if err != nil {
		t.Fatalf("disabling one of two superusers failed: %v", err)
	}
	if !disabledSuper.Disabled {
		t.Error("superuser should be disabled")
	}

	if _, err := st.DisableUser(ctx, 9999, true); err != ErrNotFound {
		t.Errorf("disabling missing user error = %v, want ErrNotFound", err)
	}
}

func TestCountActiveSuperusers(t *testing.T) {
	st := newAuthTestStore(t)
	ctx := context.Background()

	if count, err := st.CountActiveSuperusers(ctx); err != nil || count != 0 {
		t.Errorf("initial count = %d, %v; want 0", count, err)
	}
	super := mustCreateUser(t, st, "root@example.com", "superuser")
	if count, _ := st.CountActiveSuperusers(ctx); count != 1 {
		t.Errorf("count after provision = %d, want 1", count)
	}
	// Disabled superusers do not count.
	mustCreateUser(t, st, "second@example.com", "superuser")
	if _, err := st.DisableUser(ctx, super.ID, true); err != nil {
		t.Fatalf("disabling: %v", err)
	}
	if count, _ := st.CountActiveSuperusers(ctx); count != 1 {
		t.Errorf("count after disable = %d, want 1 (disabled must not count)", count)
	}
}

func TestNullIfEmpty(t *testing.T) {
	if nullIfEmpty("").Valid {
		t.Error("empty string must produce NULL")
	}
	if got := nullIfEmpty("x"); !got.Valid || got.String != "x" {
		t.Error("non-empty string must produce a valid value")
	}
}
