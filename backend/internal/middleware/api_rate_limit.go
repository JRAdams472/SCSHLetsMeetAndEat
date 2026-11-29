package middleware

import (
	"net/http"
	"strings"
)

// APIRateLimits applies stricter token buckets to abuse-sensitive API routes.
// Authentication endpoints receive the tightest limit because they are the
// password-guessing surface; other API mutations receive a moderate limit.
func APIRateLimits(authLimiter, mutationLimiter *RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limiter := mutationLimiter
			if strings.HasPrefix(r.URL.Path, "/api/v1/auth/") {
				limiter = authLimiter
			} else if !isMutation(r.Method) || !strings.HasPrefix(r.URL.Path, "/api/v1/") {
				next.ServeHTTP(w, r)
				return
			}

			if limiter != nil && !limiter.allow(clientIP(r)) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":{"code":"rate_limited","message":"too many requests; please wait and try again"}}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isMutation(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}
