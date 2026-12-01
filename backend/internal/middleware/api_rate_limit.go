package middleware

import (
	"net/http"
	"strings"
)

// APIRateLimits applies stricter token buckets to abuse-sensitive API routes.
// Only credential-bearing endpoints receive the tightest limit — they are
// the password-guessing and token-minting surface. Routine authenticated
// reads such as /auth/me or /auth/passkeys must NOT share that bucket: every
// page render fetches them, so genuine members would hit password-guessing
// rate limits just by browsing the site.
func APIRateLimits(authLimiter, mutationLimiter *RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limiter := mutationLimiter
			if isCredentialBearing(r.Method, r.URL.Path) {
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

// credentialBearingPaths are the exact endpoints that mint sessions, create
// accounts, redeem or issue tokens, or run passkey ceremonies. Everything
// else under /api/v1/auth/ — sign-out, session inventory, passkey listing —
// is ordinary authenticated traffic and uses the moderate mutation bucket.
var credentialBearingPaths = map[string]bool{
	"/api/v1/auth/register":                 true,
	"/api/v1/auth/login":                    true,
	"/api/v1/auth/verify-email":             true,
	"/api/v1/auth/resend-verification":      true,
	"/api/v1/auth/forgot-password":          true,
	"/api/v1/auth/reset-password":           true,
	"/api/v1/auth/passkeys/register/begin":  true,
	"/api/v1/auth/passkeys/register/finish": true,
	"/api/v1/auth/passkeys/assert/begin":    true,
	"/api/v1/auth/passkeys/assert/finish":   true,
}

func isCredentialBearing(method, path string) bool {
	return method == http.MethodPost && credentialBearingPaths[path]
}
