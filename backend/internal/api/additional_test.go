package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func rawJSONRequestAdditional(t *testing.T, c *testClient, method, path, body string, includeCSRF bool) apiResponse {
	t.Helper()
	req, err := http.NewRequest(method, c.base+path, bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("build raw request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.HasPrefix(path, "/api/v1/auth/") && method == http.MethodPost {
		req.Header.Set("X-CSRF-Token", c.preCSRF())
	} else if includeCSRF && c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read raw response: %v", err)
	}
	return apiResponse{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: responseBody}
}

func TestAdditionalRejectsInvalidJSONAndIDs(t *testing.T) {
	h := newHarness(t)
	c := h.client()

	response := rawJSONRequestAdditional(t, c, http.MethodPost, "/api/v1/auth/register", `{bad json`, false)
	requireStatus(t, response, http.StatusBadRequest)
	if got := errorCode(t, response); got != "invalid_json" {
		t.Errorf("error code = %q, want invalid_json", got)
	}

	response = rawJSONRequestAdditional(t, c, http.MethodPost, "/api/v1/auth/register", `{} {"second":true}`, false)
	requireStatus(t, response, http.StatusBadRequest)

	for _, path := range []string{
		"/api/v1/events/not-an-id",
		"/api/v1/events/0",
		"/api/v1/signups/not-an-id",
	} {
		method := http.MethodGet
		if strings.HasPrefix(path, "/api/v1/signups") {
			method = http.MethodDelete
		}
		response := c.doJSON(method, path, nil, false)
		if method == http.MethodDelete {
			requireStatus(t, response, http.StatusUnauthorized)
			continue
		}
		requireStatus(t, response, http.StatusBadRequest)
	}
}

func TestAdditionalAuthValidationBranches(t *testing.T) {
	h := newHarness(t)
	c := h.client()

	tests := []struct {
		name  string
		email string
		pass  string
		user  string
	}{
		{"invalid email", "not-an-email", testPassword, "Valid Name"},
		{"empty display name", "person@example.com", testPassword, " "},
		{"long display name", "person@example.com", testPassword, strings.Repeat("x", 121)},
		{"short password", "person@example.com", "short", "Valid Name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response, _ := c.register(tt.email, tt.pass, tt.user)
			requireStatus(t, response, http.StatusBadRequest)
		})
	}

	c.mustRegister("person@example.com", "Valid Name")
	response, _ := c.login("person@example.com", "wrong-password")
	requireStatus(t, response, http.StatusUnauthorized)
}

func TestAdditionalEventValidationBranches(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin Person")

	long300 := strings.Repeat("x", 301)
	long160 := strings.Repeat("x", 161)
	longDescription := strings.Repeat("x", 50001)

	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"missing title", func(m map[string]any) { m["title"] = " " }},
		{"long title", func(m map[string]any) { m["title"] = strings.Repeat("x", 201) }},
		{"zero capacity", func(m map[string]any) { m["capacity"] = 0 }},
		{"large capacity", func(m map[string]any) { m["capacity"] = 1001 }},
		{"bad date", func(m map[string]any) { m["event_date"] = "06/15/2099" }},
		{"bad start", func(m map[string]any) { m["start_time"] = "6pm" }},
		{"bad end", func(m map[string]any) { m["end_time"] = "25:00" }},
		{"long description", func(m map[string]any) { m["description_md"] = longDescription }},
		{"long location", func(m map[string]any) { m["location"] = long300 }},
		{"long host", func(m map[string]any) { m["host_name"] = long160 }},
		{"long contact", func(m map[string]any) { m["host_contact"] = long300 }},
		{"bad banner scheme", func(m map[string]any) { m["banner_image"] = "javascript:alert(1)" }},
		{"bad protocol relative banner", func(m map[string]any) { m["banner_image"] = "//example.com/banner.jpg" }},
		{"long banner", func(m map[string]any) { m["banner_image"] = "https://example.com/" + strings.Repeat("x", 1000) }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			input := validEventInput("Validation Dinner", 10, nil)
			tt.mutate(input)
			response, _ := admin.createEvent(input)
			requireStatus(t, response, http.StatusBadRequest)
			if got := errorCode(t, response); got != "invalid_event" {
				t.Errorf("error code = %q, want invalid_event", got)
			}
		})
	}

	input := validEventInput("Relative Banner Dinner", 10, nil)
	input["banner_image"] = "/images/banner.jpg"
	response, _ := admin.createEvent(input)
	requireStatus(t, response, http.StatusCreated)
}

func TestAdditionalMissingResources(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin Person")

	for _, request := range []struct {
		method string
		path   string
		body   any
		want   int
	}{
		{http.MethodGet, "/api/v1/events/999", nil, http.StatusNotFound},
		{http.MethodGet, "/api/v1/admin/events/999", nil, http.StatusNotFound},
		{http.MethodPut, "/api/v1/admin/events/999", validEventInput("Missing", 10, nil), http.StatusNotFound},
		{http.MethodDelete, "/api/v1/admin/events/999", nil, http.StatusNotFound},
		{http.MethodPatch, "/api/v1/admin/users/999", map[string]any{"disabled": true}, http.StatusNotFound},
		{http.MethodGet, "/api/v1/content/missing", nil, http.StatusNotFound},
	} {
		response := admin.doJSON(request.method, request.path, request.body, true)
		requireStatus(t, response, request.want)
	}
}

func TestAdditionalContentAndEmailJobValidation(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin Person")

	response := admin.doJSON(http.MethodGet, "/api/v1/admin/content", nil, false)
	requireStatus(t, response, http.StatusOK)

	response = admin.doJSON(http.MethodPut, "/api/v1/admin/content/bad%20key", map[string]any{"content_md": "x"}, true)
	requireStatus(t, response, http.StatusBadRequest)

	response = admin.doJSON(http.MethodPut, "/api/v1/admin/content/home.hero", map[string]any{"content_md": strings.Repeat("x", 100001)}, true)
	requireStatus(t, response, http.StatusBadRequest)

	response = admin.doJSON(http.MethodGet, "/api/v1/admin/email-jobs?status=bogus", nil, false)
	requireStatus(t, response, http.StatusBadRequest)
	if got := errorCode(t, response); got != "invalid_status" {
		t.Errorf("error code = %q, want invalid_status", got)
	}
}

func TestAdditionalSignupValidationAndUnavailableEvent(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin Person")
	member := h.client()
	member.mustRegister("member@example.com", "Member Person")

	draftInput := validEventInput("Draft Dinner", 5, nil)
	draftInput["published"] = false
	draft := admin.mustCreateEvent(draftInput)

	response := member.doJSON(http.MethodPost, signupPath(draft.ID), map[string]any{"party_size": 1}, true)
	requireStatus(t, response, http.StatusConflict)
	if got := errorCode(t, response); got != "event_unavailable" {
		t.Errorf("error code = %q, want event_unavailable", got)
	}

	live := admin.mustCreateEvent(validEventInput("Live Dinner", 5, nil))
	response = member.doJSON(http.MethodPost, signupPath(live.ID), map[string]any{
		"party_size": 1,
		"notes":      strings.Repeat("x", 1001),
	}, true)
	requireStatus(t, response, http.StatusBadRequest)

	response = member.doJSON(http.MethodDelete, cancelSignupPath(999), nil, true)
	requireStatus(t, response, http.StatusNotFound)

	signup := mustSignup(t, member, live.ID, 1)
	response = admin.doJSON(http.MethodGet, adminEventPath(live.ID)+"/signups", nil, false)
	requireStatus(t, response, http.StatusOK)
	if !bytes.Contains(response.Body, []byte(`"id"`)) || !bytes.Contains(response.Body, []byte(signup.Status)) {
		t.Errorf("admin signup list response did not contain expected signup data: %s", string(response.Body))
	}
}

func TestAdminEmailStatusReportsDisabledWithCounts(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin Person")

	response := admin.doJSON(http.MethodGet, "/api/v1/admin/email-status", nil, false)
	if response.Status != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Status, response.Body)
	}
	var body struct {
		Enabled bool           `json:"enabled"`
		Counts  map[string]int `json:"counts"`
	}
	if err := json.Unmarshal(response.Body, &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Enabled {
		t.Fatal("harness has no email worker; expected enabled false")
	}
	if _, ok := body.Counts["pending"]; !ok {
		t.Fatalf("expected counts shape with pending key, got %+v", body.Counts)
	}
}

func TestAdminEmailStatusRequiresAdmin(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	response := member.doJSON(http.MethodGet, "/api/v1/admin/email-status", nil, false)
	if response.Status == http.StatusOK {
		t.Fatal("anonymous visitor must not read admin email status")
	}
}
