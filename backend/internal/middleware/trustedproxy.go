package middleware

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// TrustedProxies parses a list of exact IPs and CIDR ranges into a matcher.
// Invalid entries are skipped, so a typo cannot accidentally trust the world.
func TrustedProxies(entries []string) *ProxySet {
	set := &ProxySet{}
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if prefix, err := netip.ParsePrefix(entry); err == nil {
				set.prefixes = append(set.prefixes, prefix)
			}
			continue
		}
		if addr, err := netip.ParseAddr(entry); err == nil {
			set.addrs = append(set.addrs, addr)
		}
	}
	return set
}

// ProxySet matches peer IPs against trusted proxy addresses and ranges.
type ProxySet struct {
	addrs    []netip.Addr
	prefixes []netip.Prefix
}

// Trusted reports whether ip is a configured trusted proxy.
func (p *ProxySet) Trusted(ip string) bool {
	if p == nil {
		return false
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, a := range p.addrs {
		if a == addr {
			return true
		}
	}
	for _, prefix := range p.prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// ClientIP resolves the rate-limit identity for a request by walking the
// X-Forwarded-For chain right-to-left from the direct peer: entries that are
// themselves trusted proxies are skipped, and the first untrusted entry is
// the real client. Visitor-controlled entries can only ever appear to the
// left of the addresses trusted proxies appended, so they are never reached
// (finding F4). When the peer is not a trusted proxy, XFF is ignored
// entirely and the peer address is the identity.
func ClientIP(remoteAddr, xff string, proxies *ProxySet) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	if !proxies.Trusted(host) || xff == "" {
		return host
	}
	entries := strings.Split(xff, ",")
	for i := len(entries) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(entries[i])
		if candidate == "" {
			continue
		}
		if _, err := netip.ParseAddr(candidate); err != nil {
			// A malformed entry means the chain is corrupt; distrust it
			// entirely rather than keying rate limits on garbage.
			return host
		}
		if !proxies.Trusted(candidate) {
			return candidate
		}
	}
	return host
}

// ResolveClientIP rewrites r.RemoteAddr to the real client IP when the direct
// peer is a trusted proxy and the request carries an X-Forwarded-For header.
// Place it outside the rate limiters so every downstream consumer — rate
// limiting now, request logging later — sees the true client identity.
// XFF is trusted only from configured proxies, so direct clients cannot
// spoof their rate-limit identity.
func ResolveClientIP(proxies *ProxySet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				resolved := ClientIP(r.RemoteAddr, xff, proxies)
				if resolved != "" && resolved != r.RemoteAddr {
					r = r.Clone(r.Context())
					r.RemoteAddr = resolved
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
