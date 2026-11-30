package api_test

import (
	"net/http"
	"testing"
)

// changeRole posts a role-change request and returns the raw response.
func changeRole(c *testClient, userID int64, body map[string]any) apiResponse {
	c.t.Helper()
	return c.doJSON(http.MethodPost, adminUserPath(userID)+"/role", body, true)
}

func TestSuperuserPromotesMemberToAdminWithAttestation(t *testing.T) {
	h := newHarness(t)

	super := h.client()
	super.mustRegisterSuperuser("root@example.com", "Root")

	member := h.client()
	memberAuth := member.mustRegister("promotable@example.com", "Promotable")

	promote := changeRole(super, memberAuth.User.ID, map[string]any{
		"role":               "admin",
		"attestation_method": "in-person",
	})
	requireStatus(t, promote, http.StatusOK)
	var updated userEnvelope
	promote.decode(t, &updated)
	if updated.User.Role != "admin" {
		t.Fatalf("role after promotion = %q, want admin", updated.User.Role)
	}

	// The promoted member's existing sessions are revoked: their old cookie
	// must no longer authenticate them.
	me := member.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, me, http.StatusUnauthorized)

	// After signing back in, the new role is active.
	relogin := member.mustLogin("promotable@example.com", testPassword)
	if relogin.User.Role != "admin" {
		t.Fatalf("role after re-login = %q, want admin", relogin.User.Role)
	}
}

func TestPromotionRequiresAttestation(t *testing.T) {
	h := newHarness(t)
	super := h.client()
	super.mustRegisterSuperuser("root@example.com", "Root")
	member := h.client()
	memberAuth := member.mustRegister("member@example.com", "Member")

	for _, body := range []map[string]any{
		{"role": "admin"},
		{"role": "admin", "attestation_method": ""},
		{"role": "admin", "attestation_method": "carrier-pigeon"},
	} {
		response := changeRole(super, memberAuth.User.ID, body)
		requireStatus(t, response, http.StatusBadRequest)
		if code := errorCode(t, response); code != "attestation_required" {
			t.Fatalf("error code = %q, want attestation_required (body %v)", code, body)
		}
	}

	// The member is unchanged.
	users := super.doJSON(http.MethodGet, "/api/v1/admin/users", nil, false)
	requireStatus(t, users, http.StatusOK)
	var list usersEnvelope
	users.decode(t, &list)
	for _, u := range list.Users {
		if u.ID == memberAuth.User.ID && u.Role != "member" {
			t.Fatalf("member role changed despite rejected promotions: %q", u.Role)
		}
	}
}

func TestRoleEndpointRejectsNonSuperusers(t *testing.T) {
	h := newHarness(t)
	super := h.client()
	superAuth := super.mustRegisterSuperuser("root@example.com", "Root")

	admin := h.client()
	admin.mustRegisterAdmin("admin@example.com", "Admin")

	member := h.client()
	member.mustRegister("member@example.com", "Member")

	anonymous := h.client()

	target := h.client()
	targetAuth := target.mustRegister("target@example.com", "Target")

	for _, c := range []*testClient{admin, member, anonymous} {
		response := changeRole(c, targetAuth.User.ID, map[string]any{
			"role":               "admin",
			"attestation_method": "in-person",
		})
		requireStatusOneOf(t, response, http.StatusForbidden, http.StatusUnauthorized)
	}

	// The superuser cannot change their own role.
	selfChange := changeRole(super, superAuth.User.ID, map[string]any{
		"role":               "member",
		"attestation_method": "in-person",
	})
	requireStatus(t, selfChange, http.StatusBadRequest)
	if code := errorCode(t, selfChange); code != "cannot_change_own_role" {
		t.Fatalf("self-change error code = %q, want cannot_change_own_role", code)
	}
}

func TestWebCanNeverGrantSuperuserRole(t *testing.T) {
	h := newHarness(t)
	super := h.client()
	super.mustRegisterSuperuser("root@example.com", "Root")
	target := h.client()
	targetAuth := target.mustRegister("target@example.com", "Target")

	response := changeRole(super, targetAuth.User.ID, map[string]any{
		"role":               "superuser",
		"attestation_method": "in-person",
	})
	requireStatus(t, response, http.StatusBadRequest)
	if code := errorCode(t, response); code != "invalid_role" {
		t.Fatalf("error code = %q, want invalid_role", code)
	}
}

func TestDemotionRevokesSessionsAndNeedsNoAttestation(t *testing.T) {
	h := newHarness(t)
	super := h.client()
	super.mustRegisterSuperuser("root@example.com", "Root")
	admin := h.client()
	adminAuth := admin.mustRegisterAdmin("admin@example.com", "Admin")

	demote := changeRole(super, adminAuth.User.ID, map[string]any{"role": "member"})
	requireStatus(t, demote, http.StatusOK)

	// Old session revoked.
	me := admin.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, me, http.StatusUnauthorized)

	// Re-login yields the member role and admin routes reject it.
	relogin := admin.mustLogin("admin@example.com", testPassword)
	if relogin.User.Role != "member" {
		t.Fatalf("role after demotion = %q, want member", relogin.User.Role)
	}
	users := admin.doJSON(http.MethodGet, "/api/v1/admin/users", nil, false)
	requireStatus(t, users, http.StatusForbidden)
}

func TestLastSuperuserCannotBeDemotedOrDisabled(t *testing.T) {
	h := newHarness(t)
	super := h.client()
	superAuth := super.mustRegisterSuperuser("root@example.com", "Root")

	// A second superuser is needed to attempt this through the API: the
	// sole superuser cannot act on themselves. Created directly in the
	// store because the web can never grant this role.
	second := h.client()
	secondAuth := second.mustRegister("second@example.com", "Second")
	h.setRole(secondAuth.User.ID, "superuser")
	second.mustLogin("second@example.com", testPassword)

	// Demoting the first superuser is allowed — one remains.
	demote := changeRole(second, superAuth.User.ID, map[string]any{"role": "member"})
	requireStatus(t, demote, http.StatusOK)

	// Second is now the last superuser and cannot demote themselves.
	selfDemote := changeRole(second, secondAuth.User.ID, map[string]any{"role": "member"})
	requireStatus(t, selfDemote, http.StatusBadRequest)

	// Disabling the last active superuser must be refused with a conflict.
	disable := second.doJSON(http.MethodPatch, adminUserPath(secondAuth.User.ID), map[string]any{"disabled": true}, true)
	requireStatusOneOf(t, disable, http.StatusBadRequest, http.StatusConflict)
}

func TestAdminCannotDisableOtherAdmins(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin("admin@example.com", "Admin")
	other := h.client()
	otherAuth := other.mustRegisterAdmin("other-admin@example.com", "Other Admin")

	response := admin.doJSON(http.MethodPatch, adminUserPath(otherAuth.User.ID), map[string]any{"disabled": true}, true)
	requireStatus(t, response, http.StatusForbidden)

	// Admins can still disable ordinary members.
	member := h.client()
	memberAuth := member.mustRegister("member@example.com", "Member")
	ok := admin.doJSON(http.MethodPatch, adminUserPath(memberAuth.User.ID), map[string]any{"disabled": true}, true)
	requireStatus(t, ok, http.StatusOK)
}

func TestSuperuserCanDisableAdmin(t *testing.T) {
	h := newHarness(t)
	super := h.client()
	super.mustRegisterSuperuser("root@example.com", "Root")
	admin := h.client()
	adminAuth := admin.mustRegisterAdmin("admin@example.com", "Admin")

	disable := super.doJSON(http.MethodPatch, adminUserPath(adminAuth.User.ID), map[string]any{"disabled": true}, true)
	requireStatus(t, disable, http.StatusOK)

	// Disabled admin sessions are revoked immediately.
	me := admin.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatusOneOf(t, me, http.StatusUnauthorized, http.StatusForbidden)
}

func TestAdminsAndSuperusersShareAdminAreaAccess(t *testing.T) {
	h := newHarness(t)
	super := h.client()
	super.mustRegisterSuperuser("root@example.com", "Root")
	admin := h.client()
	admin.mustRegisterAdmin("admin@example.com", "Admin")

	// Both roles reach the admin user list through the shared capability
	// check — the F11 requirement that no endpoint compares literal roles.
	for _, c := range []*testClient{super, admin} {
		response := c.doJSON(http.MethodGet, "/api/v1/admin/users", nil, false)
		requireStatus(t, response, http.StatusOK)
	}
}
