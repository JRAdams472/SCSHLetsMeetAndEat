package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

// --- requireSuperuser enforces MFA (deep-dive finding: role changes must
// never be possible on a password-only session) ---

func TestSuperuserRoleChangesRequireMFAVerifiedSession(t *testing.T) {
	h := newHarness(t)
	super := h.client()
	superAuth := super.mustRegister("mfa-super@example.com", "Superuser")
	h.setRole(superAuth.User.ID, "superuser")

	target := h.client()
	targetAuth := target.mustRegister("mfa-target@example.com", "Target")

	// A fresh password-only sign-in: no passkey ceremony has completed.
	passwordOnly := h.client()
	loginResp, _ := passwordOnly.login("mfa-super@example.com", testPassword)
	requireStatus(t, loginResp, http.StatusOK)

	roleChange := passwordOnly.doJSON(http.MethodPost, adminUserPath(targetAuth.User.ID)+"/role", map[string]any{
		"role":               "admin",
		"attestation_method": "in-person",
	}, true)
	requireStatus(t, roleChange, http.StatusForbidden)
	if code := errorCode(t, roleChange); code != "mfa_required" {
		t.Fatalf("code = %q, want mfa_required", code)
	}

	// After the second factor the same operation proceeds past the MFA gate
	// (it may still fail for unrelated validation, but never with mfa_required).
	h.elevateMFA(superAuth.User.ID)
	elevated := passwordOnly.doJSON(http.MethodPost, adminUserPath(targetAuth.User.ID)+"/role", map[string]any{
		"role":               "admin",
		"attestation_method": "in-person",
	}, true)
	if elevated.Status == http.StatusForbidden && errorCode(t, elevated) == "mfa_required" {
		t.Fatal("MFA-verified superuser session must not hit the MFA gate")
	}
}

// --- Operator reset links: restricted to attested ordinary members ---

func TestResetLinkRejectedForPrivilegedTargets(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	adminAuth := admin.mustRegisterAdmin("reset-admin@example.com", "Admin")

	// Even with an attestation on file, a privileged target is refused:
	// administrator recovery is the documented offline path, never a link
	// another person can see.
	if err := h.store.CreateIdentityAttestation(context.Background(), store.IdentityAttestation{
		UserID: adminAuth.User.ID, AttestedBy: adminAuth.User.ID, Method: "in-person",
	}); err != nil {
		t.Fatalf("attest: %v", err)
	}
	resp := admin.doJSON(http.MethodPost, adminUserPath(adminAuth.User.ID)+"/reset-link", map[string]any{}, true)
	requireStatus(t, resp, http.StatusForbidden)
	if code := errorCode(t, resp); code != "forbidden" {
		t.Fatalf("code = %q, want forbidden", code)
	}

	// Same protection for a superuser target.
	super := h.client()
	superAuth := super.mustRegisterSuperuser("reset-super@example.com", "Super")
	resp = admin.doJSON(http.MethodPost, adminUserPath(superAuth.User.ID)+"/reset-link", map[string]any{}, true)
	requireStatus(t, resp, http.StatusForbidden)
}

func TestResetLinkRequiresPriorAttestation(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin("reset-attest-admin@example.com", "Admin")

	member := h.client()
	memberResp, _ := member.register("unattested@example.com", testPassword, "Unattested")
	requireStatus(t, memberResp, http.StatusCreated)
	user, err := h.store.UserByEmail(context.Background(), "unattested@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}

	// No attestation on file: the operator must verify identity first.
	resp := admin.doJSON(http.MethodPost, adminUserPath(user.ID)+"/reset-link", map[string]any{}, true)
	requireStatus(t, resp, http.StatusConflict)
	if code := errorCode(t, resp); code != "attestation_required" {
		t.Fatalf("code = %q, want attestation_required", code)
	}

	// After recording the verification the link is issued.
	attest := admin.doJSON(http.MethodPost, adminUserPath(user.ID)+"/attest", map[string]any{"method": "in-person"}, true)
	requireStatus(t, attest, http.StatusOK)
	resp = admin.doJSON(http.MethodPost, adminUserPath(user.ID)+"/reset-link", map[string]any{}, true)
	requireStatus(t, resp, http.StatusOK)

	// Issuing the link is a security-sensitive handover of account control:
	// it must appear in the audit trail.
	events, err := h.store.ListRoleAuditEvents(context.Background(), 50)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	found := false
	for _, ev := range events {
		if ev.Action == "reset_link_issued" && ev.TargetID == user.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("reset link issuance missing from audit trail")
	}
}

// --- Account deletion audit actions are now persisted (previously the
// store whitelist rejected them and the events were silently dropped) ---

func TestAccountDeletionWritesAuditEvent(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("delete-me@example.com", "Delete Me")

	resp := member.doJSON(http.MethodDelete, "/api/v1/me", map[string]any{"password": testPassword}, true)
	requireStatus(t, resp, http.StatusOK)

	events, err := h.store.ListRoleAuditEvents(context.Background(), 50)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	found := false
	for _, ev := range events {
		if ev.Action == "self_delete_account" && ev.TargetID == auth.User.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("self-service account deletion missing from audit trail")
	}
}

// --- Passkey enrollment gate: adding a credential beyond the first requires
// a verified session or a fresh operator attestation ---

// registerPasswordOnly registers a verified member and signs in without any
// MFA elevation, so the session is exactly what a password-only attacker
// would hold.
func registerPasswordOnly(t *testing.T, h *harness, email, name string) *testClient {
	t.Helper()
	c := h.client()
	resp, _ := c.register(email, testPassword, name)
	requireStatus(t, resp, http.StatusCreated)
	h.verifyEmailForTest(email)
	loginResp, _ := c.login(email, testPassword)
	requireStatus(t, loginResp, http.StatusOK)
	return c
}

func TestPasskeyEnrollmentGate(t *testing.T) {
	h := newHarness(t)

	// First passkey: allowed on a password-only session (bootstrap path).
	first := registerPasswordOnly(t, h, "firstkey@example.com", "First")
	begin := first.doJSON(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, true)
	requireStatus(t, begin, http.StatusOK)

	// Once a passkey exists, a password-only session may NOT add another:
	// that is exactly what an attacker holding only the password would do.
	user, err := h.store.UserByEmail(context.Background(), "firstkey@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if err := h.store.CreatePasskeyCredential(context.Background(), storePasskeyForTest(user.ID)); err != nil {
		t.Fatalf("seed passkey: %v", err)
	}
	blocked := first.doJSON(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, true)
	requireStatus(t, blocked, http.StatusForbidden)
	if code := errorCode(t, blocked); code != "mfa_required" {
		t.Fatalf("code = %q, want mfa_required", code)
	}

	// Verifying an existing passkey (MFA-verified session) unlocks it.
	h.elevateMFA(user.ID)
	allowed := first.doJSON(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, true)
	requireStatus(t, allowed, http.StatusOK)
}

func TestPasskeyEnrollmentGateAttestationRecovery(t *testing.T) {
	h := newHarness(t)

	// A member who lost every device cannot verify an existing passkey. The
	// recovery path is an operator's fresh in-person identity attestation.
	lost := registerPasswordOnly(t, h, "lostkeys@example.com", "Lost")
	user, err := h.store.UserByEmail(context.Background(), "lostkeys@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if err := h.store.CreatePasskeyCredential(context.Background(), storePasskeyForTest(user.ID)); err != nil {
		t.Fatalf("seed passkey: %v", err)
	}

	blocked := lost.doJSON(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, true)
	requireStatus(t, blocked, http.StatusForbidden)

	if err := h.store.CreateIdentityAttestation(context.Background(), store.IdentityAttestation{
		UserID: user.ID, AttestedBy: user.ID, Method: "in-person",
	}); err != nil {
		t.Fatalf("attest: %v", err)
	}
	allowed := lost.doJSON(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, true)
	requireStatus(t, allowed, http.StatusOK)
}

func TestStaleAttestationDoesNotBypassPasskeyGate(t *testing.T) {
	h := newHarness(t)

	member := registerPasswordOnly(t, h, "stale-attest@example.com", "Stale")
	user, err := h.store.UserByEmail(context.Background(), "stale-attest@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if err := h.store.CreatePasskeyCredential(context.Background(), storePasskeyForTest(user.ID)); err != nil {
		t.Fatalf("seed passkey: %v", err)
	}

	// An attestation older than the recovery window must not unlock
	// enrollment — otherwise a single attestation would permanently weaken
	// the account.
	if err := h.store.CreateIdentityAttestation(context.Background(), store.IdentityAttestation{
		UserID: user.ID, AttestedBy: user.ID, Method: "in-person",
	}); err != nil {
		t.Fatalf("attest: %v", err)
	}
	if _, err := h.store.DB().Exec(
		"UPDATE identity_attestations SET created_at = ? WHERE user_id = ?",
		time.Now().Add(-45*24*time.Hour).UTC().Format("2006-01-02 15:04:05"), user.ID); err != nil {
		t.Fatalf("backdate attestation: %v", err)
	}

	blocked := member.doJSON(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, true)
	requireStatus(t, blocked, http.StatusForbidden)
}

// --- Full credential record persistence ---

func TestPasskeyCredentialJSONRoundTrip(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("jsonkey@example.com", "JSON Key")

	record := []byte(`{"id":"Y3JlZA","publicKey":"a2V5","attestationType":"none","transport":["internal"],"flags":{"backupEligible":true,"backupState":true,"userPresent":true,"userVerified":true},"authenticator":{"aaguid":"AAAAAAAAAAAAAAAAAAAAAA","signCount":7,"cloneWarning":false,"attachment":"platform"}}`)
	cred := storePasskeyForTest(auth.User.ID)
	cred.CredentialJSON = record
	if err := h.store.CreatePasskeyCredential(context.Background(), cred); err != nil {
		t.Fatalf("create: %v", err)
	}

	rows, err := h.store.PasskeysForUser(context.Background(), auth.User.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("list: %v len %d", err, len(rows))
	}
	if string(rows[0].CredentialJSON) != string(record) {
		t.Fatalf("credential json did not round-trip: %q", rows[0].CredentialJSON)
	}

	// The post-assertion write-back replaces the record wholesale.
	updated := []byte(`{"id":"Y3JlZA","publicKey":"a2V5","flags":{"backupEligible":true},"authenticator":{"signCount":8}}`)
	if err := h.store.UpdatePasskeyCredential(context.Background(), rows[0].ID, 8, updated); err != nil {
		t.Fatalf("update: %v", err)
	}
	reread, err := h.store.PasskeyByCredentialID(context.Background(), cred.CredentialID)
	if err != nil {
		t.Fatalf("by credential id: %v", err)
	}
	if reread.SignCount != 8 || string(reread.CredentialJSON) != string(updated) {
		t.Fatalf("write-back mismatch: count %d json %q", reread.SignCount, reread.CredentialJSON)
	}
	if reread.LastUsedAt == nil {
		t.Fatal("write-back must refresh last_used_at")
	}
}
