// Package server wires together the HTTP routing and middleware chain.
package server

import (
	"database/sql"
	"net/http"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/api"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/config"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/health"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/middleware"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

// NewHandler builds the phase-one health-only HTTP handler. It is retained for
// lightweight tests and infrastructure checks.
func NewHandler(cfg config.Config) http.Handler {
	return buildHandler(cfg, nil)
}

// NewHandlerWithDB builds the complete application HTTP handler, including the
// versioned domain API.
func NewHandlerWithDB(cfg config.Config, database *sql.DB) http.Handler {
	return buildHandler(cfg, database)
}

// rateOrDefault falls back to the documented default when the config value is
// unset, which keeps hand-built test configs usable.
func rateOrDefault(v, fallback float64) float64 {
	if v <= 0 {
		return fallback
	}
	return v
}

func buildHandler(cfg config.Config, database *sql.DB) http.Handler {
	mux := http.NewServeMux()

	healthHandler := health.NewHandler(cfg.Environment)
	mux.Handle("GET /healthz", healthHandler)
	mux.Handle("GET /api/v1/health", healthHandler)

	if database != nil {
		api.New(store.New(database), cfg.IsProduction(), cfg.UploadsDir).WithEmailEnabled(cfg.EmailEnabled).WithPublicURL(cfg.PublicURL).RegisterRoutes(mux)
	}

	resolveClientIP := middleware.ResolveClientIP(middleware.TrustedProxies(cfg.TrustedProxies))
	return middleware.SecurityHeaders(cfg.EnableHSTS)(
		middleware.StateChangingHardening(
			resolveClientIP(
				middleware.NewRateLimiter(rateOrDefault(cfg.RateLimitGlobalRPS, 20), rateOrDefault(cfg.RateLimitGlobalBurst, 40)).Middleware(
					middleware.APIRateLimits(
						middleware.NewRateLimiter(rateOrDefault(cfg.RateLimitAuthRPS, 0.1), rateOrDefault(cfg.RateLimitAuthBurst, 5)),
						middleware.NewRateLimiter(rateOrDefault(cfg.RateLimitMutationRPS, 1), rateOrDefault(cfg.RateLimitMutationBurst, 10)),
					)(mux),
				),
			),
		),
	)
}
