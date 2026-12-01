package api_test

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/api"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

// doRawJSON is the malformed-body counterpart to testClient.doJSON: it sends
// exactly the bytes requested instead of first round-tripping through
// json.Marshal.
func (c *testClient) doRawJSON(method, path, body string, includeCSRF bool) apiResponse {
	c.t.Helper()

	req, err := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatalf("build raw request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	// Pre-session endpoints are unreachable without the double-submit pair,
	// so malformed-body tests for them carry a valid token automatically.
	if strings.HasPrefix(path, "/api/v1/auth/") && method == http.MethodPost {
		req.Header.Set("X-CSRF-Token", c.preCSRF())
	} else if includeCSRF && c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatalf("read response body: %v", err)
	}
	return apiResponse{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: responseBody}
}

func requireAPIError(t *testing.T, response apiResponse, wantStatus int, wantCode string) errorEnvelope {
	t.Helper()
	requireStatus(t, response, wantStatus)
	var body errorEnvelope
	response.decode(t, &body)
	if body.Error.Code != wantCode {
		t.Fatalf("error code = %q, want %q; body: %s", body.Error.Code, wantCode, string(response.Body))
	}
	return body
}

func requireAPIErrorMessage(t *testing.T, response apiResponse, wantStatus int, wantCode, wantMessage string) {
	t.Helper()
	body := requireAPIError(t, response, wantStatus, wantCode)
	if body.Error.Message != wantMessage {
		t.Fatalf("error message = %q, want %q; body: %s", body.Error.Message, wantMessage, string(response.Body))
	}
}

func coverageEventInput(mutate func(map[string]any)) map[string]any {
	input := validEventInput("Coverage Validation Event", 10, nil)
	if mutate != nil {
		mutate(input)
	}
	return input
}

func TestCoverageMalformedJSONBodies(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	adminAuth := admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")
	event := admin.mustCreateEvent(validEventInput("Malformed JSON Event", 4, nil))

	cases := []struct {
		name        string
		method      string
		path        string
		body        string
		includeCSRF bool
	}{
		{name: "register malformed", method: http.MethodPost, path: "/api/v1/auth/register", body: `{"email"`},
		{name: "login malformed", method: http.MethodPost, path: "/api/v1/auth/login", body: `{"email"`},
		{name: "create event malformed", method: http.MethodPost, path: "/api/v1/admin/events", body: `{"title"`, includeCSRF: true},
		{name: "update event malformed", method: http.MethodPut, path: adminEventPath(event.ID), body: `{"title"`, includeCSRF: true},
		{name: "update user malformed", method: http.MethodPatch, path: adminUserPath(adminAuth.User.ID), body: `{"disabled"`, includeCSRF: true},
		{name: "upsert content malformed", method: http.MethodPut, path: "/api/v1/admin/content/home.hero", body: `{"content_md"`, includeCSRF: true},
		{name: "signup malformed", method: http.MethodPost, path: signupPath(event.ID), body: `{"party_size"`, includeCSRF: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := admin.doRawJSON(tc.method, tc.path, tc.body, tc.includeCSRF)
			requireAPIErrorMessage(t, response, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		})
	}

	t.Run("multiple JSON objects are rejected", func(t *testing.T) {
		response := admin.doRawJSON(http.MethodPost, "/api/v1/auth/register", `{"email":"one@example.com","password":"correct horse battery","display_name":"One"} {"email":"two@example.com","password":"correct horse battery","display_name":"Two"}`, false)
		requireAPIErrorMessage(t, response, http.StatusBadRequest, "invalid_json", "request body must contain one JSON object")
	})

	t.Run("unknown JSON fields are rejected", func(t *testing.T) {
		response := admin.doRawJSON(http.MethodPost, "/api/v1/auth/login", `{"email":"member@example.com","password":"correct horse battery","unexpected":true}`, false)
		requireAPIErrorMessage(t, response, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
	})
}

func TestCoverageRegistrationLoginAndCSRFValidation(t *testing.T) {
	h := newHarness(t)
	client := h.client()

	invalidEmails := []string{
		"",
		"not-an-email",
		"@example.com",
		"missing-at-sign.example.com",
		strings.Repeat("a", 245) + "@example.com",
	}
	for _, email := range invalidEmails {
		t.Run("invalid email "+email, func(t *testing.T) {
			response, _ := client.register(email, testPassword, "Valid Name")
			requireAPIErrorMessage(t, response, http.StatusBadRequest, "invalid_email", "enter a valid email address")
		})
	}

	invalidDisplayNames := []string{"", "   ", strings.Repeat("n", 121)}
	for _, displayName := range invalidDisplayNames {
		t.Run("invalid display name", func(t *testing.T) {
			response, _ := client.register("display@example.com", testPassword, displayName)
			requireAPIErrorMessage(t, response, http.StatusBadRequest, "invalid_display_name", "enter a display name up to 120 characters")
		})
	}

	t.Run("overlong password", func(t *testing.T) {
		response, _ := client.register("long-password@example.com", strings.Repeat("p", 73), "Long Password")
		requireAPIErrorMessage(t, response, http.StatusBadRequest, "invalid_password", "password must be at most 72 bytes")
	})

	t.Run("unknown login email", func(t *testing.T) {
		response, _ := client.login("missing@example.com", testPassword)
		requireAPIErrorMessage(t, response, http.StatusUnauthorized, "invalid_credentials", "email address or password is incorrect")
	})

	member := h.client()
	member.mustRegister("csrf-member@example.com", "CSRF Member")
	originalCSRF := member.csrf
	member.csrf = "definitely-wrong"
	response := member.doJSON(http.MethodPost, "/api/v1/auth/logout", nil, true)
	member.csrf = originalCSRF
	requireAPIErrorMessage(t, response, http.StatusForbidden, "invalid_csrf", "missing or invalid CSRF token")
}

func TestCoverageRejectsInvalidPathIDs(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")

	cases := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{name: "public event", method: http.MethodGet, path: "/api/v1/events/not-a-number"},
		{name: "admin get event", method: http.MethodGet, path: "/api/v1/admin/events/not-a-number"},
		{name: "admin update event", method: http.MethodPut, path: "/api/v1/admin/events/not-a-number", body: validEventInput("Invalid ID", 2, nil)},
		{name: "admin delete event", method: http.MethodDelete, path: "/api/v1/admin/events/not-a-number"},
		{name: "admin event signups", method: http.MethodGet, path: "/api/v1/admin/events/not-a-number/signups"},
		{name: "create signup", method: http.MethodPost, path: "/api/v1/events/not-a-number/signups", body: map[string]any{"party_size": 1}},
		{name: "cancel signup", method: http.MethodDelete, path: "/api/v1/signups/not-a-number"},
		{name: "admin update user", method: http.MethodPatch, path: "/api/v1/admin/users/not-a-number", body: map[string]any{"disabled": false}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := admin.doJSON(tc.method, tc.path, tc.body, true)
			requireAPIErrorMessage(t, response, http.StatusBadRequest, "invalid_id", "id must be a positive integer")
		})
	}

	for _, badID := range []string{"0", "-1", "1.5"} {
		t.Run("public event id "+badID, func(t *testing.T) {
			response := admin.doJSON(http.MethodGet, "/api/v1/events/"+badID, nil, false)
			requireAPIErrorMessage(t, response, http.StatusBadRequest, "invalid_id", "id must be a positive integer")
		})
	}
}

func TestCoverageAdminRoutesRejectMembersBeforeOtherValidation(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	member.mustRegister("member@example.com", "Member")

	cases := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{name: "list events", method: http.MethodGet, path: "/api/v1/admin/events"},
		{name: "get event", method: http.MethodGet, path: adminEventPath(1)},
		{name: "update event", method: http.MethodPut, path: adminEventPath(1), body: validEventInput("Forbidden", 2, nil)},
		{name: "delete event", method: http.MethodDelete, path: adminEventPath(1)},
		{name: "list signups", method: http.MethodGet, path: "/api/v1/admin/events/1/signups"},
		{name: "list content", method: http.MethodGet, path: "/api/v1/admin/content"},
		{name: "upsert content", method: http.MethodPut, path: "/api/v1/admin/content/home.hero", body: map[string]any{"content_md": "hello"}},
		{name: "update user", method: http.MethodPatch, path: adminUserPath(1), body: map[string]any{"disabled": false}},
		{name: "list email jobs", method: http.MethodGet, path: "/api/v1/admin/email-jobs"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := member.doJSON(tc.method, tc.path, tc.body, true)
			requireAPIErrorMessage(t, response, http.StatusForbidden, "forbidden", "administrator access is required")
		})
	}
}

func TestCoverageEventFieldValidation(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")

	cases := []struct {
		name        string
		mutate      func(map[string]any)
		wantMessage string
	}{
		{
			name:        "missing title",
			mutate:      func(input map[string]any) { input["title"] = "   " },
			wantMessage: "event title is required",
		},
		{
			name:        "overlong title",
			mutate:      func(input map[string]any) { input["title"] = strings.Repeat("t", 201) },
			wantMessage: "event title must be 200 characters or fewer",
		},
		{
			name:        "zero capacity",
			mutate:      func(input map[string]any) { input["capacity"] = 0 },
			wantMessage: "event capacity must be between 1 and 1000",
		},
		{
			name:        "capacity above maximum",
			mutate:      func(input map[string]any) { input["capacity"] = 1001 },
			wantMessage: "event capacity must be between 1 and 1000",
		},
		{
			name:        "invalid calendar date",
			mutate:      func(input map[string]any) { input["event_date"] = "2099-02-30" },
			wantMessage: "event date must use YYYY-MM-DD",
		},
		{
			name:        "invalid start time",
			mutate:      func(input map[string]any) { input["start_time"] = "25:00" },
			wantMessage: "start time must use HH:MM",
		},
		{
			name:        "invalid end time",
			mutate:      func(input map[string]any) { input["end_time"] = "8pm" },
			wantMessage: "end time must use HH:MM",
		},
		{
			name:        "overlong description",
			mutate:      func(input map[string]any) { input["description_md"] = strings.Repeat("d", 50001) },
			wantMessage: "event description is too long",
		},
		{
			name:        "overlong location",
			mutate:      func(input map[string]any) { input["location"] = strings.Repeat("l", 301) },
			wantMessage: "location and host fields are too long",
		},
		{
			name:        "overlong host name",
			mutate:      func(input map[string]any) { input["host_name"] = strings.Repeat("h", 161) },
			wantMessage: "location and host fields are too long",
		},
		{
			name:        "overlong host contact",
			mutate:      func(input map[string]any) { input["host_contact"] = strings.Repeat("c", 301) },
			wantMessage: "location and host fields are too long",
		},
		{
			name:        "javascript banner URL",
			mutate:      func(input map[string]any) { input["banner_image"] = "javascript:alert(1)" },
			wantMessage: "banner image must be an image uploaded to this site (a site-relative path)",
		},
		{
			name:        "external https banner",
			mutate:      func(input map[string]any) { input["banner_image"] = "https://example.com/banner.jpg" },
			wantMessage: "banner image must be an image uploaded to this site (a site-relative path)",
		},
		{
			name:        "external http banner",
			mutate:      func(input map[string]any) { input["banner_image"] = "http://example.com/banner.jpg" },
			wantMessage: "banner image must be an image uploaded to this site (a site-relative path)",
		},
		{
			name:        "ftp banner URL",
			mutate:      func(input map[string]any) { input["banner_image"] = "ftp://example.com/banner.jpg" },
			wantMessage: "banner image must be an image uploaded to this site (a site-relative path)",
		},
		{
			name:        "protocol-relative banner URL",
			mutate:      func(input map[string]any) { input["banner_image"] = "//cdn.example.com/banner.jpg" },
			wantMessage: "banner image must be an image uploaded to this site (a site-relative path)",
		},
		{
			name:        "overlong banner URL",
			mutate:      func(input map[string]any) { input["banner_image"] = "https://example.com/" + strings.Repeat("b", 1000) },
			wantMessage: "banner image must be an image uploaded to this site (a site-relative path)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := admin.doJSON(http.MethodPost, "/api/v1/admin/events", coverageEventInput(tc.mutate), true)
			requireAPIErrorMessage(t, response, http.StatusBadRequest, "invalid_event", tc.wantMessage)
		})
	}

	t.Run("empty banner is accepted", func(t *testing.T) {
		response, event := admin.createEvent(coverageEventInput(func(input map[string]any) {
			input["banner_image"] = ""
		}))
		requireStatus(t, response, http.StatusCreated)
		if event.BannerImage != "" {
			t.Fatalf("empty banner round-trip = %q, want empty", event.BannerImage)
		}
	})

	t.Run("site-relative banner is accepted", func(t *testing.T) {
		response, event := admin.createEvent(coverageEventInput(func(input map[string]any) {
			input["banner_image"] = "/images/banner.jpg"
		}))
		requireStatus(t, response, http.StatusCreated)
		if event.BannerImage != "/images/banner.jpg" {
			t.Fatalf("relative banner round-trip = %q", event.BannerImage)
		}
	})
}

func TestCoverageNonexistentResources(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")
	const missingID = 987654

	cases := []struct {
		name        string
		method      string
		path        string
		body        any
		wantMessage string
	}{
		{name: "public event", method: http.MethodGet, path: eventPath(missingID), wantMessage: "event not found"},
		{name: "admin get event", method: http.MethodGet, path: adminEventPath(missingID), wantMessage: "event not found"},
		{name: "admin update event", method: http.MethodPut, path: adminEventPath(missingID), body: validEventInput("Missing", 2, nil), wantMessage: "event not found"},
		{name: "admin delete event", method: http.MethodDelete, path: adminEventPath(missingID), wantMessage: "event not found"},
		{name: "signup for event", method: http.MethodPost, path: signupPath(missingID), body: map[string]any{"party_size": 1}, wantMessage: "event not found"},
		{name: "cancel signup", method: http.MethodDelete, path: cancelSignupPath(missingID), wantMessage: "signup not found"},
		{name: "public content", method: http.MethodGet, path: "/api/v1/content/missing.key", wantMessage: "content not found"},
		{name: "admin update user", method: http.MethodPatch, path: adminUserPath(missingID), body: map[string]any{"disabled": false}, wantMessage: "user not found"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := admin.doJSON(tc.method, tc.path, tc.body, true)
			requireAPIErrorMessage(t, response, http.StatusNotFound, "not_found", tc.wantMessage)
		})
	}
}

func TestCoverageAdminContentAndEmailJobValidation(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	adminAuth := admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")

	missingDisabled := admin.doJSON(http.MethodPatch, adminUserPath(adminAuth.User.ID), map[string]any{}, true)
	requireAPIErrorMessage(t, missingDisabled, http.StatusBadRequest, "invalid_user_update", "disabled must be provided")

	invalidStatus := admin.doJSON(http.MethodGet, "/api/v1/admin/email-jobs?status=queued", nil, false)
	requireAPIErrorMessage(t, invalidStatus, http.StatusBadRequest, "invalid_status", "status must be pending, sent, or failed")

	longKey := strings.Repeat("k", 121)
	publicLongKey := h.client().doJSON(http.MethodGet, "/api/v1/content/"+longKey, nil, false)
	requireAPIErrorMessage(t, publicLongKey, http.StatusBadRequest, "invalid_content_key", "content key is invalid")

	for _, key := range []string{longKey, "bad%20key", "bad%09key", "bad%0Akey"} {
		t.Run("invalid admin content key "+key, func(t *testing.T) {
			response := admin.doJSON(http.MethodPut, "/api/v1/admin/content/"+key, map[string]any{"content_md": "hello"}, true)
			requireAPIErrorMessage(t, response, http.StatusBadRequest, "invalid_content_key", "content key is invalid")
		})
	}

	oversize := admin.doJSON(http.MethodPut, "/api/v1/admin/content/home.hero", map[string]any{
		"content_md": strings.Repeat("c", 100001),
	}, true)
	requireAPIErrorMessage(t, oversize, http.StatusBadRequest, "invalid_content", "content is too long")

	putResponse := admin.doJSON(http.MethodPut, "/api/v1/admin/content/home.hero", map[string]any{
		"content_md": "# Welcome",
	}, true)
	requireStatus(t, putResponse, http.StatusOK)

	contentListResponse := admin.doJSON(http.MethodGet, "/api/v1/admin/content", nil, false)
	requireStatus(t, contentListResponse, http.StatusOK)
	var contentList struct {
		Content []contentDTO `json:"content"`
	}
	contentListResponse.decode(t, &contentList)
	if len(contentList.Content) != 1 || contentList.Content[0].ContentKey != "home.hero" || contentList.Content[0].ContentMD != "# Welcome" {
		t.Fatalf("unexpected admin content list: %+v", contentList.Content)
	}
}

func TestCoverageAdminListSignups(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")
	event := admin.mustCreateEvent(validEventInput("Signup List Event", 4, nil))
	signup := mustSignup(t, admin, event.ID, 1)

	signupsResponse := admin.doJSON(http.MethodGet, adminEventPath(event.ID)+"/signups", nil, false)
	requireStatus(t, signupsResponse, http.StatusOK)
	var signups struct {
		Signups []signupDTO `json:"signups"`
	}
	signupsResponse.decode(t, &signups)
	if len(signups.Signups) != 1 || signups.Signups[0].ID != signup.ID || signups.Signups[0].EventID != event.ID {
		t.Fatalf("unexpected admin signup list: %+v", signups.Signups)
	}

	emptyResponse := admin.doJSON(http.MethodGet, "/api/v1/admin/events/987654/signups", nil, false)
	requireStatus(t, emptyResponse, http.StatusOK)
	var empty struct {
		Signups []signupDTO `json:"signups"`
	}
	emptyResponse.decode(t, &empty)
	if len(empty.Signups) != 0 {
		t.Fatalf("nonexistent event signup list length = %d, want 0", len(empty.Signups))
	}
}

func TestCoverageSignupValidationAndSpotsFloor(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")
	event := admin.mustCreateEvent(validEventInput("Capacity Floor Event", 4, nil))

	invalidJSON := admin.doRawJSON(http.MethodPost, signupPath(event.ID), `{"party_size"`, true)
	requireAPIErrorMessage(t, invalidJSON, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")

	tooMuchNotes := admin.doJSON(http.MethodPost, signupPath(event.ID), map[string]any{
		"party_size": 1,
		"notes":      strings.Repeat("n", 1001),
	}, true)
	requireAPIErrorMessage(t, tooMuchNotes, http.StatusBadRequest, "invalid_notes", "notes must be 1000 characters or fewer")

	signup := mustSignup(t, admin, event.ID, 4)
	if signup.PartySize != 4 {
		t.Fatalf("signup party size = %d, want 4", signup.PartySize)
	}

	update := validEventInput("Capacity Floor Event", 2, nil)
	updateResponse := admin.doJSON(http.MethodPut, adminEventPath(event.ID), update, true)
	requireStatus(t, updateResponse, http.StatusOK)

	public := mustGetPublicEvent(t, h.client(), event.ID)
	if public.Capacity != 2 || public.SignupCount != 4 || public.SpotsRemaining != 0 {
		t.Fatalf("overbooked event counters = capacity %d, signup_count %d, spots_remaining %d; want 2/4/0", public.Capacity, public.SignupCount, public.SpotsRemaining)
	}
}

func TestCoverageDraftAndScheduledRemainHidden(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")
	public := h.client()

	future := futureTime()
	scheduled := admin.mustCreateEvent(validEventInput("Coverage Scheduled", 4, &future))
	draftInput := validEventInput("Coverage Draft", 4, nil)
	draftInput["published"] = false
	draft := admin.mustCreateEvent(draftInput)

	for _, event := range []eventDTO{scheduled, draft} {
		response := public.doJSON(http.MethodGet, eventPath(event.ID), nil, false)
		requireAPIErrorMessage(t, response, http.StatusNotFound, "not_found", "event not found")

		signupResponse := admin.doJSON(http.MethodPost, signupPath(event.ID), map[string]any{"party_size": 1}, true)
		requireAPIErrorMessage(t, signupResponse, http.StatusConflict, "event_unavailable", "this event is not open for signups")
	}

	pastInput := validEventInput("Coverage Past Event", 4, nil)
	pastInput["event_date"] = "2020-01-02"
	past := admin.mustCreateEvent(pastInput)
	pastSignup := admin.doJSON(http.MethodPost, signupPath(past.ID), map[string]any{"party_size": 1}, true)
	requireAPIErrorMessage(t, pastSignup, http.StatusConflict, "event_unavailable", "this event is not open for signups")

	listResponse := public.doJSON(http.MethodGet, "/api/v1/events", nil, false)
	requireStatus(t, listResponse, http.StatusOK)
	var list eventsEnvelope
	listResponse.decode(t, &list)
	ids := eventIDs(list.Events)
	if ids[scheduled.ID] || ids[draft.ID] {
		t.Fatalf("hidden events appeared in public list: scheduled=%v draft=%v", ids[scheduled.ID], ids[draft.ID])
	}

	adminListResponse := admin.doJSON(http.MethodGet, "/api/v1/admin/events", nil, false)
	requireStatus(t, adminListResponse, http.StatusOK)
	var adminList eventsEnvelope
	adminListResponse.decode(t, &adminList)
	states := make(map[int64]string, len(adminList.Events))
	for _, event := range adminList.Events {
		states[event.ID] = event.PublicationState
	}
	if states[scheduled.ID] != "scheduled" || states[draft.ID] != "draft" {
		t.Fatalf("publication states = scheduled %q, draft %q", states[scheduled.ID], states[draft.ID])
	}
}

// coverageDirectHarness exercises the same routed handlers without httptest's
// network listener, which lets tests control httptest.NewRequest metadata such
// as RemoteAddr while still using the real store, schema, mux, and handlers.
type coverageDirectHarness struct {
	t        *testing.T
	database *sql.DB
	mux      *http.ServeMux
}

func newCoverageDirectHarness(t *testing.T) *coverageDirectHarness {
	t.Helper()
	databasePath := filepath.Join(t.TempDir(), "direct.sqlite")
	database, err := db.Open(databasePath)
	if err != nil {
		t.Fatalf("open direct test database: %v", err)
	}
	if err := db.Migrate(database); err != nil {
		database.Close()
		t.Fatalf("migrate direct test database: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	app := api.New(store.New(database), false)
	mux := http.NewServeMux()
	app.RegisterRoutes(mux)
	return &coverageDirectHarness{t: t, database: database, mux: mux}
}

func (h *coverageDirectHarness) execute(req *http.Request) apiResponse {
	h.t.Helper()
	recorder := httptest.NewRecorder()
	h.mux.ServeHTTP(recorder, req)
	response := recorder.Result()
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		h.t.Fatalf("read direct response body: %v", err)
	}
	return apiResponse{Status: response.StatusCode, Header: response.Header.Clone(), Body: body}
}

func (h *coverageDirectHarness) doJSON(method, path string, body any, headers map[string]string) apiResponse {
	h.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			h.t.Fatalf("marshal direct request body: %v", err)
		}
		reader = strings.NewReader(string(encoded))
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	return h.execute(req)
}

func coverageSessionCookie(t *testing.T, response apiResponse) string {
	t.Helper()
	for _, header := range response.Header.Values("Set-Cookie") {
		if !strings.HasPrefix(header, "meetandeat_session=") {
			continue
		}
		value := strings.TrimPrefix(header, "meetandeat_session=")
		if semicolon := strings.IndexByte(value, ';'); semicolon >= 0 {
			value = value[:semicolon]
		}
		if value != "" {
			return value
		}
	}
	t.Fatalf("response did not set a session cookie: %v", response.Header.Values("Set-Cookie"))
	return ""
}

// directPreSessionPOST posts to a pre-session endpoint through the direct
// harness with a manually constructed double-submit cookie/header pair.
func (h *coverageDirectHarness) directPreSessionPOST(path string, body any) apiResponse {
	h.t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		h.t.Fatalf("marshal direct pre-session body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(encoded)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "test-pre-session-token")
	req.AddCookie(&http.Cookie{Name: "meetandeat_precsrf", Value: "test-pre-session-token"})
	return h.execute(req)
}

// registerVerifyLogin creates an account, marks it verified directly in the
// database, and signs in through the real login endpoint — the session-
// creation path these coverage tests exercise.
func (h *coverageDirectHarness) registerVerifyLogin(email, displayName string) apiResponse {
	h.t.Helper()
	registerResponse := h.directPreSessionPOST("/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     testPassword,
		"display_name": displayName,
	})
	requireStatus(h.t, registerResponse, http.StatusCreated)
	if _, err := h.database.Exec("UPDATE users SET email_verified_at = CURRENT_TIMESTAMP WHERE email = ?", email); err != nil {
		h.t.Fatalf("verify %s: %v", email, err)
	}
	loginResponse := h.directPreSessionPOST("/api/v1/auth/login", map[string]any{
		"email":    email,
		"password": testPassword,
	})
	requireStatus(h.t, loginResponse, http.StatusOK)
	return loginResponse
}

func TestCoverageExpiredUnknownAndDisabledSessions(t *testing.T) {
	h := newCoverageDirectHarness(t)

	registerResponse := h.registerVerifyLogin("expiring@example.com", "Expiring User")
	cookie := coverageSessionCookie(t, registerResponse)

	if _, err := h.database.Exec("UPDATE sessions SET expires_at = '2000-01-01 00:00:00'"); err != nil {
		t.Fatalf("expire session: %v", err)
	}
	expired := h.doJSON(http.MethodGet, "/api/v1/auth/me", nil, map[string]string{"Cookie": "meetandeat_session=" + cookie})
	requireAPIErrorMessage(t, expired, http.StatusUnauthorized, "unauthenticated", "your sign-in has expired")

	unknown := h.doJSON(http.MethodGet, "/api/v1/auth/me", nil, map[string]string{"Cookie": "meetandeat_session=not-a-real-session"})
	requireAPIErrorMessage(t, unknown, http.StatusUnauthorized, "unauthenticated", "your sign-in has expired")

	disabledResponse := h.registerVerifyLogin("disabled-session@example.com", "Disabled User")
	disabledCookie := coverageSessionCookie(t, disabledResponse)
	if _, err := h.database.Exec("UPDATE users SET disabled = 1 WHERE email = 'disabled-session@example.com'"); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	disabled := h.doJSON(http.MethodGet, "/api/v1/auth/me", nil, map[string]string{"Cookie": "meetandeat_session=" + disabledCookie})
	requireAPIErrorMessage(t, disabled, http.StatusForbidden, "account_disabled", "this account has been disabled")
}

func TestCoverageSessionRequestMetadataFallbacks(t *testing.T) {
	h := newCoverageDirectHarness(t)
	if resp := h.directPreSessionPOST("/api/v1/auth/register", map[string]any{
		"email":        "metadata@example.com",
		"password":     testPassword,
		"display_name": "Metadata User",
	}); resp.Status != http.StatusCreated {
		t.Fatalf("register metadata user: status %d", resp.Status)
	}
	if _, err := h.database.Exec("UPDATE users SET email_verified_at = CURRENT_TIMESTAMP WHERE email = 'metadata@example.com'"); err != nil {
		t.Fatalf("verify metadata user: %v", err)
	}
	body, err := json.Marshal(map[string]any{
		"email":    "metadata@example.com",
		"password": testPassword,
	})
	if err != nil {
		t.Fatalf("marshal metadata login: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "test-pre-session-token")
	req.AddCookie(&http.Cookie{Name: "meetandeat_precsrf", Value: "test-pre-session-token"})
	req.Header.Set("User-Agent", strings.Repeat("u", 301))
	req.RemoteAddr = "not-a-host-port"

	response := h.execute(req)
	requireStatus(t, response, http.StatusOK)

	var userAgent, ipAddress string
	if err := h.database.QueryRow("SELECT user_agent, ip_address FROM sessions").Scan(&userAgent, &ipAddress); err != nil {
		t.Fatalf("read stored session metadata: %v", err)
	}
	if len(userAgent) != 300 {
		t.Fatalf("stored user agent length = %d, want 300", len(userAgent))
	}
	if ipAddress != "not-a-host-port" {
		t.Fatalf("stored fallback IP = %q, want %q", ipAddress, "not-a-host-port")
	}
}
