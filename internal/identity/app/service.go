package app

import (
	"context"
	"fmt"
	"io"

	"familyshop-hub/internal/kernel"
)

// Service implements the identity use cases.
type Service struct {
	tx     TxRunner
	hasher PasswordHasher
	clock  kernel.Clock
	random io.Reader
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
}

// NewService returns a Service.
func NewService(ctx context.Context, d Deps) (*Service, error) {
	dummy, err := d.Hasher.Hash(ctx, "no account has this password")
	if err != nil {
		return nil, fmt.Errorf("prepare dummy hash: %w", err)
	}
	return &Service{tx: d.Tx, hasher: d.Hasher, clock: d.Clock, random: d.Random, dummyHash: dummy}, nil
}
