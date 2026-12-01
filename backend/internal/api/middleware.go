package api

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/auth"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

var errUnauthenticated = errors.New("unauthenticated")

func (a *API) authenticate(w http.ResponseWriter, r *http.Request) (store.User, store.Session, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "please sign in")
		return store.User{}, store.Session{}, false
	}

	session, err := a.store.SessionByID(r.Context(), auth.TokenHash(cookie.Value))
	if err != nil || session.ExpiresAt.Before(a.now()) {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "your sign-in has expired")
		return store.User{}, store.Session{}, false
	}

	user, err := a.store.UserByID(r.Context(), session.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "please sign in")
		return store.User{}, store.Session{}, false
	}
	if user.Disabled {
		writeError(w, http.StatusForbidden, "account_disabled", "this account has been disabled")
		return store.User{}, store.Session{}, false
	}

	if requiresCSRF(r.Method) && !validCSRF(r.Header.Get("X-CSRF-Token"), session.CSRFToken) {
		writeError(w, http.StatusForbidden, "invalid_csrf", "missing or invalid CSRF token")
		return store.User{}, store.Session{}, false
	}

	return user, session, true
}

// requireAdmin enforces administrative capability — shared by admins and
// superusers. This is the only place the admin-capable role set is defined
// for endpoints; use store.CanAdminister everywhere instead of comparing
// against literal role strings.
func (a *API) requireAdmin(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	user, session, ok := a.authenticate(w, r)
	if !ok {
		return store.User{}, false
	}
	if !store.CanAdminister(user.Role) {
		writeError(w, http.StatusForbidden, "forbidden", "administrator access is required")
		return store.User{}, false
	}
	// Privileged access requires the second factor on this session. A
	// password-only session — even for a genuine administrator — cannot use
	// any admin endpoint; enrollment itself is not an admin endpoint, so a
	// brand-new privileged account can still set up its first passkey.
	if !session.MFAVerified {
		writeError(w, http.StatusForbidden, "mfa_required", "verify your passkey to use the admin area")
		return store.User{}, false
	}
	return user, true
}

// requireSuperuser enforces the superuser role, which alone may appoint or
// remove administrators and act on privileged accounts. It applies the same
// second-factor requirement as requireAdmin: a password-only superuser
// session must never be able to appoint or remove administrators, because
// role changes are the most sensitive operations in the application.
func (a *API) requireSuperuser(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	user, session, ok := a.authenticate(w, r)
	if !ok {
		return store.User{}, false
	}
	if user.Role != "superuser" {
		writeError(w, http.StatusForbidden, "forbidden", "superuser access is required")
		return store.User{}, false
	}
	if !session.MFAVerified {
		writeError(w, http.StatusForbidden, "mfa_required", "verify your passkey to manage administrator roles")
		return store.User{}, false
	}
	return user, true
}

func requiresCSRF(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

func validCSRF(got, want string) bool {
	return got != "" && want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (a *API) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   a.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *API) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   a.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// writeAuditEvent appends a privileged-action audit record and reports
// whether it succeeded. A failure writes a 500 to the caller: the audit
// trail is a compliance control, not decoration, so an action that cannot
// be recorded must not proceed. Callers write the audit event before the
// mutation it describes — the reverse order can produce unaudited actions,
// while audit-first can only produce a harmless phantom row when the
// mutation itself later fails.
func (a *API) writeAuditEvent(w http.ResponseWriter, r *http.Request, ev store.RoleAuditEvent) bool {
	if err := a.store.CreateRoleAuditEvent(r.Context(), ev); err != nil {
		writeError(w, http.StatusInternalServerError, "audit_failed", "the action could not be recorded — nothing was changed, please try again")
		return false
	}
	return true
}
