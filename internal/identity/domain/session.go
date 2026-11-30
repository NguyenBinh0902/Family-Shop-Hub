package domain

import (
	"time"

	"github.com/google/uuid"
)

const (
	// SessionTTL is how long a session lives after its last use (UC-02).
	SessionTTL = 30 * 24 * time.Hour
	// touchInterval limits how often use is recorded, so that not every
	// request writes to the database. It can shorten a session by at most
	// this much.
	touchInterval = 5 * time.Minute
)

// Session is a login on one device.
type Session struct {
	TokenHash  TokenHash
	UserID     uuid.UUID
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// NewSession starts a session.
func NewSession(hash TokenHash, userID uuid.UUID, now time.Time) Session {
	return Session{TokenHash: hash, UserID: userID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(SessionTTL)}
}

// Expired reports whether the session has not been used for SessionTTL.
func (s Session) Expired(now time.Time) bool { return !now.Before(s.ExpiresAt) }

// Touch returns the session extended by a use at now. changed is false when
// the last recorded use is recent enough to skip the write.
func (s Session) Touch(now time.Time) (touched Session, changed bool) {
	if now.Sub(s.LastSeenAt) < touchInterval {
		return s, false
	}
	s.LastSeenAt, s.ExpiresAt = now, now.Add(SessionTTL)
	return s, true
}
