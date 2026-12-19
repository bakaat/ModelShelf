package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

var (
	usernameRe = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)
	pinRe      = regexp.MustCompile(`^[0-9]{4}$`)
)

// ValidUsername reports whether s is 1-32 ASCII letters or digits.
func ValidUsername(s string) bool { return usernameRe.MatchString(s) }

// ValidPIN reports whether s is exactly four digits.
func ValidPIN(s string) bool { return pinRe.MatchString(s) }

// CleanName trims s; ok is false when the result exceeds 64 characters.
func CleanName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, utf8.RuneCountInString(s) <= 64
}

// HashPIN returns the bcrypt hash of pin.
func HashPIN(pin string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
	return string(h), err
}

// CheckPIN reports whether pin matches hash.
func CheckPIN(hash, pin string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pin)) == nil
}

// NewToken returns a random session token (base64url, no padding) and the
// hash that is stored in the database.
func NewToken() (raw string, hash []byte, err error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(b[:])
	return raw, HashToken(raw), nil
}

// HashToken returns sha256 of a raw session token.
func HashToken(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}
