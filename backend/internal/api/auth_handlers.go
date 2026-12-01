package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/auth"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// dummyPasswordHash is a valid bcrypt hash compared against the supplied
// password whenever the account does not exist, so unknown and known email
// addresses cost the same work and reveal nothing through timing (finding F6).
var dummyPasswordHash = mustDummyHash()

func mustDummyHash() string {
	hash, err := bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return string(hash)
}

type authResponse struct {
	User      store.User `json:"user"`
	CSRFToken string     `json:"csrf_token"`
	ExpiresAt time.Time  `json:"expires_at"`
	// MFAVerified tells the frontend whether this session has completed the
	// second-factor ceremony, so it can route privileged members into
	// passkey verification instead of rendering empty admin screens.
	MFAVerified bool `json:"mfa_verified"`
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

// registrationMessage is byte-identical whether the account was created or
// the address was already registered, so the response cannot be used to
// discover which residents hold accounts (finding F6).
const registrationMessage = "If this email address is available, the account has been created — please check your inbox for a verification link before signing in."

func (a *API) register(w http.ResponseWriter, r *http.Request) {
	if !validPreSessionCSRF(r) {
		writeError(w, http.StatusForbidden, "invalid_csrf", "missing or invalid form token — reload the page and try again")
		return
	}
	var req registerRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	email := normalizeEmail(req.Email)
	displayName := strings.TrimSpace(req.DisplayName)
	if !validEmail(email) {
		writeError(w, http.StatusBadRequest, "invalid_email", "enter a valid email address")
		return
	}
	if displayName == "" || len(displayName) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_display_name", "enter a display name up to 120 characters")
		return
	}

	// The hash is computed before the duplicate check so a duplicate
	// registration costs the same bcrypt work as a new one (finding F6).
	if !a.bcryptAcquire() {
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusServiceUnavailable, "service_busy", "the service is busy — please try again in a moment")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	a.bcryptRelease()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_password", err.Error())
		return
	}

	_, createErr := a.store.CreateUser(r.Context(), email, hash, displayName, "member")
	switch {
	case createErr == nil:
		a.sendVerificationEmail(r, email, displayName)
	case errors.Is(createErr, store.ErrDuplicateEmail):
		// Deliberately fall through to the identical success response. No
		// email is sent to the existing owner to avoid an unsolicited-mail
		// channel; the sign-in and recovery flows are the legitimate paths.
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create the account")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"message": registrationMessage})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	if !validPreSessionCSRF(r) {
		writeError(w, http.StatusForbidden, "invalid_csrf", "missing or invalid form token — reload the page and try again")
		return
	}
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	email := normalizeEmail(req.Email)

	// Per-account throttling: repeated failures against one address impose a
	// minimum gap between attempts, so a distributed guessing campaign is
	// bounded even when it never trips a single per-IP limit.
	if wait, throttled := a.loginThrottle.tooSoon(email); throttled {
		w.Header().Set("Retry-After", fmt.Sprintf("%.0f", wait.Seconds()+1))
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many sign-in attempts — please wait a minute and try again")
		return
	}

	// Bound concurrent bcrypt work (finding F7): when saturated, reject fast
	// rather than queueing CPU-heavy work for attackers to amplify.
	if !a.bcryptAcquire() {
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusServiceUnavailable, "service_busy", "the sign-in service is busy — please try again in a moment")
		return
	}

	user, err := a.store.UserByEmail(r.Context(), email)
	known := err == nil

	// Always perform one bcrypt comparison: against the real hash when the
	// account exists, against the dummy otherwise (finding F6).
	hash := dummyPasswordHash
	if known {
		hash = user.PasswordHash
	}
	passwordOK := auth.VerifyPassword(hash, req.Password)
	a.bcryptRelease()

	if !known || !passwordOK {
		if known {
			a.loginThrottle.recordFailure(email)
		}
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "email address or password is incorrect")
		return
	}
	a.loginThrottle.recordSuccess(email)
	// Disabled status is revealed only after the correct password, so it
	// cannot be used to probe account states (finding F6).
	if user.Disabled {
		writeError(w, http.StatusForbidden, "account_disabled", "this account has been disabled")
		return
	}
	verified, verr := a.store.IdentityVerifiedForSignIn(r.Context(), user)
	if verr != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not complete sign-in")
		return
	}
	if !verified {
		if a.emailEnabled {
			writeError(w, http.StatusForbidden, "verification_required", "please verify your email address before signing in — check your inbox for the verification link")
		} else {
			writeError(w, http.StatusForbidden, "verification_required", "this account has not been verified yet — please ask an organizer to confirm your identity")
		}
		return
	}

	a.createSessionAndRespond(w, r, user, http.StatusOK)
}

// newStoreToken generates a raw single-use token, stores only its hash, and
// returns the raw value exactly once for embedding in the emailed link.
func (a *API) newStoreToken(ctx context.Context, userID int64, purpose string, ttl time.Duration, createdBy *int64) (string, error) {
	raw, err := auth.NewToken(32)
	if err != nil {
		return "", err
	}
	if err := a.store.CreateVerificationToken(ctx, userID, auth.TokenHash(raw), purpose, a.now().Add(ttl), createdBy); err != nil {
		return "", err
	}
	return raw, nil
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	_, session, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	_ = a.store.DeleteSession(r.Context(), session.ID)
	a.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "signed_out"})
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	user, session, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, authResponse{
		User:        user,
		CSRFToken:   session.CSRFToken,
		ExpiresAt:   session.ExpiresAt,
		MFAVerified: session.MFAVerified,
	})
}

// --- Email verification ---

type verifyEmailRequest struct {
	Token string `json:"token"`
}

func (a *API) verifyEmail(w http.ResponseWriter, r *http.Request) {
	if !validPreSessionCSRF(r) {
		writeError(w, http.StatusForbidden, "invalid_csrf", "missing or invalid form token — reload the page and try again")
		return
	}
	var req verifyEmailRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	userID, err := a.store.RedeemVerificationToken(r.Context(), auth.TokenHash(req.Token), store.PurposeVerifyEmail, a.now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "invalid_token", "this verification link is invalid or has expired")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not verify the email address")
		return
	}
	if err := a.store.MarkEmailVerified(r.Context(), userID); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not verify the email address")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "verified"})
}

type requestVerificationRequest struct {
	Email string `json:"email"`
}

// requestVerificationMessage is byte-identical whether or not the account
// exists or still needs verification, so the endpoint cannot be used to
// discover which residents hold accounts.
const requestVerificationMessage = "If that address is registered and still needs verification, a verification email is on its way."

// requestVerificationEmail is the pre-session resend path. The members who
// most need a fresh verification link are exactly the ones who cannot sign
// in — their first email was lost, deleted, or expired — so requiring a
// session for resend locked them out permanently. Keyed by email like
// forgot-password, with the same anti-enumeration response.
func (a *API) requestVerificationEmail(w http.ResponseWriter, r *http.Request) {
	if !validPreSessionCSRF(r) {
		writeError(w, http.StatusForbidden, "invalid_csrf", "missing or invalid form token — reload the page and try again")
		return
	}
	var req requestVerificationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	email := normalizeEmail(req.Email)
	if validEmail(email) && a.emailEnabled {
		if user, err := a.store.UserByEmail(r.Context(), email); err == nil && !user.Disabled && user.EmailVerifiedAt == nil {
			a.sendVerificationEmail(r, email, user.DisplayName)
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": requestVerificationMessage})
}

// resendVerification lets a signed-in member request another verification
// email. The response is identical whether or not the address is already
// verified.
func (a *API) resendVerification(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	if user.EmailVerifiedAt == nil {
		a.sendVerificationEmail(r, user.Email, user.DisplayName)
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "if the address can be verified, a verification email is on its way"})
}

// sendVerificationEmail queues a verification email when delivery is enabled.
// When email is disabled the token is never created: verification then happens
// through the documented operator attestation path, and no email is falsely
// implied.
func (a *API) sendVerificationEmail(r *http.Request, email, displayName string) {
	if !a.emailEnabled {
		return
	}
	user, err := a.store.UserByEmail(r.Context(), email)
	if err != nil {
		return
	}
	raw, err := a.newStoreToken(r.Context(), user.ID, store.PurposeVerifyEmail, 24*time.Hour, nil)
	if err != nil {
		return
	}
	link := fmt.Sprintf("%s/verify-email?token=%s", strings.TrimRight(a.publicURL, "/"), raw)
	_, _ = a.store.CreateEmailJob(r.Context(), store.EmailJobInput{
		ToAddress:   email,
		Subject:     "Verify your Sun City Shadow Hills Meet & Eat account",
		Body:        fmt.Sprintf("Hello %s,\n\nPlease confirm this email address for your Meet & Eat account by opening this link within 24 hours:\n\n%s\n\nIf you did not create this account, you can ignore this message.\n", displayName, link),
		ScheduledAt: a.now(),
	})
}

// --- Password reset ---

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

const forgotPasswordMessage = "If an account exists for that email address, a password reset link is on its way."

func (a *API) forgotPassword(w http.ResponseWriter, r *http.Request) {
	if !validPreSessionCSRF(r) {
		writeError(w, http.StatusForbidden, "invalid_csrf", "missing or invalid form token — reload the page and try again")
		return
	}
	var req forgotPasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	email := normalizeEmail(req.Email)
	if validEmail(email) && a.emailEnabled {
		if user, err := a.store.UserByEmail(r.Context(), email); err == nil && !user.Disabled {
			if raw, err := a.newStoreToken(r.Context(), user.ID, store.PurposePasswordReset, time.Hour, nil); err == nil {
				link := fmt.Sprintf("%s/reset-password?token=%s", strings.TrimRight(a.publicURL, "/"), raw)
				_, _ = a.store.CreateEmailJob(r.Context(), store.EmailJobInput{
					ToAddress:   email,
					Subject:     "Reset your Sun City Shadow Hills Meet & Eat password",
					Body:        fmt.Sprintf("Hello %s,\n\nA password reset was requested for your account. Open this link within one hour to choose a new password:\n\n%s\n\nIf you did not request this, you can ignore this message - your password will not change.\n", user.DisplayName, link),
					ScheduledAt: a.now(),
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": forgotPasswordMessage})
}

type resetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (a *API) resetPassword(w http.ResponseWriter, r *http.Request) {
	if !validPreSessionCSRF(r) {
		writeError(w, http.StatusForbidden, "invalid_csrf", "missing or invalid form token — reload the page and try again")
		return
	}
	var req resetPasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	// Validate before redeeming so a malformed password does not consume the
	// single-use token.
	if !a.bcryptAcquire() {
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusServiceUnavailable, "service_busy", "the service is busy — please try again in a moment")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	a.bcryptRelease()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_password", err.Error())
		return
	}
	tokenHash := auth.TokenHash(req.Token)
	userID, err := a.store.RedeemVerificationToken(r.Context(), tokenHash, store.PurposePasswordReset, a.now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "invalid_token", "this reset link is invalid, already used, or has expired")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not reset the password")
		return
	}
	if err := a.store.SetUserPasswordHash(r.Context(), userID, hash); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not reset the password")
		return
	}
	// A self-requested reset link could only arrive through the member's
	// mailbox, so redeeming it proves control of the address — closing the
	// gap where a member proved ownership yet stayed unable to sign in.
	// Operator-handed links are deliberately excluded: the operator, not
	// the mailbox, vouched for the member in that flow.
	issuer, issuerErr := a.store.VerificationTokenIssuer(r.Context(), tokenHash)
	if issuerErr == nil && issuer == nil {
		_ = a.store.MarkEmailVerified(r.Context(), userID)
	}
	// A reset is strong evidence of account concern: end every session,
	// including the one an attacker might hold.
	_ = a.store.DeleteSessionsForUser(r.Context(), userID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_reset"})
}

// --- Pre-session CSRF (finding F5) ---

// preSessionCSRF issues the double-submit token pair used by the sign-in,
// registration, and recovery forms before any session exists. The cookie is
// not HttpOnly because the browser must copy the value into the X-CSRF-Token
// header; the comparison is what matters, not confidentiality.
func (a *API) preSessionCSRF(w http.ResponseWriter, r *http.Request) {
	token, err := auth.NewCSRFToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create a form token")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "meetandeat_precsrf",
		Value:    token,
		Path:     "/",
		MaxAge:   3600,
		SameSite: http.SameSiteLaxMode,
		Secure:   a.secureCookies,
	})
	writeJSON(w, http.StatusOK, map[string]string{"csrf_token": token})
}

// validPreSessionCSRF implements the double-submit check for pre-session
// forms: the header must match the cookie exactly.
func validPreSessionCSRF(r *http.Request) bool {
	cookie, err := r.Cookie("meetandeat_precsrf")
	if err != nil || cookie.Value == "" {
		return false
	}
	header := r.Header.Get("X-CSRF-Token")
	return header != "" && subtle.ConstantTimeCompare([]byte(header), []byte(cookie.Value)) == 1
}

func (a *API) createSessionAndRespond(w http.ResponseWriter, r *http.Request, user store.User, status int) {
	rawToken, err := auth.NewToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create a sign-in session")
		return
	}
	csrfToken, err := auth.NewCSRFToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create a sign-in session")
		return
	}

	expires := a.now().Add(a.sessionTTL)
	session := store.Session{
		ID:        auth.TokenHash(rawToken),
		UserID:    user.ID,
		CSRFToken: csrfToken,
		ExpiresAt: expires,
		IPAddress: remoteIP(r),
		UserAgent: truncate(r.UserAgent(), 300),
	}
	if err := a.store.CreateSession(r.Context(), session); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create a sign-in session")
		return
	}
	// Bound concurrent sessions per account (finding F15): the oldest
	// sessions are evicted, never the newest, so the resident signing in is
	// never refused. Failure to enforce must not block sign-in.
	_ = a.store.EnforceSessionCap(r.Context(), user.ID, maxSessionsPerAccount, a.now())

	a.setSessionCookie(w, rawToken, expires)
	writeJSON(w, status, authResponse{User: user, CSRFToken: csrfToken, ExpiresAt: expires, MFAVerified: false})
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && strings.Contains(email, "@") && len(email) <= 254
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

// --- Account deletion (finding F12) ---

type deleteAccountRequest struct {
	Password string `json:"password"`
}

// deleteMyAccount handles DELETE /api/v1/me. Self-service deletion requires
// the account password as a re-authentication check, so a hijacked session
// alone cannot destroy the account. The last superuser cannot delete
// themselves — the site must never be locked out of itself.
func (a *API) deleteMyAccount(w http.ResponseWriter, r *http.Request) {
	user, session, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	var req deleteAccountRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Password == "" {
		writeError(w, http.StatusBadRequest, "password_required", "enter your password to delete your account")
		return
	}
	full, err := a.store.UserByID(r.Context(), user.ID)
	if err != nil {
		storeError(w, err, "account not found")
		return
	}
	if full.PasswordHash == "" || !auth.VerifyPassword(full.PasswordHash, req.Password) {
		writeError(w, http.StatusForbidden, "wrong_password", "that password does not match this account")
		return
	}
	if full.Role == "superuser" {
		count, err := a.store.CountActiveSuperusers(r.Context())
		if err == nil && count <= 1 {
			writeError(w, http.StatusConflict, "last_superuser", "you cannot delete the only superuser — appoint another superuser first")
			return
		}
	}
	// Audit-first: an unaudited account deletion must never happen.
	if !a.writeAuditEvent(w, r, store.RoleAuditEvent{
		ActorID:  user.ID,
		TargetID: user.ID,
		Action:   "self_delete_account",
		OldRole:  full.Role,
		NewRole:  "",
	}) {
		return
	}
	cancelled, err := a.store.DeleteUser(r.Context(), user.ID)
	if err != nil {
		storeError(w, err, "account not found")
		return
	}
	_ = session
	a.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":                  true,
		"upcomingSignupsCancelled": cancelled,
	})
}
