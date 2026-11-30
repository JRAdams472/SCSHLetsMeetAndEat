package middleware

import (
	"encoding/json"
	"net"
	"net/http"
	"sort"
	"sync"
	"time"
)

// RateLimiter is a simple in-memory per-IP token-bucket rate limiter.
// It is suitable for throttling future auth and mutation endpoints in a
// single-instance deployment. It is intentionally simple; a multi-instance
// deployment would need a shared backing store instead.
//
// The visitor map is bounded: entries idle longer than idleTTL are swept,
// and when the map still exceeds maxEntries the stalest entries are evicted.
// Without this, an attacker rotating through distinct source IPs could grow
// the map without bound and exhaust memory (security megaplan phase 3).
type RateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*bucket
	// rate is how many tokens are refilled per second.
	rate float64
	// burst is the maximum number of tokens a visitor can hold.
	burst float64
	// maxEntries caps the visitor map size.
	maxEntries int
	// idleTTL is how long an untouched bucket survives a sweep.
	idleTTL time.Duration
	// now is overridable in tests.
	now func() time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// DefaultMaxVisitors bounds the per-IP bucket map. At a few dozen bytes per
// entry this keeps worst-case limiter memory in the low megabytes.
const DefaultMaxVisitors = 10000

// DefaultVisitorIdleTTL is how long an untouched bucket survives a sweep.
const DefaultVisitorIdleTTL = 10 * time.Minute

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
		visitors:   make(map[string]*bucket),
		rate:       rate,
		burst:      burst,
		maxEntries: DefaultMaxVisitors,
		idleTTL:    DefaultVisitorIdleTTL,
		now:        time.Now,
	}
}

// allow reports whether a request from the given IP is allowed, consuming
// one token if so.
func (rl *RateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	if len(rl.visitors) >= rl.maxEntries {
		if _, exists := rl.visitors[ip]; !exists {
			rl.sweepLocked(now)
		}
	}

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

// sweepLocked removes buckets idle longer than the TTL. If the map is still
// at capacity afterwards, the stalest entries are evicted until there is
// room — an attacker spraying fresh IPs displaces other stale entries, never
// grows memory without bound. Callers must hold the mutex.
func (rl *RateLimiter) sweepLocked(now time.Time) {
	for ip, b := range rl.visitors {
		if now.Sub(b.last) > rl.idleTTL {
			delete(rl.visitors, ip)
		}
	}
	if len(rl.visitors) < rl.maxEntries {
		return
	}
	type aged struct {
		ip   string
		last time.Time
	}
	entries := make([]aged, 0, len(rl.visitors))
	for ip, b := range rl.visitors {
		entries = append(entries, aged{ip, b.last})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].last.Before(entries[j].last) })
	for _, entry := range entries {
		if len(rl.visitors) < rl.maxEntries {
			break
		}
		delete(rl.visitors, entry.ip)
	}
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

// clientIP extracts the client IP from the request. ResolveClientIP rewrites
// RemoteAddr to the real client address for trusted proxy chains before this
// runs, so the direct peer is the correct fallback identity.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
