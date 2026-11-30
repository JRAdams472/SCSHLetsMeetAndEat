package server

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
)

func openCoverageTestDB(t *testing.T) *sql.DB {
	t.Helper()

	database, err := db.Open(filepath.Join(t.TempDir(), "server-routing-test.db"))
	if err != nil {
		t.Fatalf("opening test database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrating test database: %v", err)
	}
	return database
}

func TestNewHandlerWithDBRegistersDomainAPIRoutes(t *testing.T) {
	handler := NewHandlerWithDB(testConfig(), openCoverageTestDB(t))

	tests := []struct {
		name   string
		method string
		path   string
		want   int
	}{
		{name: "public events", method: http.MethodGet, path: "/api/v1/events", want: http.StatusOK},
		{name: "current user requires auth", method: http.MethodGet, path: "/api/v1/auth/me", want: http.StatusUnauthorized},
		{name: "registration validation", method: http.MethodPost, path: "/api/v1/auth/register", want: http.StatusBadRequest},
		{name: "admin users require auth", method: http.MethodGet, path: "/api/v1/admin/users", want: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, tt.path, nil)
			if tt.method == http.MethodPost {
				// The request-hardening middleware rightly rejects POSTs
				// without a JSON content type before routing; this test
				// verifies routing itself, so send well-formed headers.
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-CSRF-Token", "route-test-token")
				req.AddCookie(&http.Cookie{Name: "meetandeat_precsrf", Value: "route-test-token"})
			}
			handler.ServeHTTP(recorder, req)

			if recorder.Code != tt.want {
				t.Fatalf("%s %s status = %d, want %d (404 would mean the domain route was not registered)", tt.method, tt.path, recorder.Code, tt.want)
			}
		})
	}
}

func TestNewHandlerWithDBEventsRouteUsesMigratedSchema(t *testing.T) {
	handler := NewHandlerWithDB(testConfig(), openCoverageTestDB(t))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/events", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/events status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var body struct {
		Events []json.RawMessage `json:"events"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding events response: %v", err)
	}
	if body.Events == nil {
		t.Fatal("events response should contain a JSON array even when the migrated database has no events")
	}
}

func TestNewHandlerWithDBKeepsHealthRoutesIntact(t *testing.T) {
	handler := NewHandlerWithDB(testConfig(), openCoverageTestDB(t))

	for _, path := range []string{"/healthz", "/api/v1/health"} {
		t.Run(path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))

			if recorder.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", path, recorder.Code, http.StatusOK)
			}
			var body map[string]any
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("decoding health response: %v", err)
			}
			if body["status"] != "ok" {
				t.Errorf("health status = %v, want ok", body["status"])
			}
		})
	}
}
