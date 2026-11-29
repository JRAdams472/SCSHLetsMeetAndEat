// Package server wires together the HTTP routing and middleware chain.
package server

import (
	"net/http"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/config"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/health"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/middleware"
)

// NewHandler builds the root HTTP handler: routes wrapped in the security
// and rate-limiting middleware chain.
func NewHandler(cfg config.Config) http.Handler {
	mux := http.NewServeMux()

	healthHandler := health.NewHandler(cfg.Environment)
	mux.Handle("GET /healthz", healthHandler)
	mux.Handle("GET /api/v1/health", healthHandler)

	// Middleware chain, outermost first: security headers on everything,
	// then a conservative per-IP rate limit. The limiter is generous for
	// phase 1 and exists as the scaffold for stricter auth/mutation limits
	// on specific route groups in later phases.
	return middleware.SecurityHeaders(cfg.EnableHSTS)(
		middleware.NewRateLimiter(20, 40).Middleware(mux),
	)
}
