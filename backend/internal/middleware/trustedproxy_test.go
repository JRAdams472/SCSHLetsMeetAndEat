package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProxySetMatchesExactAndCIDR(t *testing.T) {
	set := TrustedProxies([]string{"10.0.0.5", "172.16.0.0/12", "bogus-entry", ""})
	if !set.Trusted("10.0.0.5") {
		t.Error("exact IP should be trusted")
	}
	if !set.Trusted("172.18.0.3") {
		t.Error("CIDR member should be trusted")
	}
	if set.Trusted("172.32.0.1") {
		t.Error("outside CIDR should not be trusted")
	}
	if set.Trusted("192.0.2.1") {
		t.Error("unlisted IP should not be trusted")
	}
}

func TestClientIPUsesXFFFromTrustedProxy(t *testing.T) {
	set := TrustedProxies([]string{"172.16.0.0/12"})
	got := ClientIP("172.18.0.2:8080", "203.0.113.9, 172.18.0.2", set)
	if got != "203.0.113.9" {
		t.Fatalf("expected leftmost XFF entry, got %q", got)
	}
}

func TestClientIPIgnoresXFFFromUntrustedPeer(t *testing.T) {
	set := TrustedProxies([]string{"10.0.0.5"})
	got := ClientIP("192.0.2.50:1234", "203.0.113.9", set)
	if got != "192.0.2.50" {
		t.Fatalf("untrusted peer must not spoof identity, got %q", got)
	}
}

func TestClientIPFallsBackWithoutXFF(t *testing.T) {
	set := TrustedProxies([]string{"172.16.0.0/12"})
	got := ClientIP("172.18.0.2:8080", "", set)
	if got != "172.18.0.2" {
		t.Fatalf("expected peer IP without XFF, got %q", got)
	}
}

func TestClientIPRejectsMalformedXFF(t *testing.T) {
	set := TrustedProxies([]string{"172.16.0.0/12"})
	got := ClientIP("172.18.0.2:8080", "not-an-ip", set)
	if got != "172.18.0.2" {
		t.Fatalf("malformed XFF should fall back to peer, got %q", got)
	}
}

func TestResolveClientIPRewritesRemoteAddr(t *testing.T) {
	set := TrustedProxies([]string{"172.16.0.0/12"})
	var seen string
	handler := ResolveClientIP(set)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = clientIP(r)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "172.18.0.2:8080"
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if seen != "203.0.113.9" {
		t.Fatalf("rate limiter would key on %q instead of real client", seen)
	}
}

func TestResolveClientIPLeavesDirectTrafficUntouched(t *testing.T) {
	set := TrustedProxies([]string{"172.16.0.0/12"})
	var seen string
	handler := ResolveClientIP(set)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = clientIP(r)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "198.51.100.7:4321"
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if seen != "198.51.100.7" {
		t.Fatalf("direct client IP changed unexpectedly to %q", seen)
	}
}
