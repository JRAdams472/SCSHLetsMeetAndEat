package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/markdown"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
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

	target, err := a.store.UserByID(r.Context(), id)
	if err != nil {
		storeError(w, err, "user not found")
		return
	}
	// Privileged accounts may only be disabled or re-enabled by a superuser.
	if store.CanAdminister(target.Role) && admin.Role != "superuser" {
		writeError(w, http.StatusForbidden, "forbidden", "only a superuser can disable an administrator account")
		return
	}

	action := "enable"
	if *req.Disabled {
		action = "disable"
	}
	// Audit first: if the record cannot be written, the state change must
	// not happen either — an unaudited privilege action is worse than a
	// failed request. The reverse ordering here can produce a phantom audit
	// row if the update itself fails, which is noise rather than a hole.
	if !a.writeAuditEvent(w, r, store.RoleAuditEvent{
		ActorID:  admin.ID,
		TargetID: id,
		Action:   action,
		OldRole:  target.Role,
		NewRole:  target.Role,
	}) {
		return
	}
	user, err := a.store.DisableUser(r.Context(), id, *req.Disabled)
	if err != nil {
		if err == store.ErrLastSuperuser {
			writeError(w, http.StatusConflict, "last_superuser", "you cannot disable the only superuser — appoint another superuser first")
			return
		}
		storeError(w, err, "user not found")
		return
	}
	if *req.Disabled {
		_ = a.store.DeleteSessionsForUser(r.Context(), id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

// adminListAuditEvents serves GET /api/v1/admin/audit. The accountability
// log is superuser-only: it records exactly who did what to whom, and even
// the metadata (which member needed a reset, who was promoted) is sensitive
// in a small community.
func (a *API) adminListAuditEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireSuperuser(w, r); !ok {
		return
	}
	events, err := a.store.ListRoleAuditEventDetails(r.Context(), 200)
	if err != nil {
		storeError(w, err, "audit log not available")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

type adminRoleChangeRequest struct {
	Role              string `json:"role"`
	AttestationMethod string `json:"attestation_method"`
}

// adminChangeUserRole handles POST /api/v1/admin/users/{id}/role. Only a
// superuser may appoint or remove administrators, and only after recording
// how they verified the member's identity out of band. The web can never
// grant the superuser role itself.
func (a *API) adminChangeUserRole(w http.ResponseWriter, r *http.Request) {
	superuser, ok := a.requireSuperuser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req adminRoleChangeRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if req.Role != "member" && req.Role != "admin" {
		writeError(w, http.StatusBadRequest, "invalid_role", "roles can only be changed between member and administrator here")
		return
	}
	if id == superuser.ID {
		writeError(w, http.StatusBadRequest, "cannot_change_own_role", "you cannot change your own role")
		return
	}

	target, err := a.store.UserByID(r.Context(), id)
	if err != nil {
		storeError(w, err, "user not found")
		return
	}
	if target.Role == req.Role {
		writeError(w, http.StatusBadRequest, "role_unchanged", "this account already has that role")
		return
	}
	// Promoting anyone to administrator requires a recorded identity
	// attestation. Demotions revoke privilege and need no attestation.
	promoting := store.RoleRank(req.Role) > store.RoleRank(target.Role)
	if promoting && !store.ValidAttestationMethod(req.AttestationMethod) {
		writeError(w, http.StatusBadRequest, "attestation_required", "choose how you verified this member's identity before making them an administrator")
		return
	}
	if promoting && a.emailEnabled && target.EmailVerifiedAt == nil {
		writeError(w, http.StatusConflict, "email_unverified", "this member has not verified their email address yet — unverified accounts cannot become administrators")
		return
	}

	action := "demote"
	if promoting {
		action = "promote"
	}
	attestation := ""
	if promoting {
		attestation = req.AttestationMethod
	}
	// Audit-first, as with every privileged mutation: no audit row, no change.
	if !a.writeAuditEvent(w, r, store.RoleAuditEvent{
		ActorID:           superuser.ID,
		TargetID:          id,
		Action:            action,
		OldRole:           target.Role,
		NewRole:           req.Role,
		AttestationMethod: attestation,
	}) {
		return
	}
	updated, err := a.store.ChangeUserRole(r.Context(), id, req.Role)
	if err != nil {
		if err == store.ErrLastSuperuser {
			writeError(w, http.StatusConflict, "last_superuser", "you cannot remove the only superuser — provision another one first")
			return
		}
		storeError(w, err, "user not found")
		return
	}

	if promoting {
		_ = a.store.CreateIdentityAttestation(r.Context(), store.IdentityAttestation{
			UserID:     id,
			AttestedBy: superuser.ID,
			Method:     req.AttestationMethod,
		})
	}
	// Privilege changes take effect immediately for every device the account
	// is signed in on: all existing sessions are revoked.
	_ = a.store.DeleteSessionsForUser(r.Context(), id)

	writeJSON(w, http.StatusOK, map[string]any{"user": updated})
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

// adminAttestUser records an operator's out-of-band identity verification for
// a member. This is the sign-in verification path when email delivery is
// disabled, and it never marks the mailbox itself as verified.
func (a *API) adminAttestUser(w http.ResponseWriter, r *http.Request) {
	operator, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		Method string `json:"method"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !store.ValidAttestationMethod(req.Method) {
		writeError(w, http.StatusBadRequest, "invalid_method", "choose how you verified this member's identity")
		return
	}
	if _, err := a.store.UserByID(r.Context(), id); err != nil {
		storeError(w, err, "user not found")
		return
	}
	if err := a.store.CreateIdentityAttestation(r.Context(), store.IdentityAttestation{
		UserID:     id,
		AttestedBy: operator.ID,
		Method:     req.Method,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not record the verification")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "identity_attested"})
}

// adminResetLink is the documented operator-assisted recovery path. It issues
// a single-use reset token for a member whose identity the operator has
// verified out of band, and returns the raw link exactly once. Use it when
// the member cannot receive the reset email — most importantly when email
// delivery is disabled entirely.
//
// Two hard limits keep this from becoming a privilege-escalation path:
//   - The target must be an ordinary member. Privileged accounts never
//     recover through a link another person can see; their recovery is the
//     offline superuser path documented in docs/operations.md.
//   - The member's identity must already be attested. Issuing a reset link
//     hands over account control, so the operator must have verified who
//     they are talking to before pressing the button — the API enforces
//     what the operations guide merely instructed before.
func (a *API) adminResetLink(w http.ResponseWriter, r *http.Request) {
	operator, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	target, err := a.store.UserByID(r.Context(), id)
	if err != nil {
		storeError(w, err, "user not found")
		return
	}
	if store.CanAdminister(target.Role) {
		writeError(w, http.StatusForbidden, "forbidden", "administrator accounts cannot be recovered through operator reset links — use the documented offline recovery path")
		return
	}
	attested, err := a.store.HasIdentityAttestation(r.Context(), target.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create the reset link")
		return
	}
	if !attested {
		writeError(w, http.StatusConflict, "attestation_required", "confirm this member's identity first — record how you verified them, then issue the reset link")
		return
	}
	// A reset link is a bearer credential for the account: record exactly
	// who issued it and for whom — before the credential exists, so an
	// unaudited link can never be minted.
	if !a.writeAuditEvent(w, r, store.RoleAuditEvent{
		ActorID:  operator.ID,
		TargetID: target.ID,
		Action:   "reset_link_issued",
	}) {
		return
	}
	raw, err := a.newStoreToken(r.Context(), target.ID, store.PurposePasswordReset, 24*time.Hour, &operator.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create the reset link")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"reset_url": strings.TrimRight(a.publicURL, "/") + "/reset-password?token=" + raw,
	})
}

// adminDeleteUser handles DELETE /api/v1/admin/users/{id} (finding F12).
// Administrators may delete member accounts; only a superuser may delete an
// administrator account; superuser accounts can never be removed by someone
// else — the superuser uses self-service deletion. The last superuser can
// never be deleted.
func (a *API) adminDeleteUser(w http.ResponseWriter, r *http.Request) {
	admin, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if id == admin.ID {
		writeError(w, http.StatusBadRequest, "cannot_delete_self", "use your own account settings to delete your account")
		return
	}
	target, err := a.store.UserByID(r.Context(), id)
	if err != nil {
		storeError(w, err, "user not found")
		return
	}
	if target.Role == "superuser" {
		writeError(w, http.StatusForbidden, "forbidden", "a superuser account can only be deleted by the superuser themselves")
		return
	}
	if store.CanAdminister(target.Role) && admin.Role != "superuser" {
		writeError(w, http.StatusForbidden, "forbidden", "only a superuser can delete an administrator account")
		return
	}
	// Audit-first: an unaudited account deletion must never happen.
	if !a.writeAuditEvent(w, r, store.RoleAuditEvent{
		ActorID:  admin.ID,
		TargetID: id,
		Action:   "delete_account",
		OldRole:  target.Role,
		NewRole:  "",
	}) {
		return
	}
	cancelled, err := a.store.DeleteUser(r.Context(), id)
	if err != nil {
		storeError(w, err, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":                  true,
		"upcomingSignupsCancelled": cancelled,
	})
}
