// Package api implements the versioned JSON API.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

const sessionCookieName = "meetandeat_session"

// API contains the HTTP handlers and dependencies for the application API.
type API struct {
	store             *store.Store
	secureCookies     bool
	uploadsDir        string
	emailEnabled      bool
	publicURL         string
	passkeyChallenges *passkeyChallengesStore
	sessionTTL        time.Duration
	loginThrottle     *loginThrottle
	bcryptSem         chan struct{}
	now               func() time.Time
}

// New creates an API instance.
func New(st *store.Store, secureCookies bool, uploadsDir ...string) *API {
	dir := ""
	if len(uploadsDir) > 0 {
		dir = uploadsDir[0]
	}
	return &API{
		store:             st,
		secureCookies:     secureCookies,
		uploadsDir:        dir,
		sessionTTL:        14 * 24 * time.Hour,
		publicURL:         "http://localhost:13000",
		passkeyChallenges: newPasskeyChallenges(),
		loginThrottle:     newLoginThrottle(),
		bcryptSem:         make(chan struct{}, defaultBcryptConcurrency),
		now:               time.Now,
	}
}

// WithEmailEnabled records whether the reminder email worker is running, so
// administrators can see delivery status on the dashboard. It returns the API
// for chaining at construction time.
func (a *API) WithEmailEnabled(enabled bool) *API {
	a.emailEnabled = enabled
	return a
}

// WithPublicURL sets the externally visible site URL used to build links in
// verification and recovery emails.
func (a *API) WithPublicURL(url string) *API {
	if url != "" {
		a.publicURL = url
	}
	return a
}

// RegisterRoutes registers all API routes on mux.
func (a *API) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/register", a.register)
	mux.HandleFunc("POST /api/v1/auth/login", a.login)
	mux.HandleFunc("POST /api/v1/auth/logout", a.logout)
	mux.HandleFunc("GET /api/v1/auth/me", a.me)
	mux.HandleFunc("DELETE /api/v1/me", a.deleteMyAccount)
	mux.HandleFunc("GET /api/v1/auth/csrf-token", a.preSessionCSRF)
	mux.HandleFunc("POST /api/v1/auth/verify-email", a.verifyEmail)
	mux.HandleFunc("POST /api/v1/auth/resend-verification", a.resendVerification)
	mux.HandleFunc("POST /api/v1/auth/request-verification", a.requestVerificationEmail)
	mux.HandleFunc("POST /api/v1/auth/forgot-password", a.forgotPassword)
	mux.HandleFunc("POST /api/v1/auth/reset-password", a.resetPassword)
	mux.HandleFunc("POST /api/v1/auth/passkeys/register/begin", a.passkeyRegisterBegin)
	mux.HandleFunc("POST /api/v1/auth/passkeys/register/finish", a.passkeyRegisterFinish)
	mux.HandleFunc("POST /api/v1/auth/passkeys/assert/begin", a.passkeyAssertBegin)
	mux.HandleFunc("POST /api/v1/auth/passkeys/assert/finish", a.passkeyAssertFinish)
	mux.HandleFunc("GET /api/v1/auth/passkeys", a.listPasskeys)
	mux.HandleFunc("DELETE /api/v1/auth/passkeys/{id}", a.deletePasskey)
	mux.HandleFunc("GET /api/v1/auth/sessions", a.listSessions)
	mux.HandleFunc("POST /api/v1/auth/sign-out-everywhere", a.signOutEverywhere)
	mux.HandleFunc("DELETE /api/v1/auth/sessions/{id}", a.deleteSession)

	mux.HandleFunc("GET /api/v1/events", a.listPublicEvents)
	mux.HandleFunc("GET /api/v1/events/{id}", a.getPublicEvent)
	mux.HandleFunc("POST /api/v1/events/{id}/signups", a.createSignup)
	mux.HandleFunc("DELETE /api/v1/signups/{id}", a.cancelSignup)
	mux.HandleFunc("GET /api/v1/me/signups", a.listMySignups)

	mux.HandleFunc("GET /api/v1/content/{key}", a.getPublicContent)

	mux.HandleFunc("GET /api/v1/admin/users", a.adminListUsers)
	mux.HandleFunc("GET /api/v1/admin/audit", a.adminListAuditEvents)
	mux.HandleFunc("PATCH /api/v1/admin/users/{id}", a.adminUpdateUser)
	mux.HandleFunc("POST /api/v1/admin/users/{id}/role", a.adminChangeUserRole)
	mux.HandleFunc("DELETE /api/v1/admin/users/{id}", a.adminDeleteUser)
	mux.HandleFunc("POST /api/v1/admin/users/{id}/attest", a.adminAttestUser)
	mux.HandleFunc("POST /api/v1/admin/users/{id}/reset-link", a.adminResetLink)
	mux.HandleFunc("GET /api/v1/admin/events", a.adminListEvents)
	mux.HandleFunc("POST /api/v1/admin/events", a.adminCreateEvent)
	mux.HandleFunc("GET /api/v1/admin/events/{id}", a.adminGetEvent)
	mux.HandleFunc("PUT /api/v1/admin/events/{id}", a.adminUpdateEvent)
	mux.HandleFunc("DELETE /api/v1/admin/events/{id}", a.adminDeleteEvent)
	mux.HandleFunc("GET /api/v1/admin/events/{id}/signups", a.adminListSignups)
	mux.HandleFunc("GET /api/v1/admin/content", a.adminListContent)
	mux.HandleFunc("PUT /api/v1/admin/content/{key}", a.adminUpsertContent)
	mux.HandleFunc("GET /api/v1/admin/email-jobs", a.adminListEmailJobs)
	mux.HandleFunc("GET /api/v1/admin/email-status", a.adminEmailStatus)
	mux.HandleFunc("POST /api/v1/admin/uploads", a.createUpload)
	mux.HandleFunc("POST /api/v1/admin/markdown-preview", a.previewMarkdown)
	mux.HandleFunc("GET /api/v1/uploads/{name}", a.serveUpload)
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var body errorResponse
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must contain one JSON object")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := parsePositiveID(r.PathValue(name))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", name+" must be a positive integer")
		return 0, false
	}
	return id, true
}

func parsePositiveID(value string) (int64, error) {
	var id int64
	if _, err := fmt.Sscanf(value, "%d", &id); err != nil || id <= 0 || fmt.Sprint(id) != value {
		return 0, fmt.Errorf("invalid positive integer %q", value)
	}
	return id, nil
}

func storeError(w http.ResponseWriter, err error, notFoundMessage string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", notFoundMessage)
	case errors.Is(err, store.ErrDuplicateEmail):
		writeError(w, http.StatusConflict, "duplicate_email", "an account already exists for that email address")
	case errors.Is(err, store.ErrDuplicateSignup):
		writeError(w, http.StatusConflict, "duplicate_signup", "you are already signed up for this event")
	case errors.Is(err, store.ErrCapacityExceeded):
		writeError(w, http.StatusConflict, "event_full", "this event has reached its capacity")
	case errors.Is(err, store.ErrEventUnavailable):
		writeError(w, http.StatusConflict, "event_unavailable", "this event is not open for signups")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "the server could not complete the request")
	}
}
