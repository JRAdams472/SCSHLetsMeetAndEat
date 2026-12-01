package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func ctxb() context.Context {
	return context.Background()
}

func contains(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}

// signupForEvent signs the client up for an event and returns the signup id.
func signupForEvent(t *testing.T, c *testClient, eventID int64) int64 {
	t.Helper()
	response := c.doJSON(http.MethodPost, signupPath(eventID), map[string]any{
		"party_size": 2,
	}, true)
	requireStatus(t, response, http.StatusCreated)
	var envelope struct {
		Signup struct {
			ID int64 `json:"id"`
		} `json:"signup"`
	}
	response.decode(t, &envelope)
	return envelope.Signup.ID
}

func pendingJobsForSignup(t *testing.T, h *harness, signupID int64) int {
	t.Helper()
	jobs, err := h.store.ListEmailJobs(ctxb(), "pending", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs: %v", err)
	}
	count := 0
	for _, job := range jobs {
		if job.SignupID != nil && *job.SignupID == signupID {
			count++
		}
	}
	return count
}

func TestSignupQueuesRemindersAtomically(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin("p3-admin@example.com", "Admin One")
	event := admin.mustCreateEvent(validEventInput("Atomic Dinner", 10, nil))

	member := h.client()
	member.mustRegister("p3-member@example.com", "Member One")
	memberID := member.userID
	_ = memberID

	signupID := signupForEvent(t, member, event.ID)
	if got := pendingJobsForSignup(t, h, signupID); got == 0 {
		t.Fatal("expected reminder jobs queued atomically with the signup")
	}
}

func TestEventEditReconcilesReminders(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin("p3-admin2@example.com", "Admin Two")
	event := admin.mustCreateEvent(validEventInput("Reconcile Dinner", 10, nil))

	member := h.client()
	member.mustRegister("p3-member2@example.com", "Member Two")
	signupID := signupForEvent(t, member, event.ID)

	before := pendingJobsForSignup(t, h, signupID)
	if before == 0 {
		t.Fatal("expected reminders before the edit")
	}

	// Edit the event: new date far in the future. Reminders must be rebuilt,
	// not duplicated.
	input := validEventInput("Reconcile Dinner", 10, nil)
	input["event_date"] = "2099-12-20"
	response := admin.doJSON(http.MethodPut, adminEventPath(event.ID), input, true)
	requireStatus(t, response, http.StatusOK)

	after := pendingJobsForSignup(t, h, signupID)
	if after != before {
		t.Fatalf("expected %d reconciled reminders, got %d — jobs were duplicated or lost", before, after)
	}

	// The requeued copies must carry the new event date in the body.
	jobs, err := h.store.ListEmailJobs(ctxb(), "pending", 0)
	if err != nil {
		t.Fatalf("ListEmailJobs: %v", err)
	}
	found := false
	for _, job := range jobs {
		if job.SignupID != nil && *job.SignupID == signupID {
			found = true
			if !contains(job.Body, "2099-12-20") {
				t.Fatalf("reconciled reminder body does not mention the new date: %q", job.Body)
			}
		}
	}
	if !found {
		t.Fatal("no reconciled jobs found for the signup")
	}
}

func TestSignupCancelStillRemovesReminders(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin("p3-admin3@example.com", "Admin Three")
	event := admin.mustCreateEvent(validEventInput("Cancel Dinner", 10, nil))

	member := h.client()
	member.mustRegister("p3-member3@example.com", "Member Three")
	signupID := signupForEvent(t, member, event.ID)

	if got := pendingJobsForSignup(t, h, signupID); got == 0 {
		t.Fatal("expected reminders before cancellation")
	}
	response := member.doJSON(http.MethodDelete, "/api/v1/signups/"+itoa(signupID), nil, true)
	requireStatus(t, response, http.StatusOK)
	if got := pendingJobsForSignup(t, h, signupID); got != 0 {
		t.Fatalf("expected no pending reminders after cancellation, got %d", got)
	}
}
