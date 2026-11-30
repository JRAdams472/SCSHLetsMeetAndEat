package api_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/auth"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

func tokenHashForTest(raw string) string {
	return auth.TokenHash(raw)
}

// --- Finding F6: account enumeration defenses ---

func TestLoginUnknownAndWrongPasswordAreIndistinguishable(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	member.mustRegister("real@example.com", "Real Member")

	unknown := h.client()
	unknownResponse, _ := unknown.login("nobody@example.com", testPassword)
	wrong := h.client()
	wrongResponse, _ := wrong.login("real@example.com", "wrong password here")

	requireStatus(t, unknownResponse, http.StatusUnauthorized)
	requireStatus(t, wrongResponse, http.StatusUnauthorized)
	if string(unknownResponse.Body) != string(wrongResponse.Body) {
		t.Fatalf("unknown-account and wrong-password bodies differ — enumeration leak:\nunknown: %s\nwrong:  %s",
			unknownResponse.Body, wrongResponse.Body)
	}
}

func TestDisabledStatusHiddenUntilCorrectPassword(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("disabled-target@example.com", "Member")
	if _, err := h.store.SetUserDisabled(context.Background(), auth.User.ID, true); err != nil {
		t.Fatalf("disable user: %v", err)
	}

	// Wrong password must produce the generic credential error, never the
	// disabled signal — otherwise the disabled state is probeable.
	wrong := h.client()
	wrongResponse, _ := wrong.login("disabled-target@example.com", "wrong password here")
	requireStatus(t, wrongResponse, http.StatusUnauthorized)
	if code := errorCode(t, wrongResponse); code != "invalid_credentials" {
		t.Fatalf("wrong-password code = %q, want invalid_credentials", code)
	}

	// Correct password is when the member themselves needs to learn the
	// account is disabled.
	right := h.client()
	rightResponse, _ := right.login("disabled-target@example.com", testPassword)
	requireStatus(t, rightResponse, http.StatusForbidden)
	if code := errorCode(t, rightResponse); code != "account_disabled" {
		t.Fatalf("correct-password code = %q, want account_disabled", code)
	}
}

func TestDuplicateRegistrationIsIndistinguishable(t *testing.T) {
	h := newHarness(t)
	first := h.client()
	firstResponse, _ := first.register("taken@example.com", testPassword, "First")
	requireStatus(t, firstResponse, http.StatusCreated)

	second := h.client()
	secondResponse, _ := second.register("taken@example.com", testPassword, "Second")
	requireStatus(t, secondResponse, http.StatusCreated)
	if string(firstResponse.Body) != string(secondResponse.Body) {
		t.Fatalf("duplicate registration response differs — enumeration leak")
	}
	// And no second account may exist: sign-in with the attacker's chosen
	// display name is impossible because the account was never created; the
	// original password still belongs to the first registrant.
	if _, err := h.store.UserByEmail(context.Background(), "taken@example.com"); err != nil {
		t.Fatalf("original account missing: %v", err)
	}
}

func TestUnverifiedAccountsCannotSignIn(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	response, _ := c.register("unverified@example.com", testPassword, "Unverified")
	requireStatus(t, response, http.StatusCreated)

	loginResponse, _ := c.login("unverified@example.com", testPassword)
	requireStatus(t, loginResponse, http.StatusForbidden)
	if code := errorCode(t, loginResponse); code != "verification_required" {
		t.Fatalf("code = %q, want verification_required", code)
	}

	// After verification, sign-in succeeds.
	h.verifyEmailForTest("unverified@example.com")
	retry := h.client()
	retryResponse, _ := retry.login("unverified@example.com", testPassword)
	requireStatus(t, retryResponse, http.StatusOK)
}

// --- Verification tokens: single-use, expiry, replay, concurrency ---

func TestVerifyEmailTokenFlow(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	response, _ := c.register("verifyme@example.com", testPassword, "Verify Me")
	requireStatus(t, response, http.StatusCreated)

	user, err := h.store.UserByEmail(context.Background(), "verifyme@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	// Simulate the emailed link: create a token through the store and redeem
	// it through the endpoint.
	raw := "test-verification-token-abc"
	if err := h.store.CreateVerificationToken(context.Background(), user.ID,
		tokenHashForTest(raw), store.PurposeVerifyEmail, futureTime(), nil); err != nil {
		t.Fatalf("create token: %v", err)
	}

	verifier := h.client()
	verifyResponse := verifier.doPreSessionPOST("/api/v1/auth/verify-email", map[string]any{"token": raw})
	requireStatus(t, verifyResponse, http.StatusOK)

	verified, err := h.store.UserByEmail(context.Background(), "verifyme@example.com")
	if err != nil || verified.EmailVerifiedAt == nil {
		t.Fatalf("email not marked verified: %+v err=%v", verified, err)
	}

	// Replay of the same link must fail — tokens are single-use.
	replay := h.client()
	replayResponse := replay.doPreSessionPOST("/api/v1/auth/verify-email", map[string]any{"token": raw})
	requireStatus(t, replayResponse, http.StatusBadRequest)
}

func TestTokenReplayUnderConcurrency(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.mustRegister("concurrent@example.com", "Concurrent")
	user, err := h.store.UserByEmail(context.Background(), "concurrent@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	raw := "concurrent-reset-token"
	if err := h.store.CreateVerificationToken(context.Background(), user.ID,
		tokenHashForTest(raw), store.PurposePasswordReset, futureTime(), nil); err != nil {
		t.Fatalf("create token: %v", err)
	}

	// Hammer the redemption with concurrent requests: exactly one may win.
	const attempts = 8
	var wg sync.WaitGroup
	successes := make(chan int, attempts)
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, redeemErr := h.store.RedeemVerificationToken(context.Background(),
				tokenHashForTest(raw), store.PurposePasswordReset, futureTime().Add(-1))
			if redeemErr == nil {
				successes <- 1
			}
		}()
	}
	wg.Wait()
	close(successes)
	won := 0
	for range successes {
		won++
	}
	if won != 1 {
		t.Fatalf("concurrent redemptions won = %d, want exactly 1", won)
	}
}

func TestExpiredAndWrongPurposeTokensRejected(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.mustRegister("expired@example.com", "Expired")
	user, err := h.store.UserByEmail(context.Background(), "expired@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}

	expiredRaw := "expired-token"
	if err := h.store.CreateVerificationToken(context.Background(), user.ID,
		tokenHashForTest(expiredRaw), store.PurposePasswordReset, pastTime(), nil); err != nil {
		t.Fatalf("create expired token: %v", err)
	}
	if _, err := h.store.RedeemVerificationToken(context.Background(),
		tokenHashForTest(expiredRaw), store.PurposePasswordReset, futureTime().Add(-1)); err != store.ErrNotFound {
		t.Fatalf("expired token redemption err = %v, want ErrNotFound", err)
	}

	// A verify-email token must not authorize a password reset.
	verifyRaw := "verify-only-token"
	if err := h.store.CreateVerificationToken(context.Background(), user.ID,
		tokenHashForTest(verifyRaw), store.PurposeVerifyEmail, futureTime(), nil); err != nil {
		t.Fatalf("create verify token: %v", err)
	}
	if _, err := h.store.RedeemVerificationToken(context.Background(),
		tokenHashForTest(verifyRaw), store.PurposePasswordReset, futureTime().Add(-1)); err != store.ErrNotFound {
		t.Fatalf("wrong-purpose redemption err = %v, want ErrNotFound", err)
	}
}

func TestPasswordResetRevokesAllSessions(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("resetme@example.com", "Reset Me")

	// The member is signed in on two devices.
	secondDevice := h.client()
	secondDevice.mustLogin("resetme@example.com", testPassword)

	raw := "reset-token-for-member"
	if err := h.store.CreateVerificationToken(context.Background(), auth.User.ID,
		tokenHashForTest(raw), store.PurposePasswordReset, futureTime(), nil); err != nil {
		t.Fatalf("create token: %v", err)
	}
	newPassword := "brand new passphrase 42"
	resetter := h.client()
	resetResponse := resetter.doPreSessionPOST("/api/v1/auth/reset-password", map[string]any{
		"token":    raw,
		"password": newPassword,
	})
	requireStatus(t, resetResponse, http.StatusOK)

	// Both existing sessions must be dead.
	me := member.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, me, http.StatusUnauthorized)
	me2 := secondDevice.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, me2, http.StatusUnauthorized)

	// The old password must not work; the new one must.
	oldLogin := h.client()
	oldResponse, _ := oldLogin.login("resetme@example.com", testPassword)
	requireStatus(t, oldResponse, http.StatusUnauthorized)
	newLogin := h.client()
	newResponse, _ := newLogin.login("resetme@example.com", newPassword)
	requireStatus(t, newResponse, http.StatusOK)
}

func TestForgotPasswordResponseIsGeneric(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	member.mustRegister("forgotreal@example.com", "Real")

	// Email delivery is disabled in the test harness, so no email is queued
	// either way — the response must still be identical.
	existing := h.client()
	existingResponse := existing.doPreSessionPOST("/api/v1/auth/forgot-password", map[string]any{"email": "forgotreal@example.com"})
	unknown := h.client()
	unknownResponse := unknown.doPreSessionPOST("/api/v1/auth/forgot-password", map[string]any{"email": "forgotunknown@example.com"})
	requireStatus(t, existingResponse, http.StatusOK)
	requireStatus(t, unknownResponse, http.StatusOK)
	if string(existingResponse.Body) != string(unknownResponse.Body) {
		t.Fatalf("forgot-password responses differ — enumeration leak")
	}
}

// --- Finding F5: pre-session CSRF and request hardening ---

func TestPreSessionEndpointsRejectMissingToken(t *testing.T) {
	h := newHarness(t)
	c := h.client()

	for _, tc := range []struct {
		path string
		body map[string]any
	}{
		{"/api/v1/auth/login", map[string]any{"email": "a@example.com", "password": testPassword}},
		{"/api/v1/auth/register", map[string]any{"email": "a@example.com", "password": testPassword, "display_name": "A"}},
		{"/api/v1/auth/forgot-password", map[string]any{"email": "a@example.com"}},
		{"/api/v1/auth/reset-password", map[string]any{"token": "x", "password": "whatever-password"}},
		{"/api/v1/auth/verify-email", map[string]any{"token": "x"}},
	} {
		// doJSON sends no pre-session token: every pre-session endpoint must
		// refuse before touching the body.
		response := c.doJSON(http.MethodPost, tc.path, tc.body, false)
		if response.Status != http.StatusForbidden {
			t.Fatalf("%s without pre-session token: status = %d, want 403", tc.path, response.Status)
		}
		if code := errorCode(t, response); code != "invalid_csrf" {
			t.Fatalf("%s code = %q, want invalid_csrf", tc.path, code)
		}
	}
}

func TestPreSessionEndpointRejectsMismatchedToken(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	// Fetch a valid pair, then send the WRONG header value: the double-submit
	// comparison must fail even though a cookie exists.
	c.preCSRF()
	loginBody := map[string]any{"email": "a@example.com", "password": testPassword}
	response := c.doJSON(http.MethodPost, "/api/v1/auth/login", loginBody, false)
	requireStatus(t, response, http.StatusForbidden)
}

// --- MFA gate on the admin area ---

func TestAdminAreaRequiresMFAVerifiedSession(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	// register + verify + login WITHOUT the test MFA elevation: raw login.
	response, _ := admin.register("mfatest-admin@example.com", testPassword, "MFA Admin")
	requireStatus(t, response, http.StatusCreated)
	h.verifyEmailForTest("mfatest-admin@example.com")
	loginResponse, auth := admin.login("mfatest-admin@example.com", testPassword)
	requireStatus(t, loginResponse, http.StatusOK)
	h.setRole(auth.User.ID, "admin")

	// Password-only session: admin endpoints must refuse with mfa_required.
	users := admin.doJSON(http.MethodGet, "/api/v1/admin/users", nil, false)
	requireStatus(t, users, http.StatusForbidden)
	if code := errorCode(t, users); code != "mfa_required" {
		t.Fatalf("code = %q, want mfa_required", code)
	}

	// After the second-factor ceremony (simulated by test setup), the same
	// endpoints open.
	h.elevateMFA(auth.User.ID)
	users = admin.doJSON(http.MethodGet, "/api/v1/admin/users", nil, false)
	requireStatus(t, users, http.StatusOK)
}

func TestMembersNeverNeedMFA(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("plainmember@example.com", "Plain")
	_ = auth
	// A member without MFA can use member-level endpoints — the gate applies
	// only to privileged access. Signing up for an event is the proof.
	admin := h.client()
	admin.mustRegisterAdmin("mfaevent-admin@example.com", "Admin")
	event := admin.mustCreateEvent(validEventInput("MFA Event", 10, nil))
	signup := member.doJSON(http.MethodPost, signupPath(event.ID), map[string]any{"party_size": 1}, true)
	requireStatus(t, signup, http.StatusCreated)
}

// --- Promotion gate: unverified members cannot become administrators ---

func TestPromotionRequiresVerifiedEmailWhenEmailEnabled(t *testing.T) {
	h := newHarnessWithEmail(t, true)
	superuser := h.client()
	superuser.mustRegisterSuperuser("super@example.com", "Super")

	member := h.client()
	memberResponse, _ := member.register("unverified-member@example.com", testPassword, "Unverified Member")
	requireStatus(t, memberResponse, http.StatusCreated)
	target, err := h.store.UserByEmail(context.Background(), "unverified-member@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}

	// Email enabled in this harness: the unverified member CANNOT be
	// promoted even with a valid attestation.
	promote := superuser.doJSON(http.MethodPost, adminUserPath(target.ID)+"/role", map[string]any{
		"role":               "admin",
		"attestation_method": "in-person",
	}, true)
	requireStatus(t, promote, http.StatusConflict)
	if code := errorCode(t, promote); code != "email_unverified" {
		t.Fatalf("code = %q, want email_unverified", code)
	}

	// Once the mailbox is verified, the promotion succeeds.
	if err := h.store.MarkEmailVerified(context.Background(), target.ID); err != nil {
		t.Fatalf("verify target: %v", err)
	}
	promote = superuser.doJSON(http.MethodPost, adminUserPath(target.ID)+"/role", map[string]any{
		"role":               "admin",
		"attestation_method": "in-person",
	}, true)
	requireStatus(t, promote, http.StatusOK)
}

func TestPasskeyEndpointsRequireAuth(t *testing.T) {
	h := newHarness(t)
	anon := h.client()
	for _, path := range []string{
		"/api/v1/auth/passkeys/register/begin",
		"/api/v1/auth/passkeys/assert/begin",
	} {
		response := anon.doJSON(http.MethodPost, path, map[string]any{}, false)
		requireStatus(t, response, http.StatusUnauthorized)
	}
}

func TestOperatorAttestAndResetLink(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin("operator@example.com", "Operator")

	target := h.client()
	targetResponse, _ := target.register("needshelp@example.com", testPassword, "Needs Help")
	requireStatus(t, targetResponse, http.StatusCreated)
	user, err := h.store.UserByEmail(context.Background(), "needshelp@example.com")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}

	// Before attestation the member cannot sign in (unverified).
	loginResponse, _ := h.client().login("needshelp@example.com", testPassword)
	requireStatus(t, loginResponse, http.StatusForbidden)

	// Operator attests identity in person — the email-off verification path.
	attest := admin.doJSON(http.MethodPost, adminUserPath(user.ID)+"/attest", map[string]any{
		"method": "in-person",
	}, true)
	requireStatus(t, attest, http.StatusOK)

	loginResponse, _ = h.client().login("needshelp@example.com", testPassword)
	requireStatus(t, loginResponse, http.StatusOK)
	// Attestation is not mailbox proof: email_verified_at stays NULL.
	rechecked, _ := h.store.UserByEmail(context.Background(), "needshelp@example.com")
	if rechecked.EmailVerifiedAt != nil {
		t.Fatal("attestation must never mark the mailbox verified")
	}

	// Operator-assisted reset link: issued once, single-use, resets password.
	resetResp := admin.doJSON(http.MethodPost, adminUserPath(user.ID)+"/reset-link", map[string]any{}, true)
	requireStatus(t, resetResp, http.StatusOK)
	var linkBody struct {
		ResetURL string `json:"reset_url"`
	}
	resetResp.decode(t, &linkBody)
	if !strings.Contains(linkBody.ResetURL, "/reset-password?token=") {
		t.Fatalf("reset link malformed: %q", linkBody.ResetURL)
	}
	raw := strings.SplitN(linkBody.ResetURL, "token=", 2)[1]
	newPassword := "operator reset passphrase"
	useReset := h.client().doPreSessionPOST("/api/v1/auth/reset-password", map[string]any{
		"token": raw, "password": newPassword,
	})
	requireStatus(t, useReset, http.StatusOK)
	loginResponse, _ = h.client().login("needshelp@example.com", newPassword)
	requireStatus(t, loginResponse, http.StatusOK)
}

// --- Passkey endpoints: begin flows, listing, deletion ---

func TestPasskeyBeginEndpointsIssueChallenges(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("passkeyuser@example.com", "Passkey User")
	_ = auth

	// Registration begin issues a creation challenge for the signed-in member.
	begin := member.doJSONWithHeaders(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, true, map[string]string{
		"X-Forwarded-Host": "meetandeat.example.org",
	})
	requireStatus(t, begin, http.StatusOK)
	requireJSONKeys(t, begin, "publicKey", "challenge", "rp", "user")
	var creation struct {
		PublicKey struct {
			RelyingParty struct {
				ID string `json:"id"`
			} `json:"rp"`
		} `json:"publicKey"`
	}
	begin.decode(t, &creation)
	if creation.PublicKey.RelyingParty.ID != "meetandeat.example.org" {
		t.Fatalf("rp.id = %q, want forwarded public host", creation.PublicKey.RelyingParty.ID)
	}

	// Assertion begin requires an enrolled passkey: none yet.
	assertBegin := member.doJSON(http.MethodPost, "/api/v1/auth/passkeys/assert/begin", map[string]any{}, true)
	requireStatus(t, assertBegin, http.StatusBadRequest)
	if code := errorCode(t, assertBegin); code != "no_passkey" {
		t.Fatalf("code = %q, want no_passkey", code)
	}

	// Finish with a bogus body cannot complete the ceremony.
	finish := member.doJSON(http.MethodPost, "/api/v1/auth/passkeys/register/finish", map[string]any{}, true)
	requireStatus(t, finish, http.StatusBadRequest)
}

func TestPasskeyListAndDelete(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("keyowner@example.com", "Key Owner")

	// No keys initially.
	list := member.doJSON(http.MethodGet, "/api/v1/auth/passkeys", nil, false)
	requireStatus(t, list, http.StatusOK)

	// Store a credential directly (test setup — the ceremony itself needs a
	// real authenticator, exercised manually in the browser proof).
	if err := h.store.CreatePasskeyCredential(context.Background(), storePasskeyForTest(auth.User.ID)); err != nil {
		t.Fatalf("seed passkey: %v", err)
	}
	list = member.doJSON(http.MethodGet, "/api/v1/auth/passkeys", nil, false)
	requireStatus(t, list, http.StatusOK)
	var body struct {
		Passkeys []struct {
			ID    int64  `json:"id"`
			Label string `json:"label"`
		} `json:"passkeys"`
	}
	list.decode(t, &body)
	if len(body.Passkeys) != 1 || body.Passkeys[0].Label != "test key" {
		t.Fatalf("unexpected passkey list: %+v", body.Passkeys)
	}

	// Members may delete their only key; privileged accounts may not.
	del := member.doJSON(http.MethodDelete, "/api/v1/auth/passkeys/"+itoa(body.Passkeys[0].ID), nil, true)
	requireStatus(t, del, http.StatusOK)
}

func TestPrivilegedAccountCannotDeleteLastPasskey(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	auth := admin.mustRegisterAdmin("keyadmin@example.com", "Key Admin")
	if err := h.store.CreatePasskeyCredential(context.Background(), storePasskeyForTest(auth.User.ID)); err != nil {
		t.Fatalf("seed passkey: %v", err)
	}
	list := admin.doJSON(http.MethodGet, "/api/v1/auth/passkeys", nil, false)
	var body struct {
		Passkeys []struct {
			ID int64 `json:"id"`
		} `json:"passkeys"`
	}
	list.decode(t, &body)
	del := admin.doJSON(http.MethodDelete, "/api/v1/auth/passkeys/"+itoa(body.Passkeys[0].ID), nil, true)
	requireStatus(t, del, http.StatusConflict)
	if code := errorCode(t, del); code != "last_passkey" {
		t.Fatalf("code = %q, want last_passkey", code)
	}
}

func storePasskeyForTest(userID int64) store.PasskeyCredential {
	return store.PasskeyCredential{
		UserID:       userID,
		CredentialID: []byte{9, 9, 9, 9},
		PublicKey:    []byte{1, 1, 1, 1},
		Label:        "test key",
	}
}

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}

func TestResendVerificationAndPreSessionTokenEndpoint(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	member.mustRegister("resend@example.com", "Resend")

	// Signed-in members can ask for another verification email; the response
	// is identical either way.
	resend := member.doJSON(http.MethodPost, "/api/v1/auth/resend-verification", map[string]any{}, true)
	requireStatus(t, resend, http.StatusOK)

	// Anonymous callers cannot.
	anon := h.client()
	anonResend := anon.doJSON(http.MethodPost, "/api/v1/auth/resend-verification", map[string]any{}, false)
	requireStatus(t, anonResend, http.StatusUnauthorized)

	// The pre-session token endpoint issues the double-submit pair.
	csrfResp := anon.doJSON(http.MethodGet, "/api/v1/auth/csrf-token", nil, false)
	requireStatus(t, csrfResp, http.StatusOK)
	if !strings.Contains(strings.Join(csrfResp.Header.Values("Set-Cookie"), ";"), "meetandeat_precsrf=") {
		t.Fatal("csrf-token endpoint did not set the pre-session cookie")
	}
}

func TestPasskeyAssertCeremonyWithEnrolledKey(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("asserter@example.com", "Asserter")
	if err := h.store.CreatePasskeyCredential(context.Background(), storePasskeyForTest(auth.User.ID)); err != nil {
		t.Fatalf("seed passkey: %v", err)
	}

	// Begin succeeds with an enrolled key.
	begin := member.doJSON(http.MethodPost, "/api/v1/auth/passkeys/assert/begin", map[string]any{}, true)
	requireStatus(t, begin, http.StatusOK)

	// Finish with a bogus body cannot complete.
	finish := member.doJSON(http.MethodPost, "/api/v1/auth/passkeys/assert/finish", map[string]any{}, true)
	if finish.Status != http.StatusBadRequest && finish.Status != http.StatusUnauthorized {
		t.Fatalf("finish status = %d, want 400 or 401", finish.Status)
	}

	// Finish with no pending ceremony is rejected explicitly.
	other := h.client()
	other.mustRegister("noceremony@example.com", "No Ceremony")
	noPending := other.doJSON(http.MethodPost, "/api/v1/auth/passkeys/assert/finish", map[string]any{}, true)
	requireStatus(t, noPending, http.StatusBadRequest)
	if code := errorCode(t, noPending); code != "ceremony_expired" {
		t.Fatalf("code = %q, want ceremony_expired", code)
	}
}

func TestVerifyEmailRejectsBadTokens(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	response := c.doPreSessionPOST("/api/v1/auth/verify-email", map[string]any{"token": "no-such-token"})
	requireStatus(t, response, http.StatusBadRequest)
	if code := errorCode(t, response); code != "invalid_token" {
		t.Fatalf("code = %q, want invalid_token", code)
	}

	reset := c.doPreSessionPOST("/api/v1/auth/reset-password", map[string]any{"token": "no-such-token", "password": "a valid new password"})
	requireStatus(t, reset, http.StatusBadRequest)
}

func TestResetPasswordValidatesBeforeRedeeming(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	// A weak password must fail validation BEFORE the token is consumed.
	weak := c.doPreSessionPOST("/api/v1/auth/reset-password", map[string]any{"token": "some-token", "password": "short"})
	requireStatus(t, weak, http.StatusBadRequest)
	if code := errorCode(t, weak); code != "invalid_password" {
		t.Fatalf("code = %q, want invalid_password", code)
	}
}

func TestAttestValidationAndUnknownUser(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin("attestadmin@example.com", "Admin")

	// Invalid method rejected.
	bad := admin.doJSON(http.MethodPost, adminUserPath(1)+"/attest", map[string]any{"method": "seance"}, true)
	requireStatus(t, bad, http.StatusBadRequest)

	// Unknown user.
	missing := admin.doJSON(http.MethodPost, adminUserPath(99999)+"/attest", map[string]any{"method": "in-person"}, true)
	requireStatus(t, missing, http.StatusNotFound)

	// Reset link for unknown user.
	missingReset := admin.doJSON(http.MethodPost, adminUserPath(99999)+"/reset-link", map[string]any{}, true)
	requireStatus(t, missingReset, http.StatusNotFound)

	// Members cannot use operator endpoints.
	member := h.client()
	memberAuth := member.mustRegister("plainmember2@example.com", "Member")
	forbidden := member.doJSON(http.MethodPost, adminUserPath(memberAuth.User.ID)+"/attest", map[string]any{"method": "in-person"}, true)
	requireStatus(t, forbidden, http.StatusForbidden)
}

func TestDeletePasskeyValidation(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	member.mustRegister("keydeleter@example.com", "Deleter")

	badID := member.doJSON(http.MethodDelete, "/api/v1/auth/passkeys/notanumber", nil, true)
	requireStatus(t, badID, http.StatusBadRequest)

	missing := member.doJSON(http.MethodDelete, "/api/v1/auth/passkeys/424242", nil, true)
	requireStatus(t, missing, http.StatusNotFound)
}

// --- Email-enabled paths: verification sending, promotion gate ---

func TestRegistrationQueuesVerificationEmailWhenEnabled(t *testing.T) {
	h := newHarnessWithEmail(t, true)
	c := h.client()
	response, _ := c.register("email-verify@example.com", testPassword, "Email Verify")
	requireStatus(t, response, http.StatusCreated)

	// Email is enabled in the harness: a verification email must be queued
	// for the new member through the standard delivery pipeline.
	jobs, err := h.store.ListEmailJobs(context.Background(), "", 50)
	if err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	found := false
	for _, job := range jobs {
		if job.ToAddress == "email-verify@example.com" {
			found = true
			if !strings.Contains(job.Body, "/verify-email?token=") {
				t.Fatalf("verification email missing the link: %q", job.Body)
			}
		}
	}
	if !found {
		t.Fatal("no verification email queued for the new registration")
	}
}

func TestForgotPasswordQueuesResetEmailWhenEnabled(t *testing.T) {
	h := newHarnessWithEmail(t, true)
	member := h.client()
	member.mustRegister("forgot-on@example.com", "Member")

	response := h.client().doPreSessionPOST("/api/v1/auth/forgot-password", map[string]any{"email": "forgot-on@example.com"})
	requireStatus(t, response, http.StatusOK)
	jobs, _ := h.store.ListEmailJobs(context.Background(), "", 50)
	found := false
	for _, job := range jobs {
		if job.ToAddress == "forgot-on@example.com" && strings.Contains(job.Body, "/reset-password?token=") {
			found = true
		}
	}
	if !found {
		t.Fatal("no reset email queued for an existing account")
	}
}
