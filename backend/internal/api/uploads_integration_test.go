package api_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// tinyPNG is a minimal valid PNG (1x1 transparent pixel) used for upload tests.
var tinyPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00, 0x00,
	0x0A, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00, 0x00, 0x00, 0x00, 0x49,
	0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82,
}

func uploadImage(t *testing.T, c *testClient, filename string, data []byte) apiResponse {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, c.base+"/api/v1/admin/uploads", &buf)
	if err != nil {
		t.Fatalf("build upload request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("upload request: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read upload response: %v", err)
	}
	return apiResponse{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: body}
}

func TestAdminUploadImageAndServe(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Site Admin")

	resp := uploadImage(t, admin, "banner.png", tinyPNG)
	requireStatus(t, resp, http.StatusCreated)

	var envelope struct {
		Upload struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"upload"`
	}
	resp.decode(t, &envelope)
	if envelope.Upload.Name == "" || !strings.HasSuffix(envelope.Upload.Name, ".png") {
		t.Fatalf("unexpected upload name %q", envelope.Upload.Name)
	}
	if !strings.HasPrefix(envelope.Upload.URL, "/api/v1/uploads/") {
		t.Fatalf("unexpected upload url %q", envelope.Upload.URL)
	}

	// The image is served publicly (no session needed) with cache headers.
	anon := h.client()
	get := anon.doJSON(http.MethodGet, envelope.Upload.URL, nil, false)
	requireStatus(t, get, http.StatusOK)
	if !bytes.Equal(get.Body, tinyPNG) {
		t.Fatalf("served bytes differ from uploaded bytes")
	}
	if ct := get.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content type = %q, want image/png", ct)
	}
	if cc := get.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("cache control missing immutable: %q", cc)
	}
}

func TestUploadRejectsNonImage(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Site Admin")

	resp := uploadImage(t, admin, "notes.txt", []byte("hello, not an image"))
	requireStatus(t, resp, http.StatusBadRequest)
	var env errorEnvelope
	resp.decode(t, &env)
	if env.Error.Code != "unsupported_type" {
		t.Fatalf("code = %q, want unsupported_type", env.Error.Code)
	}
}

func TestUploadRequiresAdmin(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	member.mustRegister("member-upload@example.com", "Member Person")

	resp := uploadImage(t, member, "banner.png", tinyPNG)
	requireStatusOneOf(t, resp, http.StatusForbidden, http.StatusUnauthorized)
}

func TestServeUploadRejectsTraversalAndMissing(t *testing.T) {
	h := newHarness(t)
	anon := h.client()

	for _, path := range []string{
		"/api/v1/uploads/..%2F..%2Fetc%2Fpasswd",
		"/api/v1/uploads/nothexnothex.png",
		"/api/v1/uploads/0123456789abcdef0123456789abcdef.png", // valid shape, absent file
	} {
		resp := anon.doJSON(http.MethodGet, path, nil, false)
		if resp.Status != http.StatusNotFound && resp.Status != http.StatusBadRequest {
			t.Fatalf("GET %s status = %d, want 404/400", path, resp.Status)
		}
	}
}

func TestMarkdownPreviewRendersSanitized(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Site Admin")

	resp := admin.doJSON(http.MethodPost, "/api/v1/admin/markdown-preview", map[string]string{
		"markdown": "# Hello\n\nSome **bold** text with a [link](https://example.com).\n\n<script>alert(1)</script>",
	}, true)
	requireStatus(t, resp, http.StatusOK)

	var envelope struct {
		HTML string `json:"html"`
	}
	resp.decode(t, &envelope)
	if !strings.Contains(envelope.HTML, "<strong>bold</strong>") {
		t.Fatalf("preview missing bold rendering: %q", envelope.HTML)
	}
	if strings.Contains(envelope.HTML, "<script>") {
		t.Fatalf("preview leaked script tag: %q", envelope.HTML)
	}
	if !strings.Contains(envelope.HTML, "https://example.com") {
		t.Fatalf("preview missing link: %q", envelope.HTML)
	}
}

func TestMarkdownPreviewRequiresAdmin(t *testing.T) {
	h := newHarness(t)
	member := h.client()
	member.mustRegister("member-preview@example.com", "Member Person")

	resp := member.doJSON(http.MethodPost, "/api/v1/admin/markdown-preview", map[string]string{
		"markdown": "hi",
	}, true)
	requireStatusOneOf(t, resp, http.StatusForbidden, http.StatusUnauthorized)
}

func TestRosterIncludesMemberDetails(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.mustRegisterAdmin(bootstrapAdminEmail, "Site Admin")
	event := admin.mustCreateEvent(map[string]any{
		"title":          "Roster Dinner",
		"event_date":     "2027-03-15",
		"description_md": "Roster test",
		"capacity":       20,
		"published":      true,
	})

	member := h.client()
	member.mustRegister("roster-member@example.com", "Rita Roster")
	signup := member.doJSON(http.MethodPost, "/api/v1/events/"+int64String(event.ID)+"/signups", map[string]any{
		"party_size": 2,
		"notes":      "Window seat",
	}, true)
	requireStatus(t, signup, http.StatusCreated)

	roster := admin.doJSON(http.MethodGet, "/api/v1/admin/events/"+int64String(event.ID)+"/signups", nil, false)
	requireStatus(t, roster, http.StatusOK)

	var envelope struct {
		Signups []struct {
			ID          int64  `json:"id"`
			PartySize   int    `json:"party_size"`
			Status      string `json:"status"`
			Notes       string `json:"notes"`
			MemberName  string `json:"member_name"`
			MemberEmail string `json:"member_email"`
		} `json:"signups"`
	}
	roster.decode(t, &envelope)
	if len(envelope.Signups) != 1 {
		t.Fatalf("roster length = %d, want 1", len(envelope.Signups))
	}
	entry := envelope.Signups[0]
	if entry.MemberName != "Rita Roster" {
		t.Fatalf("member_name = %q, want Rita Roster", entry.MemberName)
	}
	if entry.MemberEmail != "roster-member@example.com" {
		t.Fatalf("member_email = %q, want roster-member@example.com", entry.MemberEmail)
	}
	if entry.PartySize != 2 || entry.Notes != "Window seat" {
		t.Fatalf("roster entry missing party size/notes: %+v", entry)
	}
}

func int64String(id int64) string {
	return strconv.FormatInt(id, 10)
}
