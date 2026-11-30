// Package auth provides password hashing and token helpers.
package auth

import (
	"embed"
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	// MinPasswordLength is the minimum acceptable password length in
	// characters. The frontend promises the same number — the two must
	// never drift apart (finding F8).
	MinPasswordLength = 12
	// MaxPasswordBytes is the maximum acceptable password length in bytes
	// (bcrypt silently truncates inputs longer than 72 bytes).
	MaxPasswordBytes = 72
)

var (
	ErrPasswordTooShort = errors.New("password must be at least 12 characters")
	ErrPasswordTooLong  = errors.New("password must be at most 72 bytes")
	// ErrPasswordBreached is returned when a password appears in the offline
	// breached-password list. The message is plain language for seniors.
	ErrPasswordBreached = errors.New("that password is too easy to guess because it has appeared in public password leaks — please choose a longer phrase that is unique to this site")
)

// breached.txt is the offline common/breached password corpus: the 10,000
// most common passwords from the SecLists project (free to use, mirrored
// into this repository so no password material ever leaves the server and
// no third-party service is involved). Matching is case-insensitive.
//
//go:embed breached.txt
var breachedFS embed.FS

var breachedPasswords = loadBreached()

func loadBreached() map[string]struct{} {
	body, err := breachedFS.ReadFile("breached.txt")
	if err != nil {
		// The file is embedded at compile time; a missing file is a build
		// failure, not a runtime condition.
		panic("breached password list missing: " + err.Error())
	}
	set := make(map[string]struct{}, 10000)
	for _, line := range strings.Split(string(body), "\n") {
		word := strings.ToLower(strings.TrimSpace(line))
		if word != "" {
			set[word] = struct{}{}
		}
	}
	return set
}

// IsBreachedPassword reports whether password appears in the offline
// breached/common password list. Comparison is case-insensitive: a leaked
// password typed in a different case is just as weak.
func IsBreachedPassword(password string) bool {
	_, found := breachedPasswords[strings.ToLower(password)]
	return found
}

// HashPassword hashes a plaintext password with bcrypt after enforcing
// length constraints.
func HashPassword(password string) (string, error) {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return "", ErrPasswordTooShort
	}
	if len(password) > MaxPasswordBytes {
		return "", ErrPasswordTooLong
	}
	if IsBreachedPassword(password) {
		return "", ErrPasswordBreached
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// VerifyPassword reports whether password matches the bcrypt hash.
func VerifyPassword(hash, password string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}
