package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

// maxSessionsPerAccount caps concurrent sessions per account (finding F15).
// Ten is generous for a resident with a phone, a tablet, and a computer while
// still bounding the session table churn one account can create.
const maxSessionsPerAccount = 10

type sessionInfo struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	IPAddress string    `json:"ip_address,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	Current   bool      `json:"current"`
}

// listSessions shows the account holder every device currently signed in to
// their account, in plain data the frontend can render in plain language.
func (a *API) listSessions(w http.ResponseWriter, r *http.Request) {
	user, session, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	sessions, err := a.store.ListSessionsForUser(r.Context(), user.ID, a.now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not list sessions")
		return
	}
	infos := make([]sessionInfo, 0, len(sessions))
	for _, s := range sessions {
		infos = append(infos, sessionInfo{
			ID:        s.ID,
			CreatedAt: s.CreatedAt,
			ExpiresAt: s.ExpiresAt,
			IPAddress: s.IPAddress,
			UserAgent: s.UserAgent,
			Current:   s.ID == session.ID,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": infos})
}

// signOutEverywhere ends every session except the one making the request, so
// a member who suspects their account is used elsewhere can cut those devices
// off without signing themselves out mid-task.
func (a *API) signOutEverywhere(w http.ResponseWriter, r *http.Request) {
	user, session, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	if err := a.store.DeleteOtherSessionsForUser(r.Context(), user.ID, session.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not sign out everywhere")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "other_sessions_ended"})
}

// deleteSession revokes one of the account holder's own sessions. The session
// ID in the path is the token hash, never the bearer token, so it is safe to
// expose to the owner — and useless to anyone else without the raw token.
func (a *API) deleteSession(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "invalid_id", "session id is required")
		return
	}
	if err := a.store.DeleteSessionForUser(r.Context(), user.ID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "that session does not exist")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not end the session")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "session_ended"})
}
