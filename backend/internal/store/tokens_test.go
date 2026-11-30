package store

import (
	"context"
	"testing"
	"time"
)

func openTokenTestStore(t *testing.T) *Store {
	t.Helper()
	return openTestStore(t)
}

func TestVerificationTokenLifecycle(t *testing.T) {
	st := openTokenTestStore(t)
	ctx := context.Background()
	user := mustCreateUser(t, st, "tokens@example.com", "member")

	future := time.Now().Add(time.Hour).UTC()
	if err := st.CreateVerificationToken(ctx, user.ID, "hash-one", PurposeVerifyEmail, future, nil); err != nil {
		t.Fatalf("create token: %v", err)
	}

	// A second token for the same purpose consumes the first: only the
	// newest link works.
	if err := st.CreateVerificationToken(ctx, user.ID, "hash-two", PurposeVerifyEmail, future, nil); err != nil {
		t.Fatalf("create second token: %v", err)
	}
	if _, err := st.RedeemVerificationToken(ctx, "hash-one", PurposeVerifyEmail, time.Now().UTC()); err != ErrNotFound {
		t.Fatalf("superseded token redeem err = %v, want ErrNotFound", err)
	}

	owner, err := st.RedeemVerificationToken(ctx, "hash-two", PurposeVerifyEmail, time.Now().UTC())
	if err != nil || owner != user.ID {
		t.Fatalf("redeem owner = %d err = %v, want %d", owner, err, user.ID)
	}
	// Single-use: a second redemption fails.
	if _, err := st.RedeemVerificationToken(ctx, "hash-two", PurposeVerifyEmail, time.Now().UTC()); err != ErrNotFound {
		t.Fatalf("replay redeem err = %v, want ErrNotFound", err)
	}
}

func TestVerificationTokenValidation(t *testing.T) {
	st := openTokenTestStore(t)
	ctx := context.Background()
	user := mustCreateUser(t, st, "tokenvalid@example.com", "member")
	future := time.Now().Add(time.Hour).UTC()

	for _, tc := range []struct {
		name     string
		userID   int64
		hash     string
		purpose  string
		wantFail bool
	}{
		{"missing user", 0, "h", PurposeVerifyEmail, true},
		{"missing hash", user.ID, "", PurposeVerifyEmail, true},
		{"bad purpose", user.ID, "h", "nonsense", true},
		{"valid", user.ID, "h-valid", PurposePasswordReset, false},
	} {
		err := st.CreateVerificationToken(ctx, tc.userID, tc.hash, tc.purpose, future, nil)
		if tc.wantFail && err == nil {
			t.Errorf("%s: expected validation error", tc.name)
		}
		if !tc.wantFail && err != nil {
			t.Errorf("%s: unexpected error %v", tc.name, err)
		}
	}
}

func TestMarkEmailVerifiedAndAttestation(t *testing.T) {
	st := openTokenTestStore(t)
	ctx := context.Background()
	user := mustCreateUser(t, st, "verifyme-store@example.com", "member")

	verified, err := st.IdentityVerifiedForSignIn(ctx, user)
	if err != nil || verified {
		t.Fatalf("fresh user verified = %v err = %v, want false", verified, err)
	}

	if err := st.MarkEmailVerified(ctx, user.ID); err != nil {
		t.Fatalf("mark verified: %v", err)
	}
	reloaded, err := st.UserByID(ctx, user.ID)
	if err != nil || reloaded.EmailVerifiedAt == nil {
		t.Fatalf("email not marked: %+v err %v", reloaded, err)
	}

	// Attestation path: a fresh user with an attestation may sign in but the
	// mailbox itself stays unverified.
	other := mustCreateUser(t, st, "attested@example.com", "member")
	if err := st.CreateIdentityAttestation(ctx, IdentityAttestation{UserID: other.ID, AttestedBy: user.ID, Method: "in-person"}); err != nil {
		t.Fatalf("attest: %v", err)
	}
	verified, err = st.IdentityVerifiedForSignIn(ctx, other)
	if err != nil || !verified {
		t.Fatalf("attested user verified = %v err = %v, want true", verified, err)
	}
	reloaded, _ = st.UserByID(ctx, other.ID)
	if reloaded.EmailVerifiedAt != nil {
		t.Fatal("attestation must never verify the mailbox")
	}
	has, err := st.HasIdentityAttestation(ctx, other.ID)
	if err != nil || !has {
		t.Fatalf("HasIdentityAttestation = %v err %v", has, err)
	}
}

func TestPasskeyCredentialCRUD(t *testing.T) {
	st := openTokenTestStore(t)
	ctx := context.Background()
	user := mustCreateUser(t, st, "passkeys@example.com", "member")

	cred := PasskeyCredential{
		UserID:       user.ID,
		CredentialID: []byte{1, 2, 3, 4},
		PublicKey:    []byte{5, 6, 7, 8},
		SignCount:    3,
		Label:        "laptop",
	}
	if err := st.CreatePasskeyCredential(ctx, cred); err != nil {
		t.Fatalf("create passkey: %v", err)
	}

	list, err := st.PasskeysForUser(ctx, user.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %d err %v, want 1", len(list), err)
	}
	if list[0].Label != "laptop" || list[0].SignCount != 3 {
		t.Fatalf("unexpected passkey: %+v", list[0])
	}

	count, err := st.CountPasskeys(ctx, user.ID)
	if err != nil || count != 1 {
		t.Fatalf("count = %d err %v", count, err)
	}

	found, err := st.PasskeyByCredentialID(ctx, []byte{1, 2, 3, 4})
	if err != nil || found.UserID != user.ID {
		t.Fatalf("lookup err %v user %d", err, found.UserID)
	}

	if err := st.UpdatePasskeySignCount(ctx, found.ID, 10); err != nil {
		t.Fatalf("update sign count: %v", err)
	}
	updated, _ := st.PasskeyByCredentialID(ctx, []byte{1, 2, 3, 4})
	if updated.SignCount != 10 {
		t.Fatalf("sign count = %d, want 10", updated.SignCount)
	}

	// Duplicate credential ids are rejected.
	dup := PasskeyCredential{UserID: user.ID, CredentialID: []byte{1, 2, 3, 4}, PublicKey: []byte{9}, Label: "copy"}
	if err := st.CreatePasskeyCredential(ctx, dup); err == nil {
		t.Fatal("duplicate credential id must be rejected")
	}

	// Validation rejects incomplete credentials.
	if err := st.CreatePasskeyCredential(ctx, PasskeyCredential{}); err == nil {
		t.Fatal("empty credential must be rejected")
	}

	// Ownership-scoped delete: another user cannot remove it.
	other := mustCreateUser(t, st, "other@example.com", "member")
	if err := st.DeletePasskeyForUser(ctx, other.ID, found.ID); err != ErrNotFound {
		t.Fatalf("cross-user delete err = %v, want ErrNotFound", err)
	}
	if err := st.DeletePasskeyForUser(ctx, user.ID, found.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if count, _ := st.CountPasskeys(ctx, user.ID); count != 0 {
		t.Fatalf("count after delete = %d", count)
	}
}

func TestSessionMFAFlagRoundTrip(t *testing.T) {
	st := openTokenTestStore(t)
	ctx := context.Background()
	user := mustCreateUser(t, st, "mfaflag@example.com", "member")

	session := Session{
		ID:        "sess-mfa-1",
		UserID:    user.ID,
		CSRFToken: "csrf",
		ExpiresAt: time.Now().Add(time.Hour).UTC(),
	}
	if err := st.CreateSession(ctx, session); err != nil {
		t.Fatalf("create session: %v", err)
	}
	loaded, err := st.SessionByID(ctx, "sess-mfa-1")
	if err != nil || loaded.MFAVerified {
		t.Fatalf("fresh session mfa = %v err %v, want false", loaded.MFAVerified, err)
	}
	if err := st.SetSessionMFAVerified(ctx, "sess-mfa-1"); err != nil {
		t.Fatalf("set mfa: %v", err)
	}
	loaded, err = st.SessionByID(ctx, "sess-mfa-1")
	if err != nil || !loaded.MFAVerified {
		t.Fatalf("elevated session mfa = %v err %v, want true", loaded.MFAVerified, err)
	}
}
