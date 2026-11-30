package api

import (
	"sync"
	"time"
)

// loginThrottle implements per-account throttling for password attempts
// (security megaplan phase 3). Per-IP rate limits alone cannot stop a
// distributed guessing campaign against one resident's account, so repeated
// failures against the same address impose a minimum gap between attempts.
// It is deliberately a slowdown, not a lockout: a lockout would let an
// attacker keep a victim permanently locked out, while a gap bounds total
// guessing speed without denying the real owner access for long.
type loginThrottle struct {
	mu      sync.Mutex
	records map[string]*loginFailRecord
	now     func() time.Time
}

type loginFailRecord struct {
	firstFailure time.Time
	lastFailure  time.Time
	count        int
}

const (
	// loginThrottleWindow is how long failures are remembered.
	loginThrottleWindow = 10 * time.Minute
	// loginThrottleMaxFailures is how many failures inside the window are
	// tolerated before the minimum gap applies.
	loginThrottleMaxFailures = 5
	// loginThrottleGap is the minimum spacing between attempts once the
	// failure count is exceeded.
	loginThrottleGap = 30 * time.Second
	// loginThrottleMaxRecords bounds the tracker memory; expired records are
	// swept and the stalest evicted, mirroring the rate limiter.
	loginThrottleMaxRecords = 10000
)

func newLoginThrottle() *loginThrottle {
	return &loginThrottle{
		records: make(map[string]*loginFailRecord),
		now:     time.Now,
	}
}

// tooSoon reports whether another attempt against email must wait, and how
// long the caller should be told to wait. It does not record anything, so a
// rejected attempt cannot extend the victim's throttle window.
func (lt *loginThrottle) tooSoon(email string) (time.Duration, bool) {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	rec, ok := lt.records[email]
	if !ok {
		return 0, false
	}
	now := lt.now()
	if now.Sub(rec.firstFailure) > loginThrottleWindow {
		return 0, false
	}
	if rec.count < loginThrottleMaxFailures {
		return 0, false
	}
	elapsed := now.Sub(rec.lastFailure)
	if elapsed >= loginThrottleGap {
		return 0, false
	}
	return loginThrottleGap - elapsed, true
}

// recordFailure notes a failed password attempt against email.
func (lt *loginThrottle) recordFailure(email string) {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	now := lt.now()
	if len(lt.records) >= loginThrottleMaxRecords {
		if _, exists := lt.records[email]; !exists {
			lt.sweepLocked(now)
		}
	}
	rec, ok := lt.records[email]
	if !ok {
		lt.records[email] = &loginFailRecord{firstFailure: now, lastFailure: now, count: 1}
		return
	}
	if now.Sub(rec.firstFailure) > loginThrottleWindow {
		rec.firstFailure = now
		rec.count = 0
	}
	rec.count++
	rec.lastFailure = now
}

// recordSuccess clears any throttle state for email after a correct sign-in.
func (lt *loginThrottle) recordSuccess(email string) {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	delete(lt.records, email)
}

func (lt *loginThrottle) sweepLocked(now time.Time) {
	for email, rec := range lt.records {
		if now.Sub(rec.lastFailure) > loginThrottleWindow {
			delete(lt.records, email)
		}
	}
	if len(lt.records) < loginThrottleMaxRecords {
		return
	}
	// Still full: evict the stalest record so a spraying attacker displaces
	// old entries rather than growing memory without bound.
	var stalestEmail string
	var stalestTime time.Time
	first := true
	for email, rec := range lt.records {
		if first || rec.lastFailure.Before(stalestTime) {
			stalestEmail = email
			stalestTime = rec.lastFailure
			first = false
		}
	}
	if stalestEmail != "" {
		delete(lt.records, stalestEmail)
	}
}

// defaultBcryptConcurrency caps simultaneous bcrypt operations. Each bcrypt
// comparison at the default cost is a substantial fraction of a CPU core for
// a tenth of a second, so a small constant still leaves headroom for the
// rest of the site on a single-core VPS.
const defaultBcryptConcurrency = 4

// bcryptAcquire takes one of the bounded bcrypt work slots (finding F7:
// unbounded concurrent bcrypt verification lets attackers exhaust CPU with
// nothing but login attempts). The acquire never blocks: handlers reject
// immediately when saturated, because queueing would just multiply the
// attacker's amplification.
func (a *API) bcryptAcquire() bool {
	select {
	case a.bcryptSem <- struct{}{}:
		return true
	default:
		return false
	}
}

func (a *API) bcryptRelease() {
	<-a.bcryptSem
}
