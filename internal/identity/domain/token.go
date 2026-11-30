package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"math/big"
)

const tokenBytes = 32

// TokenHash is the SHA-256 of a token, the only form that is stored. A fast
// hash is enough because tokens are 256 random bits and cannot be guessed.
type TokenHash [sha256.Size]byte

// NewToken returns a random URL-safe token (session token or invitation code)
// and its hash. Pass crypto/rand.Reader in production.
func NewToken(random io.Reader) (string, TokenHash, error) {
	b := make([]byte, tokenBytes)
	if _, err := io.ReadFull(random, b); err != nil {
		return "", TokenHash{}, fmt.Errorf("generate token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	return token, sha256.Sum256([]byte(token)), nil
}

// HashToken hashes a token received from a client. ok is false when it cannot
// be one of ours, so it need not be looked up.
func HashToken(token string) (hash TokenHash, ok bool) {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return TokenHash{}, false
	}
	return sha256.Sum256([]byte(token)), true
}

// IsOTPCode reports whether code has the form NewOTPCode produces.
func IsOTPCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, c := range []byte(code) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// NewOTPCode returns a uniformly random 6-digit code. It must be stored with
// a slow hash: a million possibilities are quickly tried against a fast one.
func NewOTPCode(random io.Reader) (string, error) {
	n, err := rand.Int(random, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generate otp: %w", err)
	}
	return fmt.Sprintf("%06d", n), nil
}
