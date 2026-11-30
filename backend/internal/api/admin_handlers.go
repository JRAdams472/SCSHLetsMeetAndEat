package api

import (
	"net/http"
	"strings"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/markdown"
)

func (a *API) adminListUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	users, err := a.store.ListUsers(r.Context())
	if err != nil {
		storeError(w, err, "users not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

type adminUserUpdateRequest struct {
	Disabled *bool `json:"disabled"`
}

func (a *API) adminUpdateUser(w http.ResponseWriter, r *http.Request) {
	admin, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req adminUserUpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Disabled == nil {
		writeError(w, http.StatusBadRequest, "invalid_user_update", "disabled must be provided")
		return
	}
	if id == admin.ID && *req.Disabled {
		writeError(w, http.StatusBadRequest, "cannot_disable_self", "you cannot disable your own administrator account")
		return
	}
	user, err := a.store.SetUserDisabled(r.Context(), id, *req.Disabled)
	if err != nil {
		storeError(w, err, "user not found")
		return
	}
	if *req.Disabled {
		_ = a.store.DeleteSessionsForUser(r.Context(), id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (a *API) getPublicContent(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	if key == "" || len(key) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_content_key", "content key is invalid")
		return
	}
	content, err := a.store.ContentByKey(r.Context(), key)
	if err != nil {
		storeError(w, err, "content not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"content": content})
}

func (a *API) adminListContent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	content, err := a.store.ListContent(r.Context())
	if err != nil {
		storeError(w, err, "content not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"content": content})
}

type contentRequest struct {
	ContentMD string `json:"content_md"`
}

func (a *API) adminUpsertContent(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	key := strings.TrimSpace(r.PathValue("key"))
	if key == "" || len(key) > 120 || strings.ContainsAny(key, " \t\r\n") {
		writeError(w, http.StatusBadRequest, "invalid_content_key", "content key is invalid")
		return
	}
	var req contentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.ContentMD) > 100000 {
		writeError(w, http.StatusBadRequest, "invalid_content", "content is too long")
		return
	}
	html, err := markdown.Render(req.ContentMD)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_markdown", "content could not be rendered")
		return
	}
	content, err := a.store.UpsertContent(r.Context(), key, req.ContentMD, html, &user.ID)
	if err != nil {
		storeError(w, err, "content not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"content": content})
}

func (a *API) adminListEmailJobs(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && status != "pending" && status != "sent" && status != "failed" {
		writeError(w, http.StatusBadRequest, "invalid_status", "status must be pending, sent, or failed")
		return
	}
	jobs, err := a.store.ListEmailJobs(r.Context(), status, 200)
	if err != nil {
		storeError(w, err, "email jobs not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"email_jobs": jobs})
}

// adminEmailStatus reports whether reminder delivery is enabled and how the
// queue stands, so administrators can tell at a glance whether reminders are
// flowing or silently stuck — important on hosts where outbound SMTP is
// blocked and email must be explicitly disabled or reconfigured.
func (a *API) adminEmailStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	counts, err := a.store.CountEmailJobsByStatus(r.Context())
	if err != nil {
		storeError(w, err, "email status unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": a.emailEnabled,
		"counts":  counts,
	})
}
