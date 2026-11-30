package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

// passkeyUser adapts a store user and its credentials to the WebAuthn
// library's user interface.
type passkeyUser struct {
	user        store.User
	credentials []webauthn.Credential
}

func (u passkeyUser) WebAuthnID() []byte {
	id := make([]byte, 8)
	for i := range id {
		id[i] = byte(u.user.ID >> (8 * (7 - i)))
	}
	return id
}
func (u passkeyUser) WebAuthnName() string        { return u.user.Email }
func (u passkeyUser) WebAuthnDisplayName() string { return u.user.DisplayName }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential {
	return u.credentials
}

// passkeyChallengesStore holds pending ceremony state server-side, keyed by
// the owning session id. Entries expire with the ceremony timeout; a janitor
// keeps the map bounded.
type passkeyChallengesStore struct {
	mu      sync.Mutex
	entries map[string]passkeyChallenge
}

type passkeyChallenge struct {
	data      webauthn.SessionData
	expiresAt time.Time
}

func newPasskeyChallenges() *passkeyChallengesStore {
	ps := &passkeyChallengesStore{entries: map[string]passkeyChallenge{}}
	go func() {
		for range time.Tick(5 * time.Minute) {
			ps.mu.Lock()
			for key, entry := range ps.entries {
				if time.Now().After(entry.expiresAt) {
					delete(ps.entries, key)
				}
			}
			ps.mu.Unlock()
		}
	}()
	return ps
}

func (ps *passkeyChallengesStore) put(key string, data webauthn.SessionData) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	ps.entries[key] = passkeyChallenge{data: data, expiresAt: time.Now().Add(10 * time.Minute)}
}

func (ps *passkeyChallengesStore) take(key string) (webauthn.SessionData, bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	entry, ok := ps.entries[key]
	delete(ps.entries, key)
	if !ok || time.Now().After(entry.expiresAt) {
		return webauthn.SessionData{}, false
	}
	return entry.data, true
}

// webauthnFor builds the ceremony configuration from the request, so local
// development and the production origin both work without extra settings.
func (a *API) webauthnFor(r *http.Request) (*webauthn.WebAuthn, error) {
	scheme := "http"
	if r.TLS != nil || a.secureCookies {
		scheme = "https"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto == "https" {
		scheme = "https"
	}
	host := r.Host
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); forwarded != "" {
		host = forwarded
	}
	origin := scheme + "://" + host
	rpID := host
	if i := strings.IndexByte(rpID, ':'); i >= 0 {
		rpID = rpID[:i]
	}
	return webauthn.New(&webauthn.Config{
		RPDisplayName: "Sun City Shadow Hills Meet & Eat",
		RPID:          rpID,
		RPOrigins:     []string{origin},
	})
}

func (a *API) loadPasskeyUser(r *http.Request, user store.User) (passkeyUser, error) {
	rows, err := a.store.PasskeysForUser(r.Context(), user.ID)
	if err != nil {
		return passkeyUser{}, err
	}
	creds := make([]webauthn.Credential, 0, len(rows))
	for _, row := range rows {
		creds = append(creds, webauthn.Credential{
			ID:        row.CredentialID,
			PublicKey: row.PublicKey,
		})
	}
	return passkeyUser{user: user, credentials: creds}, nil
}

// passkeyRegisterBegin starts enrollment for the signed-in member. Any member
// may enroll; privileged members MUST enroll before using the admin area.
func (a *API) passkeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	user, session, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	wa, err := a.webauthnFor(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "passkeys are unavailable")
		return
	}
	pu, err := a.loadPasskeyUser(r, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "passkeys are unavailable")
		return
	}
	creation, data, err := wa.BeginRegistration(pu,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not start passkey setup")
		return
	}
	a.passkeyChallenges.put("reg:"+session.ID, *data)
	writeJSON(w, http.StatusOK, creation)
}

// passkeyRegisterFinish completes enrollment. The request body is exactly the
// browser's ceremony output; the optional label rides in a header.
func (a *API) passkeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	user, session, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	data, ok := a.passkeyChallenges.take("reg:" + session.ID)
	if !ok {
		writeError(w, http.StatusBadRequest, "ceremony_expired", "the passkey setup expired - please start again")
		return
	}
	wa, err := a.webauthnFor(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "passkeys are unavailable")
		return
	}
	pu, err := a.loadPasskeyUser(r, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "passkeys are unavailable")
		return
	}

	label := strings.TrimSpace(r.Header.Get("X-Passkey-Label"))
	if label == "" {
		label = "passkey"
	}
	if len(label) > 80 {
		label = label[:80]
	}

	credential, err := wa.FinishRegistration(pu, data, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "passkey_failed", "the passkey ceremony did not complete")
		return
	}
	if err := a.store.CreatePasskeyCredential(r.Context(), store.PasskeyCredential{
		UserID:       user.ID,
		CredentialID: credential.ID,
		PublicKey:    credential.PublicKey,
		SignCount:    int64(credential.Authenticator.SignCount),
		Label:        label,
	}); err != nil {
		writeError(w, http.StatusConflict, "passkey_exists", "this passkey is already registered")
		return
	}
	// Completing enrollment proves possession of the authenticator: the
	// session is second-factor verified.
	_ = a.store.SetSessionMFAVerified(r.Context(), session.ID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "passkey_registered"})
}

// passkeyAssertBegin starts the second-factor ceremony for the signed-in
// member. Privileged members use it after password sign-in to unlock the
// admin area (step-up).
func (a *API) passkeyAssertBegin(w http.ResponseWriter, r *http.Request) {
	user, session, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	wa, err := a.webauthnFor(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "passkeys are unavailable")
		return
	}
	pu, err := a.loadPasskeyUser(r, user)
	if err != nil || len(pu.credentials) == 0 {
		writeError(w, http.StatusBadRequest, "no_passkey", "no passkey is registered on this account")
		return
	}
	assertion, data, err := wa.BeginLogin(pu)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not start passkey verification")
		return
	}
	a.passkeyChallenges.put("assert:"+session.ID, *data)
	writeJSON(w, http.StatusOK, assertion)
}

func (a *API) passkeyAssertFinish(w http.ResponseWriter, r *http.Request) {
	user, session, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	data, ok := a.passkeyChallenges.take("assert:" + session.ID)
	if !ok {
		writeError(w, http.StatusBadRequest, "ceremony_expired", "the passkey verification expired - please start again")
		return
	}
	wa, err := a.webauthnFor(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "passkeys are unavailable")
		return
	}
	pu, err := a.loadPasskeyUser(r, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "passkeys are unavailable")
		return
	}
	credential, err := wa.FinishLogin(pu, data, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "passkey_failed", "the passkey verification failed")
		return
	}

	// Clone detection: a sign count at or below the stored value means the
	// authenticator may have been copied. Authenticators with no counter
	// support legitimately report zero forever, so zero is accepted.
	stored, lookErr := a.store.PasskeyByCredentialID(r.Context(), credential.ID)
	if lookErr != nil {
		writeError(w, http.StatusUnauthorized, "passkey_failed", "the passkey verification failed")
		return
	}
	newCount := int64(credential.Authenticator.SignCount)
	if stored.SignCount != 0 && newCount != 0 && newCount <= stored.SignCount {
		writeError(w, http.StatusForbidden, "passkey_cloned", "this passkey appears to have been copied - sign in again or contact an organizer")
		return
	}
	_ = a.store.UpdatePasskeySignCount(r.Context(), stored.ID, newCount)
	_ = a.store.SetSessionMFAVerified(r.Context(), session.ID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "verified"})
}

func (a *API) listPasskeys(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	rows, err := a.store.PasskeysForUser(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not list passkeys")
		return
	}
	type passkeyView struct {
		ID         int64      `json:"id"`
		Label      string     `json:"label"`
		CreatedAt  time.Time  `json:"created_at"`
		LastUsedAt *time.Time `json:"last_used_at"`
	}
	views := make([]passkeyView, 0, len(rows))
	for _, row := range rows {
		views = append(views, passkeyView{ID: row.ID, Label: row.Label, CreatedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkeys": views})
}

func (a *API) deletePasskey(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid passkey id")
		return
	}
	count, err := a.store.CountPasskeys(r.Context(), user.ID)
	if err == nil && count <= 1 && store.CanAdminister(user.Role) {
		writeError(w, http.StatusConflict, "last_passkey", "privileged accounts must keep at least one passkey")
		return
	}
	if err := a.store.DeletePasskeyForUser(r.Context(), user.ID, id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "passkey not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not remove the passkey")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "passkey_removed"})
}
