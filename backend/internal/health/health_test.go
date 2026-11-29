package health

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHealthEndpoint(t *testing.T) {
	h := NewHandler("test")
	h.started = time.Now().Add(-5 * time.Second)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	res := rec.Result()
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var body response
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.Status != "ok" {
		t.Errorf("status = %q, want %q", body.Status, "ok")
	}
	if body.Environment != "test" {
		t.Errorf("environment = %q, want %q", body.Environment, "test")
	}
	if body.Version == "" {
		t.Error("version should not be empty")
	}
	if body.Time == "" {
		t.Error("time should not be empty")
	}
	if _, err := time.Parse(time.RFC3339, body.Time); err != nil {
		t.Errorf("time %q is not RFC3339: %v", body.Time, err)
	}
	if body.UptimeSec < 4 {
		t.Errorf("uptime_seconds = %v, want >= ~5", body.UptimeSec)
	}
}

func TestHealthEndpointFreshStart(t *testing.T) {
	h := NewHandler("development")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body response
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.UptimeSec < 0 || body.UptimeSec > 5 {
		t.Errorf("uptime_seconds = %v, want small non-negative value", body.UptimeSec)
	}
}
