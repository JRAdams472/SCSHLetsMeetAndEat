package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/api"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

const (
	bootstrapAdminEmail = "admin@example.com"
	testPassword        = "correct horse battery"
)

type harness struct {
	t      *testing.T
	server *httptest.Server
	store  *store.Store
}

type testClient struct {
	t       *testing.T
	harness *harness
	base    string
	http    *http.Client
	csrf    string
	userID  int64
	role    string
	email   string
}

type apiResponse struct {
	Status int
	Header http.Header
	Body   []byte
}

type authEnvelope struct {
	User      store.User `json:"user"`
	CSRFToken string     `json:"csrf_token"`
	ExpiresAt time.Time  `json:"expires_at"`
}

type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type eventDTO struct {
	ID               int64      `json:"id"`
	Title            string     `json:"title"`
	BannerImage      string     `json:"banner_image"`
	EventDate        string     `json:"event_date"`
	StartTime        string     `json:"start_time"`
	EndTime          string     `json:"end_time"`
	DescriptionMD    string     `json:"description_md"`
	DescriptionHTML  string     `json:"description_html"`
	Location         string     `json:"location"`
	HostName         string     `json:"host_name"`
	HostContact      string     `json:"host_contact"`
	Capacity         int        `json:"capacity"`
	Published        bool       `json:"published"`
	PublishAt        *time.Time `json:"publish_at"`
	SignupCount      int        `json:"signup_count"`
	SpotsRemaining   int        `json:"spots_remaining"`
	PublicationState string     `json:"publication_state"`
}

type eventEnvelope struct {
	Event eventDTO `json:"event"`
}

type eventsEnvelope struct {
	Events []eventDTO `json:"events"`
}

type signupDTO struct {
	ID        int64  `json:"id"`
	EventID   int64  `json:"event_id"`
	UserID    *int64 `json:"user_id"`
	PartySize int    `json:"party_size"`
	Status    string `json:"status"`
	Notes     string `json:"notes"`
}

type signupEnvelope struct {
	Signup signupDTO `json:"signup"`
}

type contentDTO struct {
	ContentKey  string `json:"content_key"`
	ContentMD   string `json:"content_md"`
	ContentHTML string `json:"content_html"`
}

type contentEnvelope struct {
	Content contentDTO `json:"content"`
}

type emailJobDTO struct {
	ID          int64     `json:"id"`
	ToAddress   string    `json:"to_address"`
	Subject     string    `json:"subject"`
	Body        string    `json:"body"`
	Status      string    `json:"status"`
	ScheduledAt time.Time `json:"scheduled_at"`
}

type emailJobsEnvelope struct {
	EmailJobs []emailJobDTO `json:"email_jobs"`
}

type userEnvelope struct {
	User store.User `json:"user"`
}

type usersEnvelope struct {
	Users []store.User `json:"users"`
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWithEmail(t, false)
}

// newHarnessWithEmail builds the harness with the email-delivery flag the
// test needs: verification/recovery email queuing is only exercised with it
// enabled, while the default harness matches the email-off deployment.
func newHarnessWithEmail(t *testing.T, emailEnabled bool) *harness {
	t.Helper()

	databasePath := filepath.Join(t.TempDir(), "integration.sqlite")
	database, err := db.Open(databasePath)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	if err := db.Migrate(database); err != nil {
		database.Close()
		t.Fatalf("migrate test database: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	st := store.New(database)
	app := api.New(st, false, filepath.Join(t.TempDir(), "uploads")).WithEmailEnabled(emailEnabled)
	mux := http.NewServeMux()
	app.RegisterRoutes(mux)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return &harness{t: t, server: server, store: st}
}

func (h *harness) client() *testClient {
	h.t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		h.t.Fatalf("create cookie jar: %v", err)
	}
	base := strings.Replace(h.server.URL, "127.0.0.1", "localhost", 1)
	return &testClient{
		t:       h.t,
		harness: h,
		base:    base,
		http:    &http.Client{Jar: jar},
	}
}

func (c *testClient) doJSON(method, path string, body any, includeCSRF bool) apiResponse {
	c.t.Helper()
	return c.doJSONWithHeaders(method, path, body, includeCSRF, nil)
}

func (c *testClient) doJSONWithHeaders(method, path string, body any, includeCSRF bool, headers map[string]string) apiResponse {
	c.t.Helper()

	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatalf("build request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if includeCSRF && c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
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

func (r apiResponse) decode(t *testing.T, target any) {
	t.Helper()
	if len(bytes.TrimSpace(r.Body)) == 0 {
		t.Fatalf("response had status %d but no JSON body", r.Status)
	}
	if err := json.Unmarshal(r.Body, target); err != nil {
		t.Fatalf("decode response body %q: %v", string(r.Body), err)
	}
}

func requireStatus(t *testing.T, got apiResponse, want int) {
	t.Helper()
	if got.Status != want {
		t.Fatalf("status = %d, want %d; body: %s", got.Status, want, string(got.Body))
	}
}

func requireStatusOneOf(t *testing.T, got apiResponse, want ...int) {
	t.Helper()
	for _, status := range want {
		if got.Status == status {
			return
		}
	}
	t.Fatalf("status = %d, want one of %v; body: %s", got.Status, want, string(got.Body))
}

func errorCode(t *testing.T, response apiResponse) string {
	t.Helper()
	var body errorEnvelope
	response.decode(t, &body)
	return body.Error.Code
}

func requireJSONKeys(t *testing.T, response apiResponse, path string, keys ...string) {
	t.Helper()
	var decoded any
	response.decode(t, &decoded)
	var current any = decoded
	for _, part := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			t.Fatalf("JSON path %q is not an object at %q in %s", path, part, string(response.Body))
		}
		current, ok = object[part]
		if !ok {
			t.Fatalf("JSON path %q missing %q in %s", path, part, string(response.Body))
		}
	}
	object, ok := current.(map[string]any)
	if !ok {
		t.Fatalf("JSON path %q is not an object in %s", path, string(response.Body))
	}
	for _, key := range keys {
		if _, exists := object[key]; !exists {
			t.Fatalf("JSON object at %q missing key %q in %s", path, key, string(response.Body))
		}
	}
}

// preCSRF fetches the double-submit token pair required on the
// pre-session authentication forms. The cookie lands in the jar
// automatically; the returned token must be sent as the X-CSRF-Token header.
func (c *testClient) preCSRF() string {
	c.t.Helper()
	response := c.doJSON(http.MethodGet, "/api/v1/auth/csrf-token", nil, false)
	requireStatus(c.t, response, http.StatusOK)
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	response.decode(c.t, &body)
	if body.CSRFToken == "" {
		c.t.Fatalf("csrf-token endpoint returned no token")
	}
	return body.CSRFToken
}

// doPreSessionPOST posts to a pre-session endpoint with the double-submit
// token the endpoint requires.
func (c *testClient) doPreSessionPOST(path string, body any) apiResponse {
	c.t.Helper()
	token := c.preCSRF()

	var reader io.Reader
	encoded, err := json.Marshal(body)
	if err != nil {
		c.t.Fatalf("marshal request body: %v", err)
	}
	reader = bytes.NewReader(encoded)

	req, err := http.NewRequest(http.MethodPost, c.base+path, reader)
	if err != nil {
		c.t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", token)

	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatalf("read response body: %v", err)
	}
	return apiResponse{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: responseBody}
}

func (c *testClient) register(email, password, displayName string) (apiResponse, authEnvelope) {
	c.t.Helper()
	// Registration never creates a session anymore: the response is the
	// generic anti-enumeration message, so the envelope is always empty.
	response := c.doPreSessionPOST("/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     password,
		"display_name": displayName,
	})
	return response, authEnvelope{}
}

func (c *testClient) mustRegister(email, displayName string) authEnvelope {
	c.t.Helper()
	response, _ := c.register(email, testPassword, displayName)
	requireStatus(c.t, response, http.StatusCreated)
	c.harness.verifyEmailForTest(email)
	return c.mustLogin(email, testPassword)
}

// verifyEmailForTest marks the address verified directly in the store. Test
// setup uses this because sign-in requires verification and the real path is
// the emailed link — the token-flow tests exercise that path explicitly.
func (h *harness) verifyEmailForTest(email string) {
	h.t.Helper()
	user, err := h.store.UserByEmail(context.Background(), email)
	if err != nil {
		h.t.Fatalf("lookup user %s for verification: %v", email, err)
	}
	if err := h.store.MarkEmailVerified(context.Background(), user.ID); err != nil {
		h.t.Fatalf("verify email for %s: %v", email, err)
	}
}

// elevateMFA marks every session of the user second-factor verified, standing
// in for a completed passkey ceremony in test setup. The MFA-gate tests use
// the raw login helper instead, which performs no elevation.
func (h *harness) elevateMFA(userID int64) {
	h.t.Helper()
	if _, err := h.store.DB().Exec("UPDATE sessions SET mfa_verified = 1 WHERE user_id = ?", userID); err != nil {
		h.t.Fatalf("elevate mfa for user %d: %v", userID, err)
	}
}

// setRole promotes or demotes a user directly in the store. Test setup uses
// this because the API itself (correctly) allows role grants only from a
// superuser with attestation — the role-endpoint tests exercise that path
// explicitly.
func (h *harness) setRole(userID int64, role string) {
	h.t.Helper()
	if _, err := h.store.ChangeUserRole(context.Background(), userID, role); err != nil {
		h.t.Fatalf("set role %q for user %d: %v", role, userID, err)
	}
}

func (c *testClient) mustRegisterAdmin(email, displayName string) authEnvelope {
	c.t.Helper()
	auth := c.mustRegister(email, displayName)
	c.harness.setRole(auth.User.ID, "admin")
	auth.User.Role = "admin"
	c.role = "admin"
	return auth
}

func (c *testClient) mustRegisterSuperuser(email, displayName string) authEnvelope {
	c.t.Helper()
	auth := c.mustRegister(email, displayName)
	c.harness.setRole(auth.User.ID, "superuser")
	auth.User.Role = "superuser"
	c.role = "superuser"
	return auth
}

func (c *testClient) login(email, password string) (apiResponse, authEnvelope) {
	c.t.Helper()
	response := c.doPreSessionPOST("/api/v1/auth/login", map[string]any{
		"email":    email,
		"password": password,
	})
	var auth authEnvelope
	if response.Status >= 200 && response.Status < 300 {
		response.decode(c.t, &auth)
		c.csrf = auth.CSRFToken
		c.userID = auth.User.ID
		c.role = auth.User.Role
		c.email = auth.User.Email
	}
	return response, auth
}

func (c *testClient) mustLogin(email, password string) authEnvelope {
	c.t.Helper()
	response, auth := c.login(email, password)
	requireStatus(c.t, response, http.StatusOK)
	c.harness.elevateMFA(auth.User.ID)
	return auth
}

func (c *testClient) createEvent(input map[string]any) (apiResponse, eventDTO) {
	c.t.Helper()
	response := c.doJSON(http.MethodPost, "/api/v1/admin/events", input, true)
	var envelope eventEnvelope
	if response.Status >= 200 && response.Status < 300 {
		response.decode(c.t, &envelope)
	}
	return response, envelope.Event
}

func (c *testClient) mustCreateEvent(input map[string]any) eventDTO {
	c.t.Helper()
	response, event := c.createEvent(input)
	requireStatus(c.t, response, http.StatusCreated)
	return event
}

func validEventInput(title string, capacity int, publishAt *time.Time) map[string]any {
	body := map[string]any{
		"title":          title,
		"banner_image":   "https://example.com/banner.jpg",
		"event_date":     "2099-06-15",
		"start_time":     "18:00",
		"end_time":       "20:00",
		"description_md": "## Welcome\n\nBring **friends**.\n\n<script>alert('xss')</script>",
		"location":       "Community Hall",
		"host_name":      "Host Person",
		"host_contact":   "host@example.com",
		"capacity":       capacity,
		"published":      true,
	}
	if publishAt != nil {
		body["publish_at"] = publishAt.UTC().Format(time.RFC3339)
	}
	return body
}

func futureTime() time.Time {
	return time.Date(2099, 1, 1, 12, 0, 0, 0, time.UTC)
}

func pastTime() time.Time {
	return time.Date(2020, 1, 1, 12, 0, 0, 0, time.UTC)
}

func eventPath(id int64) string {
	return "/api/v1/events/" + strconv.FormatInt(id, 10)
}

func adminEventPath(id int64) string {
	return "/api/v1/admin/events/" + strconv.FormatInt(id, 10)
}

func adminUserPath(id int64) string {
	return "/api/v1/admin/users/" + strconv.FormatInt(id, 10)
}

func signupPath(eventID int64) string {
	return "/api/v1/events/" + strconv.FormatInt(eventID, 10) + "/signups"
}

func cancelSignupPath(signupID int64) string {
	return "/api/v1/signups/" + strconv.FormatInt(signupID, 10)
}

func mustGetPublicEvent(t *testing.T, c *testClient, id int64) eventDTO {
	t.Helper()
	response := c.doJSON(http.MethodGet, eventPath(id), nil, false)
	requireStatus(t, response, http.StatusOK)
	requireJSONKeys(t, response, "event", "signup_count", "spots_remaining", "publication_state")
	var envelope eventEnvelope
	response.decode(t, &envelope)
	return envelope.Event
}

func mustSignup(t *testing.T, c *testClient, eventID int64, partySize int) signupDTO {
	t.Helper()
	response := c.doJSON(http.MethodPost, signupPath(eventID), map[string]any{
		"party_size": partySize,
		"notes":      "looking forward to it",
	}, true)
	requireStatus(t, response, http.StatusCreated)
	var envelope signupEnvelope
	response.decode(t, &envelope)
	return envelope.Signup
}

func eventIDs(events []eventDTO) map[int64]bool {
	ids := make(map[int64]bool, len(events))
	for _, event := range events {
		ids[event.ID] = true
	}
	return ids
}

func TestAuthRegistrationLoginSessionLogoutAndCSRF(t *testing.T) {
	h := newHarness(t)

	admin := h.client()
	adminResponse, _ := admin.register("ADMIN@example.com ", testPassword, "Site Admin")
	requireStatus(t, adminResponse, http.StatusCreated)
	// Registration is generic and session-less: no cookie, no user payload,
	// and the same body whether or not the address already exists.
	if setCookies := adminResponse.Header.Values("Set-Cookie"); strings.Contains(strings.Join(setCookies, ";"), "meetandeat_session=") {
		t.Fatalf("registration must not set a session cookie: %v", setCookies)
	}
	// Regression guard for the removed bootstrap path: registering the
	// former BOOTSTRAP_ADMIN_EMAIL address must never grant a privileged role.
	registered, err := h.store.UserByEmail(context.Background(), bootstrapAdminEmail)
	if err != nil {
		t.Fatalf("registered user not found: %v", err)
	}
	if registered.Role != "member" {
		t.Fatalf("first user role = %q, want member (no bootstrap privilege)", registered.Role)
	}

	duplicate := h.client()
	duplicateResponse, _ := duplicate.register(bootstrapAdminEmail, testPassword, "Duplicate")
	requireStatus(t, duplicateResponse, http.StatusCreated)
	if string(duplicateResponse.Body) != string(adminResponse.Body) {
		t.Fatalf("duplicate registration body differs, enumeration leak. new: %s dup: %s", adminResponse.Body, duplicateResponse.Body)
	}

	shortPassword := h.client()
	shortResponse, _ := shortPassword.register("short@example.com", "short1234", "Short Password")
	requireStatus(t, shortResponse, http.StatusBadRequest)

	member := h.client()
	memberAuth := member.mustRegister("member@example.com", "Member One")
	if memberAuth.User.Role != "member" {
		t.Fatalf("normal user role = %q, want member", memberAuth.User.Role)
	}

	meResponse := member.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, meResponse, http.StatusOK)
	var me authEnvelope
	meResponse.decode(t, &me)
	if me.User.Email != "member@example.com" || me.CSRFToken == "" {
		t.Fatalf("unexpected /auth/me payload: %+v", me)
	}

	anonymous := h.client()
	anonymousMe := anonymous.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, anonymousMe, http.StatusUnauthorized)

	badLogin := h.client()
	badLoginResponse, _ := badLogin.login("member@example.com", "wrong password")
	requireStatus(t, badLoginResponse, http.StatusUnauthorized)

	freshLogin := h.client()
	freshAuth := freshLogin.mustLogin("member@example.com", testPassword)
	if freshAuth.User.ID != memberAuth.User.ID || freshAuth.CSRFToken == "" {
		t.Fatalf("unexpected login payload: %+v", freshAuth)
	}

	// Authenticated mutations require the CSRF header even when the session cookie is present.
	noCSRF := member.doJSON(http.MethodPost, "/api/v1/auth/logout", nil, false)
	requireStatus(t, noCSRF, http.StatusForbidden)
	if code := errorCode(t, noCSRF); code != "invalid_csrf" {
		t.Fatalf("logout without CSRF error code = %q, want invalid_csrf", code)
	}

	logoutResponse := member.doJSON(http.MethodPost, "/api/v1/auth/logout", nil, true)
	requireStatus(t, logoutResponse, http.StatusOK)
	afterLogout := member.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatus(t, afterLogout, http.StatusUnauthorized)
}

func TestDisabledUsersCannotLoginOrUseExistingSessions(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	adminAuth := admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")

	victim := h.client()
	victimAuth := victim.mustRegister("victim@example.com", "Victim")

	disableResponse := admin.doJSON(http.MethodPatch, adminUserPath(victimAuth.User.ID), map[string]any{
		"disabled": true,
	}, true)
	requireStatus(t, disableResponse, http.StatusOK)
	var disabled userEnvelope
	disableResponse.decode(t, &disabled)
	if !disabled.User.Disabled {
		t.Fatalf("disabled flag = false after disabling user: %+v", disabled.User)
	}

	// Either rejection is acceptable: implementations may revoke the session
	// outright (401) or retain it but reject the disabled account (403).
	existingSession := victim.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	requireStatusOneOf(t, existingSession, http.StatusUnauthorized, http.StatusForbidden)

	loginAttempt := h.client()
	loginResponse, _ := loginAttempt.login("victim@example.com", testPassword)
	requireStatus(t, loginResponse, http.StatusForbidden)

	selfDisable := admin.doJSON(http.MethodPatch, adminUserPath(adminAuth.User.ID), map[string]any{
		"disabled": true,
	}, true)
	requireStatus(t, selfDisable, http.StatusBadRequest)

	reenableResponse := admin.doJSON(http.MethodPatch, adminUserPath(victimAuth.User.ID), map[string]any{
		"disabled": false,
	}, true)
	requireStatus(t, reenableResponse, http.StatusOK)
	var reenabled userEnvelope
	reenableResponse.decode(t, &reenabled)
	if reenabled.User.Disabled {
		t.Fatalf("disabled flag = true after re-enabling user: %+v", reenabled.User)
	}

	relogin := h.client()
	reloginResponse, _ := relogin.login("victim@example.com", testPassword)
	requireStatus(t, reloginResponse, http.StatusOK)
}

func TestAdminRoutesRejectAnonymousAndMembers(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")
	member := h.client()
	member.mustRegister("member@example.com", "Member")
	anonymous := h.client()

	cases := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{name: "list users", method: http.MethodGet, path: "/api/v1/admin/users"},
		{name: "create event", method: http.MethodPost, path: "/api/v1/admin/events", body: validEventInput("Forbidden Event", 10, nil)},
	}

	for _, tc := range cases {
		t.Run(tc.name+" anonymous", func(t *testing.T) {
			response := anonymous.doJSON(tc.method, tc.path, tc.body, false)
			requireStatus(t, response, http.StatusUnauthorized)
		})
		t.Run(tc.name+" member", func(t *testing.T) {
			response := member.doJSON(tc.method, tc.path, tc.body, true)
			requireStatus(t, response, http.StatusForbidden)
		})
	}

	usersResponse := admin.doJSON(http.MethodGet, "/api/v1/admin/users", nil, false)
	requireStatus(t, usersResponse, http.StatusOK)
	var users usersEnvelope
	usersResponse.decode(t, &users)
	if len(users.Users) < 2 {
		t.Fatalf("admin user list length = %d, want at least 2", len(users.Users))
	}
}

func TestAdminEventCRUDAndMarkdownSanitization(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")

	input := validEventInput("Summer Potluck", 12, nil)
	withoutCSRF := admin.doJSON(http.MethodPost, "/api/v1/admin/events", input, false)
	requireStatus(t, withoutCSRF, http.StatusForbidden)

	createResponse, created := admin.createEvent(input)
	requireStatus(t, createResponse, http.StatusCreated)
	if created.ID == 0 {
		t.Fatal("created event did not include an id")
	}
	if created.Title != input["title"] ||
		created.BannerImage != input["banner_image"] ||
		created.EventDate != input["event_date"] ||
		created.StartTime != input["start_time"] ||
		created.EndTime != input["end_time"] ||
		created.Location != input["location"] ||
		created.HostName != input["host_name"] ||
		created.HostContact != input["host_contact"] ||
		created.Capacity != input["capacity"] ||
		!created.Published {
		t.Fatalf("created event did not round-trip input fields: %+v", created)
	}
	if !strings.Contains(created.DescriptionHTML, "<strong>friends</strong>") {
		t.Fatalf("rendered description did not contain Markdown HTML: %q", created.DescriptionHTML)
	}
	lowerHTML := strings.ToLower(created.DescriptionHTML)
	if strings.Contains(lowerHTML, "<script") || strings.Contains(lowerHTML, "onerror") {
		t.Fatalf("rendered event description contained unsafe HTML: %q", created.DescriptionHTML)
	}
	if created.SignupCount != 0 || created.SpotsRemaining != created.Capacity || created.PublicationState != "live" {
		t.Fatalf("unexpected counters/state on new event: %+v", created)
	}

	listResponse := admin.doJSON(http.MethodGet, "/api/v1/admin/events", nil, false)
	requireStatus(t, listResponse, http.StatusOK)
	var list eventsEnvelope
	listResponse.decode(t, &list)
	if !eventIDs(list.Events)[created.ID] {
		t.Fatalf("admin event list did not contain created event %d: %+v", created.ID, list.Events)
	}

	getResponse := admin.doJSON(http.MethodGet, adminEventPath(created.ID), nil, false)
	requireStatus(t, getResponse, http.StatusOK)
	var got eventEnvelope
	getResponse.decode(t, &got)
	if got.Event.ID != created.ID || got.Event.Title != created.Title {
		t.Fatalf("admin event get mismatch: %+v", got.Event)
	}

	updateInput := validEventInput("Updated Potluck", 15, nil)
	updateInput["description_md"] = "Updated **description**"
	updateResponse := admin.doJSON(http.MethodPut, adminEventPath(created.ID), updateInput, true)
	requireStatus(t, updateResponse, http.StatusOK)
	var updatedEnvelope eventEnvelope
	updateResponse.decode(t, &updatedEnvelope)
	if updatedEnvelope.Event.Title != "Updated Potluck" || updatedEnvelope.Event.Capacity != 15 || !strings.Contains(updatedEnvelope.Event.DescriptionHTML, "<strong>description</strong>") {
		t.Fatalf("updated event did not reflect PUT body: %+v", updatedEnvelope.Event)
	}

	deleteResponse := admin.doJSON(http.MethodDelete, adminEventPath(created.ID), nil, true)
	requireStatusOneOf(t, deleteResponse, http.StatusNoContent, http.StatusOK)
	afterDelete := admin.doJSON(http.MethodGet, adminEventPath(created.ID), nil, false)
	requireStatus(t, afterDelete, http.StatusNotFound)
}

func TestPublicEventFilteringByPublicationWindow(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")
	publicClient := h.client()

	futurePublish := futureTime()
	scheduled := admin.mustCreateEvent(validEventInput("Scheduled Event", 8, &futurePublish))
	pastPublish := pastTime()
	past := admin.mustCreateEvent(validEventInput("Past Publish Event", 8, &pastPublish))
	unscheduled := admin.mustCreateEvent(validEventInput("Immediately Live Event", 8, nil))
	draftInput := validEventInput("Draft Event", 8, nil)
	draftInput["published"] = false
	draft := admin.mustCreateEvent(draftInput)

	listResponse := publicClient.doJSON(http.MethodGet, "/api/v1/events", nil, false)
	requireStatus(t, listResponse, http.StatusOK)
	var list eventsEnvelope
	listResponse.decode(t, &list)
	ids := eventIDs(list.Events)

	if ids[scheduled.ID] {
		t.Fatalf("future publish_at event %d appeared in public list", scheduled.ID)
	}
	if ids[draft.ID] {
		t.Fatalf("draft event %d appeared in public list", draft.ID)
	}
	for _, event := range []eventDTO{past, unscheduled} {
		if !ids[event.ID] {
			t.Fatalf("publicly visible event %d missing from public list", event.ID)
		}
	}

	scheduledGet := publicClient.doJSON(http.MethodGet, eventPath(scheduled.ID), nil, false)
	requireStatus(t, scheduledGet, http.StatusNotFound)
	draftGet := publicClient.doJSON(http.MethodGet, eventPath(draft.ID), nil, false)
	requireStatus(t, draftGet, http.StatusNotFound)

	for _, event := range []eventDTO{past, unscheduled} {
		visible := mustGetPublicEvent(t, publicClient, event.ID)
		if visible.PublicationState != "live" {
			t.Fatalf("public event %d publication_state = %q, want live", event.ID, visible.PublicationState)
		}
		if visible.SpotsRemaining != visible.Capacity-visible.SignupCount {
			t.Fatalf("public event %d spots_remaining mismatch: %+v", event.ID, visible)
		}
	}

	adminScheduled := admin.doJSON(http.MethodGet, adminEventPath(scheduled.ID), nil, false)
	requireStatus(t, adminScheduled, http.StatusOK)
	var scheduledEnvelope eventEnvelope
	adminScheduled.decode(t, &scheduledEnvelope)
	if scheduledEnvelope.Event.PublicationState != "scheduled" {
		t.Fatalf("admin scheduled event state = %q, want scheduled", scheduledEnvelope.Event.PublicationState)
	}
}

func TestSignupValidationCapacityCancellationAndReSignup(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")
	event := admin.mustCreateEvent(validEventInput("Small Dinner", 3, nil))

	first := h.client()
	firstAuth := first.mustRegister("first@example.com", "First")
	second := h.client()
	second.mustRegister("second@example.com", "Second")

	anonymousSignup := h.client().doJSON(http.MethodPost, signupPath(event.ID), map[string]any{"party_size": 1}, false)
	requireStatus(t, anonymousSignup, http.StatusUnauthorized)
	tooLarge := first.doJSON(http.MethodPost, signupPath(event.ID), map[string]any{"party_size": 5}, true)
	requireStatus(t, tooLarge, http.StatusBadRequest)
	zero := first.doJSON(http.MethodPost, signupPath(event.ID), map[string]any{"party_size": 0}, true)
	requireStatus(t, zero, http.StatusBadRequest)

	firstSignup := mustSignup(t, first, event.ID, 2)
	if firstSignup.PartySize != 2 || firstSignup.EventID != event.ID || firstSignup.UserID == nil || *firstSignup.UserID != firstAuth.User.ID {
		t.Fatalf("unexpected signup response: %+v", firstSignup)
	}
	afterFirst := mustGetPublicEvent(t, h.client(), event.ID)
	if afterFirst.SignupCount != 2 {
		t.Fatalf("signup_count after first signup = %d, want 2", afterFirst.SignupCount)
	}
	if afterFirst.SpotsRemaining != 1 {
		t.Fatalf("spots_remaining after first signup = %d, want 1", afterFirst.SpotsRemaining)
	}

	overCapacity := second.doJSON(http.MethodPost, signupPath(event.ID), map[string]any{"party_size": 2}, true)
	requireStatus(t, overCapacity, http.StatusConflict)
	if code := errorCode(t, overCapacity); code != "event_full" {
		t.Fatalf("over-capacity error code = %q, want event_full", code)
	}

	duplicate := first.doJSON(http.MethodPost, signupPath(event.ID), map[string]any{"party_size": 1}, true)
	requireStatus(t, duplicate, http.StatusConflict)

	otherCancel := second.doJSON(http.MethodDelete, cancelSignupPath(firstSignup.ID), nil, true)
	requireStatus(t, otherCancel, http.StatusForbidden)

	adminCancel := admin.doJSON(http.MethodDelete, cancelSignupPath(firstSignup.ID), nil, true)
	requireStatus(t, adminCancel, http.StatusOK)
	var cancelledByAdmin signupEnvelope
	adminCancel.decode(t, &cancelledByAdmin)
	if cancelledByAdmin.Signup.Status != "cancelled" {
		t.Fatalf("cancelled signup status = %q, want cancelled", cancelledByAdmin.Signup.Status)
	}

	// Once cancelled, the same user may sign up again. Capacity consumed by the
	// cancelled signup must no longer block the new active signup.
	resigned := mustSignup(t, first, event.ID, 2)
	if resigned.ID == firstSignup.ID || resigned.Status == "cancelled" {
		t.Fatalf("re-signup did not create a new active signup: %+v", resigned)
	}

	ownerCancel := first.doJSON(http.MethodDelete, cancelSignupPath(resigned.ID), nil, true)
	requireStatus(t, ownerCancel, http.StatusOK)
	var cancelledByOwner signupEnvelope
	ownerCancel.decode(t, &cancelledByOwner)
	if cancelledByOwner.Signup.Status != "cancelled" {
		t.Fatalf("owner-cancelled signup status = %q, want cancelled", cancelledByOwner.Signup.Status)
	}
}

func TestSignupMutationsRequireCSRF(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")
	event := admin.mustCreateEvent(validEventInput("CSRF Dinner", 4, nil))
	member := h.client()
	member.mustRegister("member@example.com", "Member")

	signupWithoutCSRF := member.doJSON(http.MethodPost, signupPath(event.ID), map[string]any{"party_size": 1}, false)
	requireStatus(t, signupWithoutCSRF, http.StatusForbidden)

	signup := mustSignup(t, member, event.ID, 1)
	cancelWithoutCSRF := member.doJSON(http.MethodDelete, cancelSignupPath(signup.ID), nil, false)
	requireStatus(t, cancelWithoutCSRF, http.StatusForbidden)
}

func TestAdminContentMarkdownSanitizedAndPubliclyAvailable(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")

	markdown := "Welcome [home](https://example.com/welcome)\n\n" +
		"![club photo](/api/v1/uploads/photo.jpg)\n\n" +
		"<script>alert('xss')</script>\n" +
		"<img src=\"https://example.com/evil.jpg\" onerror=\"alert('xss')\">"

	anonymous := h.client()
	anonymousPut := anonymous.doJSON(http.MethodPut, "/api/v1/admin/content/home.hero", map[string]any{"content_md": markdown}, false)
	requireStatus(t, anonymousPut, http.StatusUnauthorized)

	withoutCSRF := admin.doJSON(http.MethodPut, "/api/v1/admin/content/home.hero", map[string]any{"content_md": markdown}, false)
	requireStatus(t, withoutCSRF, http.StatusForbidden)

	putResponse := admin.doJSON(http.MethodPut, "/api/v1/admin/content/home.hero", map[string]any{"content_md": markdown}, true)
	requireStatus(t, putResponse, http.StatusOK)
	var put contentEnvelope
	putResponse.decode(t, &put)
	if put.Content.ContentKey != "home.hero" || put.Content.ContentMD != markdown {
		t.Fatalf("content did not round-trip key/markdown: %+v", put.Content)
	}
	if !strings.Contains(put.Content.ContentHTML, `<a href="https://example.com/welcome"`) {
		t.Fatalf("content_html missing safe markdown link: %q", put.Content.ContentHTML)
	}
	if !strings.Contains(put.Content.ContentHTML, `<img src="/api/v1/uploads/photo.jpg"`) {
		t.Fatalf("content_html missing safe markdown image: %q", put.Content.ContentHTML)
	}
	lowerHTML := strings.ToLower(put.Content.ContentHTML)
	if strings.Contains(lowerHTML, "<script") || strings.Contains(lowerHTML, "onerror") {
		t.Fatalf("content_html contains unsafe markup: %q", put.Content.ContentHTML)
	}

	publicResponse := h.client().doJSON(http.MethodGet, "/api/v1/content/home.hero", nil, false)
	requireStatus(t, publicResponse, http.StatusOK)
	var publicContent contentEnvelope
	publicResponse.decode(t, &publicContent)
	if publicContent.Content.ContentHTML != put.Content.ContentHTML {
		t.Fatalf("public content HTML mismatch:\nadmin: %q\npublic: %q", put.Content.ContentHTML, publicContent.Content.ContentHTML)
	}
}

func TestSignupQueuesReminderEmailJobs(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")

	input := validEventInput("Reminder Picnic", 10, nil)
	input["event_date"] = "2099-08-20"
	event := admin.mustCreateEvent(input)

	member := h.client()
	member.mustRegister("reminder-member@example.com", "Reminder Member")
	mustSignup(t, member, event.ID, 2)

	jobsResponse := admin.doJSON(http.MethodGet, "/api/v1/admin/email-jobs?status=pending", nil, false)
	requireStatus(t, jobsResponse, http.StatusOK)
	var jobs emailJobsEnvelope
	jobsResponse.decode(t, &jobs)

	found := false
	for _, job := range jobs.EmailJobs {
		if job.ToAddress != "reminder-member@example.com" || job.Status != "pending" {
			continue
		}
		if strings.Contains(job.Subject, "Reminder Picnic") || strings.Contains(job.Body, "Reminder Picnic") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no pending reminder email job for member mentioned event title; jobs: %+v", jobs.EmailJobs)
	}
}

func TestListMySignups(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Admin")
	event := admin.mustCreateEvent(validEventInput("Mine Dinner", 10, nil))
	other := admin.mustCreateEvent(validEventInput("Other Dinner", 10, nil))

	member := h.client()
	member.mustRegister("mine@example.com", "Mine")
	stranger := h.client()
	stranger.mustRegister("stranger@example.com", "Stranger")

	anonymous := h.client().doJSON(http.MethodGet, "/api/v1/me/signups", nil, false)
	requireStatus(t, anonymous, http.StatusUnauthorized)

	empty := member.doJSON(http.MethodGet, "/api/v1/me/signups", nil, false)
	requireStatus(t, empty, http.StatusOK)
	var emptyList struct {
		Signups []signupDTO `json:"signups"`
	}
	empty.decode(t, &emptyList)
	if len(emptyList.Signups) != 0 {
		t.Fatalf("new member signup count = %d, want 0", len(emptyList.Signups))
	}

	mine := mustSignup(t, member, event.ID, 2)
	mustSignup(t, stranger, other.ID, 1)

	list := member.doJSON(http.MethodGet, "/api/v1/me/signups", nil, false)
	requireStatus(t, list, http.StatusOK)
	var decoded struct {
		Signups []signupDTO `json:"signups"`
	}
	list.decode(t, &decoded)
	if len(decoded.Signups) != 1 {
		t.Fatalf("member signup count = %d, want 1 (stranger signup must not leak)", len(decoded.Signups))
	}
	if decoded.Signups[0].ID != mine.ID || decoded.Signups[0].EventID != event.ID || decoded.Signups[0].PartySize != 2 {
		t.Fatalf("unexpected member signup row: %+v", decoded.Signups[0])
	}

	cancelled := member.doJSON(http.MethodDelete, cancelSignupPath(mine.ID), nil, true)
	requireStatus(t, cancelled, http.StatusOK)
	afterCancel := member.doJSON(http.MethodGet, "/api/v1/me/signups", nil, false)
	requireStatus(t, afterCancel, http.StatusOK)
	var decodedAfter struct {
		Signups []signupDTO `json:"signups"`
	}
	afterCancel.decode(t, &decodedAfter)
	if len(decodedAfter.Signups) != 1 || decodedAfter.Signups[0].Status != "cancelled" {
		t.Fatalf("cancelled signup should remain visible as cancelled: %+v", decodedAfter.Signups)
	}
}
