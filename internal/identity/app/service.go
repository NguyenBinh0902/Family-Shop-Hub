package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"

	"familyshop-hub/internal/kernel"
)

// Service implements the identity use cases.
type Service struct {
	tx     TxRunner
	hasher PasswordHasher
	clock  kernel.Clock
	random io.Reader
	sender OTPSender
	stores StoreDirectory
	logger *slog.Logger
	// background tracks codes being sent, see RequestPasswordReset.
	background sync.WaitGroup
	// dummyHash is verified against when a phone number has no account, so
	// that the response takes as long as for a wrong password.
	dummyHash string
}

// Deps are the dependencies of a Service.
type Deps struct {
	Tx     TxRunner
	Hasher PasswordHasher
	Clock  kernel.Clock
	Random io.Reader // crypto/rand.Reader in production
	// Sender is nil when no SMS provider is configured: password reset is
	// then unavailable.
	Sender OTPSender
	Logger *slog.Logger
	Stores StoreDirectory
}

// NewService returns a Service.
func NewService(ctx context.Context, d Deps) (*Service, error) {
	dummy, err := d.Hasher.Hash(ctx, "no account has this password")
	if err != nil {
		return nil, fmt.Errorf("prepare dummy hash: %w", err)
	}
	return &Service{
		tx: d.Tx, hasher: d.Hasher, clock: d.Clock, random: d.Random,
		sender: d.Sender, logger: d.Logger, stores: d.Stores, dummyHash: dummy,
	}, nil
}

// Wait blocks until background work has finished. Call it after the HTTP
// server has stopped.
func (s *Service) Wait() { s.background.Wait() }
