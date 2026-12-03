package domain

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"
)

func TestNewToken(t *testing.T) {
	a, hashA, err := NewToken(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b, hashB, err := NewToken(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || hashA == hashB {
		t.Error("two tokens are equal")
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(a) {
		t.Errorf("token %q is not 32 URL-safe bytes", a)
	}
	if hashA != sha256.Sum256([]byte(a)) {
		t.Error("hash is not the SHA-256 of the token")
	}
	if got, ok := HashToken(a); !ok || got != hashA {
		t.Error("HashToken does not find the token again")
	}
	for _, bad := range []string{"", a[:42], a + "x", strings.Repeat("x", 10_000)} {
		if _, ok := HashToken(bad); ok {
			t.Errorf("accepted a token of length %d", len(bad))
		}
	}
	// A short read must fail, never yield a token with predictable bytes.
	if _, _, err := NewToken(bytes.NewReader(make([]byte, 31))); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("short random source: err = %v", err)
	}
}

func TestNewOTPCode(t *testing.T) {
	format := regexp.MustCompile(`^[0-9]{6}$`)
	leadingZero := false
	for range 500 {
		code, err := NewOTPCode(rand.Reader)
		if err != nil || !format.MatchString(code) {
			t.Fatalf("code %q, err %v", code, err)
		}
		leadingZero = leadingZero || code[0] == '0'
	}
	if !leadingZero {
		t.Error("500 codes without a leading zero: the range is not 000000-999999")
	}
	// The range is exactly 000000-999999: 999999 is accepted, while 1000000
	// must be rejected and drawn again (here the next draw is 0).
	for want, random := range map[string][]byte{
		"999999": {0x0F, 0x42, 0x3F},
		"000000": {0x0F, 0x42, 0x40, 0, 0, 0},
	} {
		if code, err := NewOTPCode(bytes.NewReader(random)); err != nil || code != want {
			t.Errorf("code = %q, %v; want %s", code, err, want)
		}
	}
	if _, err := NewOTPCode(bytes.NewReader(nil)); err == nil {
		t.Error("no error without randomness")
	}
}

func TestIsOTPCode(t *testing.T) {
	for code, want := range map[string]bool{
		"000000": true, "999999": true, "123456": true,
		"": false, "12345": false, "1234567": false, "12345a": false, "12345/": false, "12345:": false, " 12345": false, "１２": false,
	} {
		if got := IsOTPCode(code); got != want {
			t.Errorf("IsOTPCode(%q) = %v", code, got)
		}
	}
}
