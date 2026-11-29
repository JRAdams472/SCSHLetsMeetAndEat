package auth

import (
	"encoding/base64"
	"regexp"
	"testing"
)

func TestNewTokenLengthAndEncoding(t *testing.T) {
	for _, n := range []int{1, 16, 32, 64} {
		tok, err := NewToken(n)
		if err != nil {
			t.Fatalf("NewToken(%d) error: %v", n, err)
		}
		// Must decode as base64url without padding.
		raw, err := base64.RawURLEncoding.DecodeString(tok)
		if err != nil {
			t.Fatalf("token not valid base64url-no-padding: %v", err)
		}
		if len(raw) != n {
			t.Fatalf("expected %d random bytes, got %d", n, len(raw))
		}
		// No padding characters.
		if regexp.MustCompile(`=`).MatchString(tok) {
			t.Fatalf("token should have no padding: %q", tok)
		}
	}
}

func TestNewTokenURLSafe(t *testing.T) {
	// Generate many tokens; none may contain non-URL-safe characters.
	safe := regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	for i := 0; i < 200; i++ {
		tok, err := NewToken(32)
		if err != nil {
			t.Fatalf("error: %v", err)
		}
		if !safe.MatchString(tok) {
			t.Fatalf("token contains non-URL-safe characters: %q", tok)
		}
	}
}

func TestNewTokenUniqueness(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		tok, err := NewToken(32)
		if err != nil {
			t.Fatalf("error: %v", err)
		}
		if seen[tok] {
			t.Fatal("duplicate token generated")
		}
		seen[tok] = true
	}
}

func TestNewTokenInvalidLength(t *testing.T) {
	for _, n := range []int{0, -1, -32} {
		if _, err := NewToken(n); err != ErrInvalidTokenLength {
			t.Fatalf("NewToken(%d): expected ErrInvalidTokenLength, got %v", n, err)
		}
	}
}

func TestTokenHash(t *testing.T) {
	// Known SHA-256 of "abc".
	got := TokenHash("abc")
	want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got != want {
		t.Fatalf("TokenHash(abc) = %q, want %q", got, want)
	}
	if len(TokenHash("")) != 64 {
		t.Fatal("SHA-256 hex digest must be 64 chars")
	}
	hexRe := regexp.MustCompile(`^[0-9a-f]{64}$`)
	if !hexRe.MatchString(TokenHash("some-token")) {
		t.Fatal("hash must be lowercase hex")
	}
	// Deterministic.
	if TokenHash("x") != TokenHash("x") {
		t.Fatal("hash must be deterministic")
	}
	// Different inputs differ.
	if TokenHash("a") == TokenHash("b") {
		t.Fatal("distinct tokens must hash distinctly")
	}
}

func TestNewCSRFToken(t *testing.T) {
	tok, err := NewCSRFToken()
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil {
		t.Fatalf("not valid base64url: %v", err)
	}
	if len(raw) != 32 {
		t.Fatalf("expected 32 random bytes, got %d", len(raw))
	}
	tok2, _ := NewCSRFToken()
	if tok == tok2 {
		t.Fatal("consecutive CSRF tokens must differ")
	}
}
