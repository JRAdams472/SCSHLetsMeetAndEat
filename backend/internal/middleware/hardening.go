package middleware

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

// StateChangingHardening implements finding F5 for every request that changes
// data under /api/:
//
//  1. Content-Type must be application/json on POST/PUT/PATCH, except the
//     multipart upload endpoint. Cross-site forms cannot produce a JSON
//     content type without triggering a CORS preflight, which the browser
//     blocks — this alone defeats classic form-based CSRF.
//  2. Origin, when present, must be same-origin with the request host.
//     Sec-Fetch-Site: cross-site is always rejected. Non-browser clients that
//     send neither header are unaffected.
//
// Pre-session CSRF for the unauthenticated authentication forms is enforced
// separately in the API layer with a double-submit token pair.
func StateChangingHardening(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || !stateChangingMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}

		if fetchSite := r.Header.Get("Sec-Fetch-Site"); fetchSite != "" &&
			fetchSite != "same-origin" && fetchSite != "same-site" && fetchSite != "none" {
			writeHardeningError(w, http.StatusForbidden, "cross-site requests are not allowed")
			return
		}

		if origin := r.Header.Get("Origin"); origin != "" && !sameOrigin(origin, r) {
			writeHardeningError(w, http.StatusForbidden, "cross-origin requests are not allowed")
			return
		}

		if (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch) &&
			!strings.HasPrefix(r.URL.Path, "/api/v1/admin/uploads") {
			contentType := r.Header.Get("Content-Type")
			mediaType, _, _ := strings.Cut(contentType, ";")
			if strings.TrimSpace(mediaType) != "application/json" {
				writeHardeningError(w, http.StatusUnsupportedMediaType, "content type must be application/json")
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func stateChangingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

func sameOrigin(origin string, r *http.Request) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	// Behind the first-party frontend proxy the public host arrives as
	// X-Forwarded-Host; the direct host is the fallback for direct clients.
	host := r.Host
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); forwarded != "" {
		host = forwarded
	}
	return strings.EqualFold(parsed.Host, host)
}

func writeHardeningError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{
			"code":    "request_rejected",
			"message": message,
		},
	})
}
