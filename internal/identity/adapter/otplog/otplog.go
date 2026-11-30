// Package otplog "sends" password reset codes by writing them to the log.
// Development only: anyone who can read the log could take over an account.
package otplog

import (
	"context"
	"log/slog"

	"familyshop-hub/internal/kernel"
)

// Sender implements the OTPSender port.
type Sender struct{ logger *slog.Logger }

// New returns a Sender.
func New(logger *slog.Logger) *Sender { return &Sender{logger} }

// Send logs the code. The phone number stays masked (NFR-13).
func (s *Sender) Send(ctx context.Context, phone kernel.Phone, code string) error {
	s.logger.WarnContext(ctx, "development only: password reset code",
		slog.String("phone", phone.Masked()), slog.String("code", code))
	return nil
}
