package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/middleware"
)

func hardenedProbe() http.Handler {
	return middleware.StateChangingHardening(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func TestHardeningRejectsCrossSiteFetch(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/events/1/signups", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	recorder := httptest.NewRecorder()
	hardenedProbe().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("cross-site status = %d, want 403", recorder.Code)
	}
}

func TestHardeningRejectsForeignOrigin(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	recorder := httptest.NewRecorder()
	hardenedProbe().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("foreign origin status = %d, want 403", recorder.Code)
	}
}

func TestHardeningAcceptsSameOrigin(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader("{}"))
	req.Host = "meetandeat.example"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://meetandeat.example")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	recorder := httptest.NewRecorder()
	hardenedProbe().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("same-origin status = %d, want 200", recorder.Code)
	}
}

func TestHardeningHonorsForwardedHost(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader("{}"))
	req.Host = "backend:8080"
	req.Header.Set("X-Forwarded-Host", "meetandeat.example")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://meetandeat.example")
	recorder := httptest.NewRecorder()
	hardenedProbe().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("forwarded-host same-origin status = %d, want 200", recorder.Code)
	}
}

func TestHardeningRequiresJSONContentType(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader("x=1"))
	req.Header.Set("Content-Type", "text/plain")
	recorder := httptest.NewRecorder()
	hardenedProbe().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain status = %d, want 415", recorder.Code)
	}
}

func TestHardeningAllowsMultipartUploads(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/uploads", strings.NewReader("--boundary"))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	recorder := httptest.NewRecorder()
	hardenedProbe().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("multipart upload status = %d, want 200", recorder.Code)
	}
}

func TestHardeningIgnoresGetAndNonAPI(t *testing.T) {
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/events"},
		{http.MethodPost, "/healthz"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		recorder := httptest.NewRecorder()
		hardenedProbe().ServeHTTP(recorder, req)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s %s status = %d, want 200", tc.method, tc.path, recorder.Code)
		}
	}
}
