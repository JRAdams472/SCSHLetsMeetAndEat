package api

import (
	"net"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/auth"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

type authResponse struct {
	User      store.User `json:"user"`
	CSRFToken string     `json:"csrf_token"`
	ExpiresAt time.Time  `json:"expires_at"`
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

func (a *API) register(w http.ResponseWriter, r *http.Request) {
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

	passwordHash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_password", err.Error())
		return
	}

	// Public registration always creates a member. There is deliberately no
	// way to gain a privileged role through this endpoint: administrators are
	// appointed by a superuser, and the first superuser is provisioned
	// offline against the target database before public launch.
	user, err := a.store.CreateUser(r.Context(), email, passwordHash, displayName, "member")
	if err != nil {
		storeError(w, err, "user not found")
		return
	}

	a.createSessionAndRespond(w, r, user, http.StatusCreated)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	user, err := a.store.UserByEmail(r.Context(), req.Email)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "email address or password is incorrect")
		return
	}
	if user.Disabled {
		writeError(w, http.StatusForbidden, "account_disabled", "this account has been disabled")
		return
	}
	if !auth.VerifyPassword(user.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "email address or password is incorrect")
		return
	}

	a.createSessionAndRespond(w, r, user, http.StatusOK)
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
		User:      user,
		CSRFToken: session.CSRFToken,
		ExpiresAt: session.ExpiresAt,
	})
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

	a.setSessionCookie(w, rawToken, expires)
	writeJSON(w, status, authResponse{User: user, CSRFToken: csrfToken, ExpiresAt: expires})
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
