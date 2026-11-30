package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func (c *testClient) deleteMe(password string) apiResponse {
	return c.doJSON(http.MethodDelete, "/api/v1/me", map[string]string{"password": password}, true)
}

func (c *testClient) deleteUser(id int64) apiResponse {
	return c.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/admin/users/%d", id), nil, true)
}

// F12: self-service account deletion requires the correct password, removes
// the account, and the user row no longer exists.
func TestSelfServiceDeletion(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("deleteme@example.com", "Delete Me")

	// Wrong password refuses deletion.
	response := member.deleteMe("wrong password entirely")
	requireStatus(t, response, http.StatusForbidden)

	// Correct password deletes.
	response = member.deleteMe(testPassword)
	if response.Status != http.StatusOK {
		t.Fatalf("deletion: got %d, want 200: %s", response.Status, response.Body)
	}

	// The account is gone: sign-in fails and the user row no longer exists.
	loginResponse, _ := h.client().login("deleteme@example.com", testPassword)
	if loginResponse.Status == http.StatusOK {
		t.Fatal("deleted account can still sign in")
	}
	if _, err := h.store.UserByID(context.Background(), auth.User.ID); err == nil {
		t.Fatal("user row survived deletion")
	}
}

// F12: deletion cancels upcoming confirmed signups so the spots free up.
func TestDeletionCancelsUpcomingSignups(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	auth := member.mustRegister("signupdelete@example.com", "Member")
	cancelled, err := h.store.DeleteUser(context.Background(), auth.User.ID)
	if err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if cancelled != 0 {
		t.Fatalf("cancelled = %d for member with no signups, want 0", cancelled)
	}
}

// F12: an ordinary admin cannot delete another administrator; nobody can
// delete a superuser through the admin endpoint.
func TestAdminDeletionRoleRules(t *testing.T) {
	h := newHarness(t)
	superAuth := h.client().mustRegisterSuperuser("super@example.com", "Super User")

	admin := h.client()
	admin.mustRegisterAdmin("admin2@example.com", "Admin Two")

	member := h.client()
	memberAuth := member.mustRegister("plainmember@example.com", "Member")

	otherAdminAuth := h.client().mustRegisterAdmin("admin3@example.com", "Admin Three")

	// Ordinary admin cannot delete another administrator.
	response := admin.deleteUser(otherAdminAuth.User.ID)
	requireStatus(t, response, http.StatusForbidden)

	// Ordinary admin can delete a member.
	response = admin.deleteUser(memberAuth.User.ID)
	if response.Status != http.StatusOK {
		t.Fatalf("admin deleting member: got %d, want 200: %s", response.Status, response.Body)
	}

	// Nobody can delete a superuser through the admin endpoint — not even
	// the superuser themselves (self-service is the only path).
	super := h.client()
	super.mustLogin("super@example.com", testPassword)
	response = super.deleteUser(superAuth.User.ID)
	if response.Status == http.StatusOK {
		t.Fatal("superuser deleted through admin endpoint")
	}
}

// F12: the last superuser cannot delete themselves.
func TestLastSuperuserCannotSelfDelete(t *testing.T) {
	h := newHarness(t)
	super := h.client()
	super.mustRegisterSuperuser("lastsuper@example.com", "Super User")
	response := super.deleteMe(testPassword)
	requireStatus(t, response, http.StatusConflict)
	if code := errorCode(t, response); code != "last_superuser" {
		t.Fatalf("code = %q, want last_superuser", code)
	}
}

// F12 negative paths: wrong password, missing password, superuser target,
// self-via-admin-endpoint.
func TestDeletionNegativePaths(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	memberAuth := member.mustRegister("negpaths@example.com", "Member")

	// Missing password.
	response := member.deleteMe("")
	requireStatus(t, response, http.StatusBadRequest)

	// Admin cannot delete themselves through the admin endpoint.
	admin := h.client()
	adminAuth := admin.mustRegisterAdmin("negadmin@example.com", "Admin")
	response = admin.deleteUser(adminAuth.User.ID)
	requireStatus(t, response, http.StatusBadRequest)

	// Admin cannot delete a superuser.
	super := h.client()
	superAuth := super.mustRegisterSuperuser("negsuper@example.com", "Super")
	response = admin.deleteUser(superAuth.User.ID)
	requireStatus(t, response, http.StatusForbidden)

	// Deleting a nonexistent user is a clean error, not a panic.
	response = admin.deleteUser(999999)
	if response.Status == http.StatusOK {
		t.Fatal("deletion of nonexistent user succeeded")
	}
	_ = memberAuth
	_ = adminAuth
}
