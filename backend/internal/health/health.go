// Package health implements the service health endpoints.
package health

import (
	"encoding/json"
	"net/http"
	"time"
)

// Version is the build version reported by the health endpoints. It is
// overridable at build time with -ldflags.
var Version = "dev"

// Handler serves health information about the running service.
type Handler struct {
	// Environment is the deployment environment name (e.g. "development").
	Environment string
	// started records when the handler was created, for uptime reporting.
	started time.Time
	// now is overridable in tests.
	now func() time.Time
}

// NewHandler creates a Handler for the given environment.
func NewHandler(environment string) *Handler {
	return &Handler{
		Environment: environment,
		started:     time.Now(),
		now:         time.Now,
	}
}

type response struct {
	Status      string  `json:"status"`
	Version     string  `json:"version"`
	Environment string  `json:"environment"`
	Time        string  `json:"time"`
	UptimeSec   float64 `json:"uptime_seconds"`
}

// ServeHTTP writes a JSON health payload.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	now := h.now()
	resp := response{
		Status:      "ok",
		Version:     Version,
		Environment: h.Environment,
		Time:        now.UTC().Format(time.RFC3339),
		UptimeSec:   now.Sub(h.started).Seconds(),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	// Encode errors are not actionable here: the payload is small,
	// static-shaped and the header is already written.
	_ = json.NewEncoder(w).Encode(resp)
}
