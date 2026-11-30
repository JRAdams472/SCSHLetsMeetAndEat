package middleware

import (
	"fmt"
	"testing"
	"time"
)

// TestRateLimiterMemoryBounded proves the visitor map cannot grow without
// bound when an attacker rotates through distinct source addresses.
func TestRateLimiterMemoryBounded(t *testing.T) {
	rl := NewRateLimiter(100, 1)
	rl.maxEntries = 100

	for i := 0; i < 500; i++ {
		rl.allow(fmt.Sprintf("10.0.%d.%d", i/256, i%256))
	}
	rl.mu.Lock()
	size := len(rl.visitors)
	rl.mu.Unlock()
	if size > 100 {
		t.Fatalf("visitor map = %d entries, exceeds cap of 100", size)
	}
}

// TestRateLimiterSweepEvictsIdleEntries proves idle buckets are reclaimed so
// memory tracks current traffic rather than all-time traffic.
func TestRateLimiterSweepEvictsIdleEntries(t *testing.T) {
	rl := NewRateLimiter(100, 1)
	rl.maxEntries = 10
	rl.idleTTL = time.Minute

	current := time.Now()
	rl.now = func() time.Time { return current }

	// Fill the map with ten visitors.
	for i := 0; i < 10; i++ {
		rl.allow(fmt.Sprintf("192.0.2.%d", i))
	}
	rl.mu.Lock()
	if got := len(rl.visitors); got != 10 {
		rl.mu.Unlock()
		t.Fatalf("visitors = %d, want 10", got)
	}
	rl.mu.Unlock()

	// All of them go idle past the TTL; a new arrival triggers the sweep and
	// must find room without evicting anyone active.
	current = current.Add(2 * time.Minute)
	rl.allow("192.0.2.250")
	rl.mu.Lock()
	size := len(rl.visitors)
	_, survived := rl.visitors["192.0.2.250"]
	rl.mu.Unlock()
	if !survived {
		t.Fatal("the triggering visitor should have a bucket")
	}
	if size != 1 {
		t.Fatalf("visitors = %d after sweep, want only the fresh arrival", size)
	}
}

// TestRateLimiterActiveEntriesSurviveSweep proves heavy-traffic clients are
// not evicted even when a spray of attacker IPs forces sweeps.
func TestRateLimiterActiveEntriesSurviveSweep(t *testing.T) {
	rl := NewRateLimiter(1000, 100)
	rl.maxEntries = 20
	rl.idleTTL = time.Hour // no time-based eviction: only staleness ordering applies

	current := time.Now()
	rl.now = func() time.Time { return current }

	// A legitimate busy client.
	rl.allow("203.0.113.7")

	// An attacker sprays fresh addresses, triggering repeated sweeps.
	for i := 0; i < 200; i++ {
		current = current.Add(time.Millisecond)
		// The legitimate client keeps making requests throughout the attack.
		rl.allow("203.0.113.7")
		rl.allow(fmt.Sprintf("198.51.100.%d", i%256))
	}

	rl.mu.Lock()
	_, survived := rl.visitors["203.0.113.7"]
	rl.mu.Unlock()
	if !survived {
		t.Fatal("consistently active client must never be evicted by an IP spray")
	}
}

// --- Finding F4: right-to-left untrusted-hop resolution ---

func TestClientIPSkipsTrustedEntriesRightToLeft(t *testing.T) {
	set := TrustedProxies([]string{"172.16.0.0/12"})
	// Chain: visitor → Caddy (172.18.0.3) → frontend (172.18.0.2) → backend.
	// The entries the trusted proxies appended are skipped right-to-left;
	// the first untrusted entry is the real client.
	got := ClientIP("172.18.0.2:8080", "203.0.113.9, 172.18.0.3, 172.18.0.2", set)
	if got != "203.0.113.9" {
		t.Fatalf("expected visitor IP after skipping trusted entries, got %q", got)
	}
}

func TestClientIPNeverReachesVisitorInjectedEntries(t *testing.T) {
	set := TrustedProxies([]string{"172.16.0.0/12"})
	// The visitor injected a spoofed leading entry; Caddy appended the real
	// client IP at the right. The injected entry must never be trusted as
	// the identity because the walk stops at the first untrusted entry from
	// the right — which is the address the edge itself observed.
	got := ClientIP("172.18.0.2:8080", "9.9.9.9, 203.0.113.9", set)
	if got != "203.0.113.9" {
		t.Fatalf("injected leading entry must not win, got %q", got)
	}
}

func TestClientIPMalformedEntryFallsBackToPeer(t *testing.T) {
	set := TrustedProxies([]string{"172.16.0.0/12"})
	got := ClientIP("172.18.0.2:8080", "garbage-entry", set)
	if got != "172.18.0.2" {
		t.Fatalf("malformed chain should fall back to peer, got %q", got)
	}
}

func TestClientIPAllTrustedChainFallsBackToPeer(t *testing.T) {
	set := TrustedProxies([]string{"172.16.0.0/12"})
	// Every entry is a trusted proxy — nothing left to identify the client,
	// so the peer is the honest answer.
	got := ClientIP("172.18.0.2:8080", "172.18.0.3, 172.18.0.4", set)
	if got != "172.18.0.2" {
		t.Fatalf("all-trusted chain should fall back to peer, got %q", got)
	}
}
