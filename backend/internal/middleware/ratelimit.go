package middleware

import (
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"time"
)

// RateLimiter is a simple in-memory per-IP token-bucket rate limiter.
// It is suitable for throttling future auth and mutation endpoints in a
// single-instance deployment. It is intentionally simple; a multi-instance
// deployment would need a shared backing store instead.
type RateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*bucket
	// rate is how many tokens are refilled per second.
	rate float64
	// burst is the maximum number of tokens a visitor can hold.
	burst float64
	// now is overridable in tests.
	now func() time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// NewRateLimiter creates a RateLimiter allowing burst requests in a burst,
// refilling at rate tokens per second per client IP.
func NewRateLimiter(rate, burst float64) *RateLimiter {
	if rate <= 0 {
		rate = 1
	}
	if burst <= 0 {
		burst = 1
	}
	return &RateLimiter{
		visitors: make(map[string]*bucket),
		rate:     rate,
		burst:    burst,
		now:      time.Now,
	}
}

// allow reports whether a request from the given IP is allowed, consuming
// one token if so.
func (rl *RateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	b, ok := rl.visitors[ip]
	if !ok {
		b = &bucket{tokens: rl.burst, last: now}
		rl.visitors[ip] = b
	}

	// Refill tokens for elapsed time, capped at burst.
	elapsed := now.Sub(b.last).Seconds()
	b.tokens += elapsed * rl.rate
	if b.tokens > rl.burst {
		b.tokens = rl.burst
	}
	b.last = now

	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}

// Middleware returns an http.Handler wrapper that rejects requests over the
// limit with 429 Too Many Requests.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if !rl.allow(ip) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error": "rate limit exceeded",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP extracts the client IP from the request. Phase 1 trusts
// RemoteAddr only; X-Forwarded-For handling belongs behind a known-proxy
// configuration and is deliberately not trusted yet.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
