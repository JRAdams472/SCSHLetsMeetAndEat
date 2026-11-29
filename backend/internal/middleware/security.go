// Package middleware provides HTTP middleware for the server baseline:
// security headers and per-IP rate limiting.
package middleware

import "net/http"

// contentSecurityPolicy is a conservative baseline for an API-first service.
// It exists primarily to protect any HTML the service may ever render or
// proxy; the JSON API itself is not meaningfully restricted by CSP, but
// defense-in-depth says send it anyway. 'unsafe-inline' for styles is a
// pragmatic allowance for simple server-rendered pages in later phases.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; " +
	"font-src 'self'; " +
	"connect-src 'self'; " +
	"object-src 'none'; " +
	"base-uri 'self'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'"

// SecurityHeaders returns middleware that sets a baseline of security
// response headers on every response. HSTS is only emitted when enableHSTS
// is true — it must never be sent over plain HTTP in local development,
// because browsers would then refuse subsequent plain-HTTP connections to
// the host.
func SecurityHeaders(enableHSTS bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
			h.Set("Content-Security-Policy", contentSecurityPolicy)
			if enableHSTS {
				h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}
