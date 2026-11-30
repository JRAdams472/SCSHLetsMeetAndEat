package auth

import (
	"strings"
	"testing"
)

func TestHashPasswordSuccess(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hash == "" {
		t.Fatal("expected non-empty hash")
	}
	if hash == "correct horse battery" {
		t.Fatal("hash must not equal plaintext password")
	}
	if !strings.HasPrefix(hash, "$2") {
		t.Fatalf("expected bcrypt hash prefix, got %q", hash[:min(6, len(hash))])
	}
}

func TestHashPasswordTooShort(t *testing.T) {
	for _, pw := range []string{"", "a", "123456789"} {
		if _, err := HashPassword(pw); err != ErrPasswordTooShort {
			t.Fatalf("password %q: expected ErrPasswordTooShort, got %v", pw, err)
		}
	}
}

func TestHashPasswordTooLong(t *testing.T) {
	pw := strings.Repeat("x", 73)
	if _, err := HashPassword(pw); err != ErrPasswordTooLong {
		t.Fatalf("expected ErrPasswordTooLong, got %v", err)
	}
}

func TestHashPasswordBoundary(t *testing.T) {
	// Exactly 12 chars: valid.
	if _, err := HashPassword(strings.Repeat("x", 12)); err != nil {
		t.Fatalf("12-char password should be valid: %v", err)
	}
	// Exactly 11 chars: invalid.
	if _, err := HashPassword(strings.Repeat("x", 11)); err != ErrPasswordTooShort {
		t.Fatalf("11-char password should be too short, got %v", err)
	}
	// Exactly 72 bytes: valid.
	if _, err := HashPassword(strings.Repeat("x", 72)); err != nil {
		t.Fatalf("72-byte password should be valid: %v", err)
	}
}

func TestVerifyPassword(t *testing.T) {
	password := "correct horse battery"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("hashing failed: %v", err)
	}
	if !VerifyPassword(hash, password) {
		t.Fatal("correct password should verify")
	}
	if VerifyPassword(hash, "wrong password") {
		t.Fatal("wrong password must not verify")
	}
	if VerifyPassword("not-a-hash", password) {
		t.Fatal("invalid hash must not verify")
	}
	if VerifyPassword(hash, "") {
		t.Fatal("empty password must not verify")
	}
}

func TestHashPasswordUniquePerCall(t *testing.T) {
	pw := "correct horse battery"
	h1, _ := HashPassword(pw)
	h2, _ := HashPassword(pw)
	if h1 == h2 {
		t.Fatal("bcrypt salts should make hashes unique")
	}
}

func TestBreachedPasswordsRefused(t *testing.T) {
	// Entries from the offline corpus must be refused regardless of length.
	// "password123456" satisfies the length rule yet is publicly leaked.
	for _, pw := range []string{"unbelievable", "scandinavian", "Unbelievable"} {
		if _, err := HashPassword(pw); err != ErrPasswordBreached {
			t.Errorf("password %q: expected ErrPasswordBreached, got %v", pw, err)
		}
	}
}

func TestBreachedLookupCaseInsensitive(t *testing.T) {
	if !IsBreachedPassword("PASSWORD") {
		t.Error("PASSWORD (uppercase) must match the leaked lowercase entry")
	}
	if IsBreachedPassword("correct horse battery") {
		t.Error("a strong unique phrase must not be flagged")
	}
}
