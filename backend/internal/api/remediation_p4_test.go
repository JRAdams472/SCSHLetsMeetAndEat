package api_test

import (
	"net/http"
	"strconv"
	"testing"
)

// Phase 4 (MPE-369): audit accountability endpoint and external banner
// rejection regression coverage.

type auditListEnvelope struct {
	Events []struct {
		Action      string `json:"action"`
		ActorEmail  string `json:"actor_email"`
		TargetEmail string `json:"target_email"`
	} `json:"events"`
}

// TestAuditEndpointSuperuserOnly verifies the accountability log is served to
// the superuser with actor/target detail and refused to everyone else.
func TestAuditEndpointSuperuserOnly(t *testing.T) {
	h := newHarness(t)

	super := h.client()
	super.mustRegisterSuperuser("audit-super@example.com", "Audit Super")

	member := h.client()
	member.mustRegister("audit-member@example.com", "Audit Member")
	member.mustLogin("audit-member@example.com", testPassword)

	admin := h.client()
	admin.mustRegisterAdmin("audit-admin@example.com", "Audit Admin")

	// Generate a real audit event: superuser disables the member.
	disabled := true
	response := super.doJSON(http.MethodPatch, "/api/v1/admin/users/"+strconv.FormatInt(member.userID, 10), map[string]any{
		"disabled": &disabled,
	}, true)
	requireStatus(t, response, http.StatusOK)

	t.Run("superuser reads the audit log with actor and target detail", func(t *testing.T) {
		response := super.doJSON(http.MethodGet, "/api/v1/admin/audit", nil, false)
		requireStatus(t, response, http.StatusOK)
		var envelope auditListEnvelope
		response.decode(t, &envelope)
		if len(envelope.Events) == 0 {
			t.Fatal("audit log empty after a privileged action")
		}
		found := false
		for _, ev := range envelope.Events {
			if ev.TargetEmail == "audit-member@example.com" && ev.Action == "disable" {
				found = true
				if ev.ActorEmail != "audit-super@example.com" {
					t.Fatalf("actor email = %q, want audit-super@example.com", ev.ActorEmail)
				}
			}
		}
		if !found {
			t.Fatal("disable event not present in audit log")
		}
	})

	t.Run("admin cannot read the audit log", func(t *testing.T) {
		response := admin.doJSON(http.MethodGet, "/api/v1/admin/audit", nil, false)
		requireStatus(t, response, http.StatusForbidden)
	})

	t.Run("member cannot read the audit log", func(t *testing.T) {
		response := member.doJSON(http.MethodGet, "/api/v1/admin/audit", nil, false)
		if response.Status == http.StatusOK {
			t.Fatal("member must not read the audit log")
		}
	})

	t.Run("anonymous cannot read the audit log", func(t *testing.T) {
		anon := h.client()
		response := anon.doJSON(http.MethodGet, "/api/v1/admin/audit", nil, false)
		if response.Status == http.StatusOK {
			t.Fatal("anonymous must not read the audit log")
		}
	})
}

// TestExternalBannerRejected verifies external banner URLs are refused — the
// CSP can never render them — while site-relative upload paths are accepted.
func TestExternalBannerRejected(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin("banner-admin@example.com", "Banner Admin")

	for _, banner := range []string{
		"https://example.com/banner.jpg",
		"http://cdn.example.net/img.png",
		"//cdn.example.net/img.png",
	} {
		response := admin.doJSON(http.MethodPost, "/api/v1/admin/events", map[string]any{
			"title":          "Banner Test",
			"banner_image":   banner,
			"event_date":     "2099-06-15",
			"start_time":     "18:00",
			"end_time":       "20:00",
			"description_md": "Test",
			"location":       "Hall",
			"host_name":      "Host",
			"host_contact":   "host@example.com",
			"capacity":       10,
			"published":      true,
		}, true)
		if response.Status != http.StatusBadRequest {
			t.Fatalf("external banner %q: status = %d, want 400", banner, response.Status)
		}
	}

	response := admin.doJSON(http.MethodPost, "/api/v1/admin/events", map[string]any{
		"title":          "Banner OK",
		"banner_image":   "/uploads/real-photo.jpg",
		"event_date":     "2099-06-15",
		"start_time":     "18:00",
		"end_time":       "20:00",
		"description_md": "Test",
		"location":       "Hall",
		"host_name":      "Host",
		"host_contact":   "host@example.com",
		"capacity":       10,
		"published":      true,
	}, true)
	requireStatus(t, response, http.StatusCreated)
}
