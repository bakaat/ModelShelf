package auth

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestValidUsername(t *testing.T) {
	for _, s := range []string{"a", "Bob42", strings.Repeat("x", 32)} {
		if !ValidUsername(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range []string{"", strings.Repeat("x", 33), "bo b", "bób", "bob_1"} {
		if ValidUsername(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func TestValidPIN(t *testing.T) {
	for _, s := range []string{"0000", "1234"} {
		if !ValidPIN(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range []string{"123", "12345", "12a4", " 123"} {
		if ValidPIN(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func TestCleanName(t *testing.T) {
	if got, ok := CleanName("  Ann "); got != "Ann" || !ok {
		t.Errorf("got %q %v", got, ok)
	}
	if _, ok := CleanName(strings.Repeat("ł", 64)); !ok {
		t.Error("64 runes should pass")
	}
	if _, ok := CleanName(strings.Repeat("ł", 65)); ok {
		t.Error("65 runes should fail")
	}
}

func TestPINHashing(t *testing.T) {
	h, err := HashPIN("1234")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPIN(h, "1234") || CheckPIN(h, "4321") {
		t.Error("CheckPIN wrong")
	}
}

func TestNewToken(t *testing.T) {
	raw, hash, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(b) != 32 {
		t.Fatalf("raw not 32 bytes base64url: %v %d", err, len(b))
	}
	if !bytes.Equal(HashToken(raw), hash) {
		t.Error("hash mismatch")
	}
}
