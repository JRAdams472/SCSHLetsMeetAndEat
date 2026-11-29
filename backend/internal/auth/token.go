package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
)

var ErrInvalidTokenLength = errors.New("token byte length must be positive")

// NewToken generates a cryptographically secure random token using
// byteLength random bytes, encoded as base64url without padding.
func NewToken(byteLength int) (string, error) {
	if byteLength <= 0 {
		return "", ErrInvalidTokenLength
	}
	buf := make([]byte, byteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// TokenHash returns the lowercase hex SHA-256 digest of a token.
// Only the hash is stored server-side so raw tokens never persist.
func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// NewCSRFToken generates a 32-byte cryptographically secure CSRF token.
func NewCSRFToken() (string, error) {
	return NewToken(32)
}
