package domain

import (
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

const (
	otpTTL         = 5 * time.Minute
	maxOTPAttempts = 5
	maxOTPRequests = 3
	// OTPRequestWindow is the period in which at most three codes may be
	// requested for a phone number.
	OTPRequestWindow = time.Hour
)

// OTPState is the stored form of an OTP.
type OTPState struct {
	ID        uuid.UUID
	Phone     kernel.Phone
	CodeHash  string
	CreatedAt time.Time
	ExpiresAt time.Time
	Attempts  int
	UsedAt    *time.Time
}

// OTP is a one-time code for resetting a password. Only the newest code of a
// phone number counts; requesting another replaces it.
type OTP struct{ s OTPState }

// NewOTP creates a code valid for five minutes.
func NewOTP(id uuid.UUID, phone kernel.Phone, codeHash string, now time.Time) OTP {
	return OTP{OTPState{ID: id, Phone: phone, CodeHash: codeHash, CreatedAt: now, ExpiresAt: now.Add(otpTTL)}}
}

// RestoreOTP rebuilds a stored code.
func RestoreOTP(s OTPState) OTP { return OTP{s} }

// State returns the stored form.
func (o *OTP) State() OTPState { return o.s }

// CheckOTPRequest limits requests; recent is how many codes were created for
// the number within OTPRequestWindow.
func CheckOTPRequest(recent int) error {
	if recent >= maxOTPRequests {
		return ErrTooManyOTPRequests
	}
	return nil
}

// Usable reports whether the code could still be accepted.
func (o *OTP) Usable(now time.Time) bool {
	return o.s.UsedAt == nil && o.s.Attempts < maxOTPAttempts && now.Before(o.s.ExpiresAt)
}

// Attempt records one try; matches says whether the code given was right. On
// success the code is used up. Every failure gives the same error, so it does
// not tell a wrong code from an expired one. The new state must be saved even
// when an error is returned, or wrong tries would not count.
func (o *OTP) Attempt(matches bool, now time.Time) error {
	if !o.Usable(now) {
		return ErrOTPInvalid
	}
	if !matches {
		o.s.Attempts++
		return ErrOTPInvalid
	}
	o.s.UsedAt = &now
	return nil
}
