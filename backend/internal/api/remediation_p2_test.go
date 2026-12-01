package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

// --- Pre-session verification resend (deep-dive finding: members whose
// first verification email is lost could never request another) ---

func TestRequestVerificationEmailPreSession(t *testing.T) {
	h := newHarnessWithEmail(t, true)

	// Register but deliberately do not verify — the member whose first
	// email was lost.
	c := h.client()
	resp, _ := c.register("lostemail@example.com", testPassword, "Lost Email")
	requireStatus(t, resp, http.StatusCreated)

	// Clear the registration-time job so the resend is the only one.
	if _, err := h.store.DB().Exec("DELETE FROM email_jobs"); err != nil {
		t.Fatalf("clear jobs: %v", err)
	}

	// No session exists — this is the whole point of the endpoint.
	anon := h.client()
	resend := anon.doPreSessionPOST("/api/v1/auth/request-verification", map[string]any{
		"email": "lostemail@example.com",
	})
	requireStatus(t, resend, http.StatusOK)

	jobs, err := h.store.ListEmailJobs(context.Background(), "", 50)
	if err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	found := false
	for _, job := range jobs {
		if job.ToAddress == "lostemail@example.com" && strings.Contains(job.Body, "/verify-email?token=") {
			found = true
		}
	}
	if !found {
		t.Fatal("no fresh verification email queued for unverified member")
	}
}

func TestRequestVerificationEmailUniformResponse(t *testing.T) {
	h := newHarnessWithEmail(t, true)

	member := h.client()
	member.mustRegister("alreadyverified@example.com", "Verified")

	for _, email := range []string{
		"alreadyverified@example.com", // exists but already verified
		"nobody@example.com",          // does not exist at all
		"not-an-email",                // malformed
	} {
		resp := h.client().doPreSessionPOST("/api/v1/auth/request-verification", map[string]any{"email": email})
		requireStatus(t, resp, http.StatusOK)
		if !strings.Contains(string(resp.Body), "verification email is on its way") {
			t.Fatalf("response for %q breaks the uniform anti-enumeration shape: %s", email, resp.Body)
		}
	}

	// None of those may queue an email.
	jobs, _ := h.store.ListEmailJobs(context.Background(), "", 50)
	for _, job := range jobs {
		if job.ToAddress == "nobody@example.com" {
			t.Fatal("email queued for a nonexistent account")
		}
	}
}

func TestRequestVerificationRequiresPreSessionCSRF(t *testing.T) {
	h := newHarnessWithEmail(t, true)
	// Plain POST without the double-submit token pair.
	resp := h.client().doJSON(http.MethodPost, "/api/v1/auth/request-verification", map[string]any{"email": "x@example.com"}, false)
	requireStatus(t, resp, http.StatusForbidden)
}

// --- Email-delivered reset proves mailbox ownership; operator-handed does not ---

func TestEmailDeliveredResetMarksEmailVerified(t *testing.T) {
	h := newHarnessWithEmail(t, true)

	c := h.client()
	resp, _ := c.register("resetverify@example.com", testPassword, "Reset Verify")
	requireStatus(t, resp, http.StatusCreated)

	// Self-requested (forgot-password) reset token: delivered through the mailbox.
	forgot := h.client().doPreSessionPOST("/api/v1/auth/forgot-password", map[string]any{"email": "resetverify@example.com"})
	requireStatus(t, forgot, http.StatusOK)
	var raw string
	jobs, _ := h.store.ListEmailJobs(context.Background(), "", 50)
	for _, job := range jobs {
		if job.ToAddress == "resetverify@example.com" && strings.Contains(job.Body, "/reset-password?token=") {
			raw = strings.SplitN(job.Body, "token=", 2)[1]
		}
	}
	if raw == "" {
		t.Fatal("no reset email queued")
	}
	// The token ends at the next whitespace — the email body continues after it.
	if i := strings.IndexAny(raw, " \t\r\n"); i >= 0 {
		raw = raw[:i]
	}

	use := h.client().doPreSessionPOST("/api/v1/auth/reset-password", map[string]any{
		"token": raw, "password": "a brand new passphrase",
	})
	requireStatus(t, use, http.StatusOK)

	// Mailbox ownership is now proven: sign-in must work without any attestation.
	loginResp, _ := h.client().login("resetverify@example.com", "a brand new passphrase")
	requireStatus(t, loginResp, http.StatusOK)
}

func TestOperatorHandedResetDoesNotMarkEmailVerified(t *testing.T) {
	h := newHarness(t) // email disabled: operator recovery path

	admin := h.client()
	admin.mustRegisterAdmin("opreset-admin@example.com", "Admin")

	member := h.client()
	resp, _ := member.register("opreset@example.com", testPassword, "Op Reset")
	requireStatus(t, resp, http.StatusCreated)
	user, err := h.store.UserByEmail(context.Background(), "opreset@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}

	// Operator attests identity then issues a reset link.
	attest := admin.doJSON(http.MethodPost, adminUserPath(user.ID)+"/attest", map[string]any{"method": "in-person"}, true)
	requireStatus(t, attest, http.StatusOK)
	linkResp := admin.doJSON(http.MethodPost, adminUserPath(user.ID)+"/reset-link", map[string]any{}, true)
	requireStatus(t, linkResp, http.StatusOK)
	var linkBody struct {
		ResetURL string `json:"reset_url"`
	}
	linkResp.decode(t, &linkBody)
	raw := strings.SplitN(linkBody.ResetURL, "token=", 2)[1]

	use := h.client().doPreSessionPOST("/api/v1/auth/reset-password", map[string]any{
		"token": raw, "password": "operator reset passphrase",
	})
	requireStatus(t, use, http.StatusOK)

	// The operator vouched for the person, not the mailbox: the email stays
	// unverified. Sign-in still works through the attestation itself.
	rechecked, err := h.store.UserByEmail(context.Background(), "opreset@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if rechecked.EmailVerifiedAt != nil {
		t.Fatal("operator-handed reset must never mark the mailbox verified")
	}
	loginResp, _ := h.client().login("opreset@example.com", "operator reset passphrase")
	requireStatus(t, loginResp, http.StatusOK)
}

// --- /auth/me exposes the session's second-factor state ---

func TestMeExposesMFAVerifiedState(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("mfame@example.com", "MFA Me")
	_ = auth

	// mustLogin elevates MFA for the user's sessions, so this session reports verified.
	var body struct {
		MFAVerified bool `json:"mfa_verified"`
	}
	resp := member.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, resp, http.StatusOK)
	resp.decode(t, &body)
	if !body.MFAVerified {
		t.Fatal("mfa_verified should be true after elevation")
	}

	// A password-only sign-in reports false.
	passwordOnly := h.client()
	loginResp, _ := passwordOnly.login("mfame@example.com", testPassword)
	requireStatus(t, loginResp, http.StatusOK)
	resp = passwordOnly.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, resp, http.StatusOK)
	resp.decode(t, &body)
	if body.MFAVerified {
		t.Fatal("password-only session must report mfa_verified false")
	}
}

// store-level: issuer lookup distinguishes operator-issued tokens
func TestVerificationTokenIssuerLookup(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("issuer@example.com", "Issuer")
	ctx := context.Background()

	// Self-requested token: no issuer.
	if err := h.store.CreateVerificationToken(ctx, auth.User.ID, "selfhash", store.PurposePasswordReset, time.Now().Add(time.Hour), nil); err != nil {
		t.Fatalf("create self token: %v", err)
	}
	issuer, err := h.store.VerificationTokenIssuer(ctx, "selfhash")
	if err != nil || issuer != nil {
		t.Fatalf("self-requested token issuer = %v, %v — want nil", issuer, err)
	}

	// Operator-issued token: issuer recorded.
	operatorID := auth.User.ID // any id; the operator relationship is what matters
	if err := h.store.CreateVerificationToken(ctx, auth.User.ID, "ophash", store.PurposePasswordReset, time.Now().Add(time.Hour), &operatorID); err != nil {
		t.Fatalf("create op token: %v", err)
	}
	issuer, err = h.store.VerificationTokenIssuer(ctx, "ophash")
	if err != nil || issuer == nil || *issuer != operatorID {
		t.Fatalf("operator-issued token issuer = %v, %v — want %d", issuer, err, operatorID)
	}
}
